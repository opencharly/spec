package refs

// git_client.go — the centralized GIT LAYER: the single entry point every charly
// command, plugin, and loader uses for git operations. It wraps the raw git
// primitives (GitLatestTag / GitDefaultBranch / GitResolveRef / GitClone) with a
// persistent cache, so a git command runs ONLY when the answer is not already
// known — never once per call site per resolution.
//
// Why this exists: before this layer, every consumer called the raw primitives
// directly (loaderkit's refs_collect/canonical_ref/scan_orchestrate, charly core's
// host_build_* seams), and the project load resolved EVERY version-less @github ref
// with a fresh `git ls-remote` — 30+ network calls on the charly repo's own project,
// paid by every command including `charly version` (issue #423, #208).
//
// The cache lives in the `cache:` section of the PER-HOST charly.yml
// ($XDG_CONFIG_HOME/charly/charly.yml) — the single home for local system state
// (deployments under `deploy:`, install records under `ledger:`, local system
// info under `system:`, cache status under `cache:`). It is NOT a separate ad-hoc
// JSON file under $XDG_CACHE_HOME/charly/repos (git-cache.json / latest-tags.json — both
// deleted by this cutover). The `cache:` shape is CUE-sourced (schema/cache.cue
// #CacheConfig) and validated whenever the per-host file is loaded through the
// unified loader; the GitClient itself does a lightweight YAML read-modify-write
// of just the `cache:` key (preserving every other key), under the same advisory
// file-lock primitive the repo fetch uses.
//
// Freshness policy (the load-bearing contract):
//   - latest-tag: tags are IMMUTABLE and add-only, but a NEW tag can appear at any
//     moment (this org tags releases minutes apart) — the persisted entries are an
//     OFFLINE FALLBACK served ONLY when the network fetch fails, never fresh data;
//     the in-process cache (1h) is the batch-dedupe layer. A fresh process with a
//     reachable network ALWAYS re-probes, so a fresh run never serves a stale tag
//     list (the former 1h persisted-TTL reuse was the stale-latest-tag bug).
//   - default-branch: the branch NAME is stable → a TTL (24h is safe; the shared
//     batch-dedupe default is used) is safe.
//   - download (the DownloadRepo freshness check): NOT persisted and NOT time-validated. The
//     answer to "which commit does this ref name NOW" is CONTENT that a mutable branch can move,
//     so it is re-taken from upstream (`GitResolveRef`) per process, deduped in-process for the
//     batch. A resolved ref's DURABLE record is the export's own v2 provenance sidecar
//     (RepoCacheProvenance), which names the commit it was cloned from — its content identity.
//
// CONTENT, NOT PRESENCE. No entry in this file is served because a path exists. Every cached
// export is certified on the read path (refs.IsCertifiedExport: directory + v2 provenance naming
// the commit + submodules populated) — the ONE predicate the immutable-ref fast path uses too —
// and no entry claims a resolution it did not take from upstream.

import (
	"fmt"
	"os"
	"sort"
	"strconv"
	"sync"
	"sync/atomic"
	"time"

	"github.com/opencharly/spec/perhost"
	"github.com/opencharly/spec/spec"
	"go.yaml.in/yaml/v4"
)

// Cache TTLs. ONE default — the eval-batch reality: a 16-lane, multi-phase check run re-resolves
// the same refs hundreds of times, so a shorter window re-probes mid-batch (spec
// v0.2026247.2350: the former 5-minute window re-probed GitHub mid-batch — measured 152 concurrent
// `git ls-remote` -> throttling -> the deploy-add phase stalled at 493s+ with zero CPU/RAM
// pressure).
//
// It bounds ONLY the two questions whose answer is a NAME (a tag list; a default branch name) and,
// for latest_tags, only the IN-PROCESS half: the persisted latest_tags entries are the OFFLINE
// FALLBACK (served on fetch failure only), never TTL-fresh data.
//
// The question whose answer is CONTENT that can move upstream — which commit does this ref name
// NOW — is not bounded by a clock at all: see the struct's `downloads` field.
const (
	DefaultRefsCacheTTL = time.Hour
	LatestTagTTL        = DefaultRefsCacheTTL
	DefaultBranchTTL    = DefaultRefsCacheTTL
)

// GitClient is the centralized git layer. Construct once per process (or per
// project) and share it — the cache is the point.
type GitClient struct {
	cacheFile string // the per-host charly.yml path holding the `cache:` section
	disabled  bool   // BypassCache()/SetBypass — every lookup misses, so the next resolution is fresh
	bypass    bool   // the PERSISTED bypass flag (SetBypass) — honored by a fresh client at construction
	// bypassOwned marks that THIS client is the one that changed the persisted bypass flag.
	// Every other client writes the flag it READ from the file instead of its own copy: a
	// resolution that started before `charly cache bypass --off` would otherwise resurrect the
	// stale `true` on its next save, and the operator's clear would silently undo itself
	// (measured on a real host, 2026-11-24: the CLI reported "bypass cleared" and the flag was
	// `true` again seconds later).
	bypassOwned bool

	mu sync.Mutex
	// suppressSave coalesces the prefetch's writes: WarmUp's worker pool calls LatestTag and
	// DefaultBranch once per repo, and each of those otherwise pays a FULL per-host YAML
	// read-modify-write under an advisory file lock. For a 194-repo corpus that is ~388 whole-file
	// rewrites to record 388 small answers; the pool now defers them to ONE save at the end.
	//
	// An ATOMIC, not a plain bool under mu: save() is itself called from LatestTag/DefaultBranch
	// while they HOLD mu, so a lock inside save() would deadlock. save() must stay lock-free.
	suppressSave atomic.Bool
	// latestTags is the IN-PROCESS fresh-data cache: only entries this process
	// fetched live here (the batch-dedupe layer). Persisted entries from disk
	// NEVER land here — see persistedTags.
	latestTags map[string]gitCacheEntry
	// persistedTags is the OFFLINE FALLBACK loaded from the per-host charly.yml at
	// construction: resilience data, never fresh data. It is served ONLY when the
	// network fetch fails (with a loud stderr line) and is preserved on save (the
	// on-disk latest_tags map is the union of persistedTags and latestTags, fresh
	// values winning). The former model — serving persisted entries as fresh for
	// the 1h TTL — was the stale-latest-tag bug: a fresh process minutes after a
	// tag push served the still-cached old tag.
	persistedTags   map[string]gitCacheEntry
	defaultBranches map[string]gitCacheEntry
	// downloads is the IN-PROCESS memo of resolved repo-export paths
	// (repoPath@version -> path): the batch-dedupe layer for the resolution question,
	// so one command (and every child of one wave) pays a given ref's re-resolution
	// once. It is deliberately NOT persisted.
	//
	// WHY NOT PERSISTED. A resolution's durable record is the export's OWN v2
	// provenance sidecar (RepoCacheProvenance), which names the commit the export was
	// cloned from — a resolved ref's CONTENT identity. Persisting a path beside a time
	// validity instead made the resolution a SECOND and weaker authority on the same
	// question: `os.Stat().IsDir()` answered "is this ref resolved?" ahead of
	// downloadRepoFrom's content check (`GitResolveRef` → `repoCacheFresh(path, commit)`
	// → re-clone on mismatch). A persisted entry could therefore serve an export that
	// no longer certified anything, with zero upstream contact, for a whole TTL —
	// measured live 2026-10-07: 0 `git ls-remote` calls and the deleted provenance
	// sidecar never restored (opencharly/charly#715, #530).
	//
	// The cost of dropping the durable half is one `git ls-remote` per (repo, mutable
	// ref) per PROCESS — paid only for MUTABLE refs, since an immutable tag or SHA
	// short-circuits network-free on IsRepoCached. The measured harm the former 1h
	// window bought (spec v0.2026247.2350: 152 concurrent `git ls-remote`
	// mid-batch) is the WITHIN-batch re-probing this memo already removes; the
	// cross-process half is what a persisted entry could only ever deliver by not
	// asking upstream at all.
	downloads map[string]string
}

type gitCacheEntry struct {
	Value    string    `yaml:"value"`
	Resolved time.Time `yaml:"resolved"`
}

// NewGitClient returns a GitClient whose cache lives in the `cache:` section of
// the per-host charly.yml at cacheFile. When cacheFile is empty, the default
// deploy config path ($XDG_CONFIG_HOME/charly/charly.yml, honoring the
// CHARLY_DEPLOY_CONFIG override) is used.
func NewGitClient(cacheFile string) *GitClient {
	if cacheFile == "" {
		cacheFile, _ = spec.DefaultDeployConfigPath()
	}
	g := &GitClient{
		cacheFile:       cacheFile,
		latestTags:      map[string]gitCacheEntry{},
		persistedTags:   map[string]gitCacheEntry{},
		defaultBranches: map[string]gitCacheEntry{},
		downloads:       map[string]string{},
	}
	g.load() // read the persisted cache so a warm cache is honored across invocations
	return g
}

// load reads the `cache:` section of the per-host charly.yml (best-effort; a
// corrupt/absent file starts empty).
func (g *GitClient) load() {
	doc, err := perhost.Read(g.cacheFile)
	if err != nil || doc == nil {
		return
	}
	// The persisted latest_tags entries are the OFFLINE FALLBACK (never fresh data) — they load
	// into persistedTags, never into the in-process fresh cache.
	var body struct {
		Git *struct {
			Bypass     bool                     `yaml:"bypass"`
			LatestTags map[string]gitCacheEntry `yaml:"latest_tags"`
			HeadBranch map[string]gitCacheEntry `yaml:"head_branch"`
		} `yaml:"git"`
	}
	cacheNode := perhost.Get(doc.Content[0], "cache")
	if cacheNode == nil || cacheNode.Decode(&body) != nil || body.Git == nil {
		return
	}
	if body.Git.LatestTags != nil {
		g.persistedTags = body.Git.LatestTags
	}
	if body.Git.HeadBranch != nil {
		g.defaultBranches = body.Git.HeadBranch
	}
	if body.Git.Bypass {
		g.disabled = true
		g.bypass = true
	}
}

// save persists the `cache:` section into the per-host charly.yml under the
// advisory lock (best-effort). It reads the CURRENT file, updates only the
// `cache:` key (preserving every other key — deploy:, provides:, ledger:,
// system:, …), and writes back atomically (tempfile + rename).
// BypassCache disables every cached lookup — the next resolutions are fresh
// (an operator on-demand truth: a new tag just released, a moved branch).
// Runtime-only: the flag does not survive the process (see SetBypass for the
// persisted form).
func (g *GitClient) BypassCache() {
	g.mu.Lock()
	g.disabled = true
	g.mu.Unlock()
}

// SetBypass persists the bypass flag in the cache: git: section of the per-host
// charly.yml — the `charly cache bypass` operator surface. When on, every cached
// lookup is disabled (fresh resolutions) until turned off, and a NEW process (a
// fresh GitClient) honors it at construction (load reads the flag). When off, the
// flag is cleared and the cache resumes.
func (g *GitClient) SetBypass(on bool) error {
	g.mu.Lock()
	g.disabled = on
	g.bypass = on
	g.bypassOwned = true
	g.mu.Unlock()
	err := g.persistCache()
	// Ownership ends with the write that persists it: from here the FILE carries the value, and
	// later saves read it back — a long-lived client must not re-assert a stale flag over a
	// later operator clear.
	g.mu.Lock()
	g.bypassOwned = false
	g.mu.Unlock()
	return err
}

// CacheStatus reports the cache file path and the number of cached git answers
// (the operator-facing `charly cache status` surface).
func (g *GitClient) CacheStatus() (string, int) {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.cacheFile, len(g.mergedLatestTags()) + len(g.defaultBranches)
}

// ClearCache drops every cached git answer (the in-memory entries and the persisted
// `cache:` section), so the next resolutions are fresh — the `charly cache clear/refresh`
// surface.
//
// It clears the CACHE SECTION ONLY, through the SAME preserving writer save() uses. The
// former implementation called os.Remove on cacheFile, and that file is the per-host
// DEPLOY config (~/.config/charly/charly.yml): `charly cache refresh` therefore DELETED
// every deploy, provides, ledger and system entry on the host, and the next resolution's
// save() rebuilt the file holding nothing but `cache:` — measured on a real host,
// 2026-11-24, where every deployed container's config entry vanished while the
// containers themselves kept running. The file is a SHARED document; clearing one
// section may never remove it.
func (g *GitClient) ClearCache() error {
	g.mu.Lock()
	g.latestTags = map[string]gitCacheEntry{}
	g.persistedTags = map[string]gitCacheEntry{}
	g.defaultBranches = map[string]gitCacheEntry{}
	g.downloads = map[string]string{}
	g.mu.Unlock()
	// Clear the SECTION through the ONE per-host writer. The former implementation called
	// os.Remove on this path, and that path is the per-host DEPLOY config: `charly cache
	// refresh` deleted every deploy, provides, ledger and system entry (measured 2026-11-24).
	// Deliberately NOT gated on suppressSave: a clear is an operator action, never one of the
	// prefetch writes that flag coalesces.
	return g.persistCache()
}

// bypassToPersist returns the persisted-bypass value this write should record: THIS client's when
// it is the one that changed the flag (SetBypass), the FILE's own otherwise. A resolution that
// loaded `bypass: true` before the operator cleared it must not write the stale `true` back on its
// next save (measured on a real host, 2026-11-24: the CLI reported "bypass cleared" and the flag
// was `true` again seconds later).
//
// LOCK-FREE on purpose: save() is called by paths that ALREADY hold g.mu (LatestTag,
// DefaultBranch, and the cache tests), so any lock taken here self-deadlocks — the rule the
// mu comment states and a 120 s test panic re-measured the first time this helper locked mu.
func (g *GitClient) bypassToPersist(root *yaml.Node) bool {
	owned, own := g.bypassOwned, g.bypass
	if owned {
		return own
	}
	if b := perhost.Get(root, "cache", "git", "bypass"); b != nil && b.Kind == yaml.ScalarNode {
		if v, err := strconv.ParseBool(b.Value); err == nil {
			return v
		}
	}
	return own
}

// cacheNode builds the `cache:` section body. The former resolved_refs/downloads keys are GONE:
// a resolved ref's durable record is the export's own v2 provenance sidecar, not a path beside a
// timestamp (see the `downloads` field's doc).
//
// LOCK-FREE: see bypassToPersist.
func (g *GitClient) cacheNode(bypass bool) *yaml.Node {
	latest := g.mergedLatestTags()
	branches := g.defaultBranches
	gitVal := &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map", Content: []*yaml.Node{
		{Kind: yaml.ScalarNode, Value: "bypass"},
		{Kind: yaml.ScalarNode, Value: strconv.FormatBool(bypass)},
		{Kind: yaml.ScalarNode, Value: "latest_tags"},
		entryMapNode(latest),
		{Kind: yaml.ScalarNode, Value: "head_branch"},
		entryMapNode(branches),
	}}
	return &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map", Content: []*yaml.Node{
		{Kind: yaml.ScalarNode, Value: "git"},
		gitVal,
	}}
}

// save persists the `cache:` section through the ONE per-host writer (perhost.Update): that
// writer takes the shared `<file>.lock`, re-reads the CURRENT file inside the lock, calls our
// mutate on the root — we touch `cache` ONLY, so every deploy/provides/ledger/system key is
// preserved — and replaces the file atomically. Best-effort, as before.
// persistCache is the ONE write of the `cache:` section, shared by save() and ClearCache(): the
// per-host write is identical, only the in-memory maps differ.
//
// warmUpSaveFn is called HERE, at the single place a write happens, so the seam counts WRITES
// rather than calls (the prefetch-coalescing test depends on that) — and ClearCache's write is
// counted too, which it was not when ClearCache carried its own copy.
func (g *GitClient) persistCache() error {
	warmUpSaveFn()
	return perhost.Update(g.cacheFile, func(root *yaml.Node) (bool, error) {
		return perhost.Set(root, g.cacheNode(g.bypassToPersist(root)), "cache"), nil
	})
}

func (g *GitClient) save() {
	if g.suppressSave.Load() {
		return
	}
	_ = g.persistCache()
}

// entryMapNode builds a YAML mapping node from a cache-entry map.
func entryMapNode(entries map[string]gitCacheEntry) *yaml.Node {
	n := &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map"}
	keys := make([]string, 0, len(entries))
	for k := range entries {
		keys = append(keys, k)
	}
	// Deterministic output: sort keys so the file is stable across runs.
	sort.Strings(keys)
	for _, k := range keys {
		e := entries[k]
		n.Content = append(n.Content,
			&yaml.Node{Kind: yaml.ScalarNode, Value: k},
			&yaml.Node{Kind: yaml.MappingNode, Tag: "!!map", Content: []*yaml.Node{
				{Kind: yaml.ScalarNode, Value: "value"},
				{Kind: yaml.ScalarNode, Value: e.Value},
				{Kind: yaml.ScalarNode, Value: "resolved"},
				{Kind: yaml.ScalarNode, Value: e.Resolved.UTC().Format(time.RFC3339)},
			}},
		)
	}
	return n
}

// cached returns the cached value for key if fresh, or "".
//
// DefaultRefsCacheTTL (the const block above documents the one-default reality), but a
// future per-question freshness divergence splits the constants without touching this function.
//
//nolint:unparam // ttl stays a parameter BY DESIGN: every TTL currently aliases
func cached(entries map[string]gitCacheEntry, key string, ttl time.Duration) string {
	e, ok := entries[key]
	if !ok {
		return ""
	}
	if time.Since(e.Resolved) > ttl {
		return ""
	}
	return e.Value
}

// mergedLatestTags returns the persisted offline-fallback entries overlaid with the
// in-process fresh resolutions (fresh values winning) — the map save() writes, so a
// process that never fetched a repo's tags still preserves the fallback entries on
// disk (a DefaultBranch save must not wipe latest_tags offline resilience).
func (g *GitClient) mergedLatestTags() map[string]gitCacheEntry {
	merged := make(map[string]gitCacheEntry, len(g.persistedTags)+len(g.latestTags))
	for k, v := range g.persistedTags {
		merged[k] = v
	}
	for k, v := range g.latestTags {
		merged[k] = v
	}
	return merged
}

// gitLatestTagFetch is the network fetch seam LatestTag drives (package var so the
// offline-fallback tests inject fetch outcomes without shelling git).
var gitLatestTagFetch = GitLatestTag

// gitDefaultBranchFn is DefaultBranch's network seam, the sibling of gitLatestTagFetch (a var so
// the prefetch tests drive the whole WarmUp pool hermetically).
var gitDefaultBranchFn = GitDefaultBranch

// warmUpTotalTimeout bounds the WHOLE prefetch, not one fetch. Per-fetch bounds already exist
// (gitOpMetadataTimeout / gitOpTransferTimeout in git.go), so a single stalled repo cannot hang
// forever — but a pool that dispatches N repos with no total ceiling can still run for N/workers ×
// bound, and the phase reports nothing while it does. That is the observed shape: the process was
// seen parked at "fetching git metadata for 194 repo(s)" with no way to tell progress from a hang.
// A var, not a const, so tests shorten it.
var warmUpTotalTimeout = 2 * time.Minute

// warmUpSaveFn is called once per save() so tests can prove the prefetch COALESCES its writes
// (package var, like the other injectable seams here).
var warmUpSaveFn = func() {}

// LatestTag returns the highest semver tag of repoURL.
//
// Freshness contract (the offline-fallback cutover): the IN-PROCESS cache is the
// only fresh-data cache (batch dedupe within one process — the 152-concurrent-
// ls-remote throttling storm was a within-one-process fanout, solved by this
// layer). The PERSISTED latest_tags entries are an OFFLINE FALLBACK, never fresh
// data: a fresh process with a reachable network re-probes, so a tag pushed
// minutes ago is always seen. (The former model — serving persisted entries as
// fresh for the 1h TTL — was the stale-latest-tag bug: a fresh run resolved
// plugin refs to a tag list up to an hour old.) The persisted entry is served
// ONLY when the network fetch fails, with a loud stderr line — resilience, not
// freshness.
func (g *GitClient) LatestTag(repoURL string) (string, error) {
	g.mu.Lock()
	if !g.disabled {
		if v := cached(g.latestTags, repoURL, LatestTagTTL); v != "" {
			g.mu.Unlock()
			return v, nil
		}
	}
	g.mu.Unlock()

	tag, err := gitLatestTagFetch(repoURL)
	if err != nil {
		g.mu.Lock()
		fallback, ok := g.persistedTags[repoURL]
		g.mu.Unlock()
		if ok && fallback.Value != "" {
			fmt.Fprintf(os.Stderr, "charly: git latest-tag fetch for %s failed (%v); serving the persisted OFFLINE-FALLBACK tag %s (resolved %s)\n", repoURL, err, fallback.Value, fallback.Resolved.UTC().Format(time.RFC3339))
			return fallback.Value, nil
		}
		return "", err
	}
	g.mu.Lock()
	g.latestTags[repoURL] = gitCacheEntry{Value: tag, Resolved: time.Now()}
	g.save()
	g.mu.Unlock()
	return tag, nil
}
func (g *GitClient) DefaultBranch(repoURL string) (string, error) {
	g.mu.Lock()
	if !g.disabled {
		if v := cached(g.defaultBranches, repoURL, DefaultBranchTTL); v != "" {
			g.mu.Unlock()
			return v, nil
		}
	}
	g.mu.Unlock()

	branch, err := gitDefaultBranchFn(repoURL)
	if err != nil {
		return "", err
	}
	g.mu.Lock()
	g.defaultBranches[repoURL] = gitCacheEntry{Value: branch, Resolved: time.Now()}
	g.save()
	g.mu.Unlock()
	return branch, nil
}

// (There is no ResolveRef here: it would return a result no caller consumes — this package's
// only ref-question callers use GitResolveRef — while carrying a second persisted,
// time-validated map over the same "which commit does this ref name" question. The live answer
// is GitResolveRef, which downloadRepoFrom runs on every mutable-ref access; a persisted
// duplicate of it would be precisely the content-blind authority this package refuses (R3/R5).)

// WarmUp prefetches the git metadata (latest tag + default branch) for a batch of repos so the
// first project load does not pay every `git ls-remote` on its critical path.
//
// FOUR BOUNDS, because "bounded per fetch" is not "bounded".
//   - PER FETCH: `git ls-remote` carries its own deadline (gitOpMetadataTimeout in git.go), so one
//     stalled repo cannot hang forever.
//   - TOTAL: this phase carries its OWN ceiling (warmUpTotalTimeout). Without it the phase can run
//     for (len(repos)/workers) x per-fetch-bound, which is unbounded in the corpus size — and the
//     process was observed parked at "fetching git metadata for 194 repo(s)" with no way for a
//     reader to tell progress from a hang.
//   - PROGRESS: the phase reports how many repos it warmed and says how many it did not reach, so
//     "still working" and "gave up" are distinguishable in the log.
//   - WRITES: ONE cache write for the whole batch. Each LatestTag/DefaultBranch would otherwise pay
//     a full per-host YAML read-modify-write under an advisory file lock — ~388 whole-file rewrites
//     for a 194-repo corpus, to record 388 small answers. The pool defers them.
//
// A repo the TOTAL bound cuts off is NOT silently dropped: the on-demand path re-probes it (that is
// the offline-fallback contract — a fresh process always re-probes a tag list), so the only cost is
// that the first load pays it, which is exactly what is reported.
func (g *GitClient) WarmUp(repoURLs []string, stderr *os.File) {
	var cold []string
	for _, u := range repoURLs {
		g.mu.Lock()
		// The prefetch cold-check treats a PERSISTED latest_tags entry as
		// prefetch-warm. This does NOT weaken the freshness contract: the persisted
		// entries remain the OFFLINE FALLBACK, never fresh data — every on-demand
		// LatestTag call still re-probes the network in a fresh process (the
		// offline-fallback cutover, #108). WarmUp is a UX batch, not a resolution:
		// skipping the prefetch for a repo the fallback already knows only defers
		// the probe to the on-demand path (which for a repo pinned at immutable
		// tags never fires at all). Without this, a fresh process with a fully
		// persisted cache reported EVERY repo cold and re-probed the entire corpus
		// on every project load — the observed 194-repo warm-up hang under the
		// multi-batch wave (the pre-#108 model served the persisted entry as fresh,
		// so the prefetch found one cold repo and returned instantly).
		have := (cached(g.latestTags, u, LatestTagTTL) != "" || g.persistedTags[u].Value != "") &&
			cached(g.defaultBranches, u, DefaultBranchTTL) != ""
		g.mu.Unlock()
		if !have {
			cold = append(cold, u)
		}
	}
	if len(cold) == 0 {
		return
	}
	fmt.Fprintf(stderr, "charly: fetching git metadata for %d repo(s) (first run — may take a moment)...\n", len(cold))

	// The batch defers its writes: ONE cache write at the end, not one per answer.
	g.suppressSave.Store(true)
	defer func() {
		g.suppressSave.Store(false)
		g.mu.Lock()
		g.save()
		g.mu.Unlock()
	}()

	// Parallelize the fetch with a bounded worker pool: each repo is an
	// independent `git ls-remote` (network-bound), so a sequential loop pays the
	// round-trip latency once per repo — 200 repos × ~1.5s ≈ 5 minutes on a cold
	// cache. 10 workers collapse that to ~30s. The GitClient methods are
	// mutex-guarded, so concurrent warm-up is safe.
	const warmUpWorkers = 10

	deadline := time.Now().Add(warmUpTotalTimeout)
	var reached atomic.Int64
	var timedOut atomic.Bool

	jobs := make(chan string)
	var wg sync.WaitGroup
	for range warmUpWorkers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for u := range jobs {
				if time.Now().After(deadline) {
					timedOut.Store(true)
					return
				}
				_, _ = g.LatestTag(u)
				_, _ = g.DefaultBranch(u)
				reached.Add(1)
			}
		}()
	}
	for _, u := range cold {
		if time.Now().After(deadline) {
			timedOut.Store(true)
			break
		}
		jobs <- u
	}
	close(jobs)
	wg.Wait()

	warmed := int(reached.Load())
	if timedOut.Load() {
		fmt.Fprintf(stderr, "charly: git metadata prefetch bound (%s) reached after %d of %d repo(s); the remaining %d will be fetched on demand\n",
			warmUpTotalTimeout, warmed, len(cold), len(cold)-warmed)
		return
	}
	fmt.Fprintf(stderr, "charly: git metadata cached (%d repo(s)).\n", warmed)
}

// Download fetches repoPath@version into the repo cache and returns the cache path, deduped only
// by the IN-PROCESS memo below. There is no freshness WINDOW and no persisted entry: the
// mutable-ref question ("has this branch moved upstream?") is inherently a NETWORK question, and
// the only honest answers are "ask upstream" or "guess" — so this asks, once per process, rather
// than trading a measured staleness window for a saved round trip.
//
// A mutable ref (a branch or the default branch) can move, so the freshness contract requires
// re-resolving it: the miss path below IS `downloadRepoFrom`, which resolves the ref's CURRENT
// commit (`GitResolveRef`), refuses a stale export (`repoCacheFresh(cachePath, commit)`), re-clones
// it and re-stamps the provenance. Within one process the memo means a command run twice in quick
// succession (e.g. the status fan-out resolving the envelope multiple times) pays that resolution
// once — the batch dedupe this layer exists for, which needs no time validity because a process is
// one moment in time. Across processes there is NO memo: a durable entry could only ever answer
// "has this ref moved upstream?" by not asking, which is the defect this cutover removes
// (opencharly/charly#715, #530).
//
// The memoised path is further validated against its CONTENT (IsCertifiedExport): an export that
// can no longer certify what it holds — a wiped, evicted, half-populated or provenance-less
// repo-cache dir — is never served (the content-validity principle — the same class the
// materialized-tree cache fixed with component drift detection, and the same predicate the
// immutable-ref fast path uses).
func (g *GitClient) Download(repoPath, version string, download func(repoPath, version string) (string, error)) (string, error) {
	key := repoPath + "@" + version
	g.mu.Lock()
	// The bypass is honored here as everywhere else: it is documented as "disables every cached
	// lookup" AND as the operator's on-demand truth for "a moved branch", and this is precisely the
	// moved-branch cache. It read the flag on no arm before this cutover.
	if !g.disabled {
		if v, ok := g.downloads[key]; ok {
			certified, err := IsCertifiedExport(v)
			if err != nil {
				g.mu.Unlock()
				return "", err
			}
			if certified {
				g.mu.Unlock()
				return v, nil
			}
		}
	}
	g.mu.Unlock()

	path, err := download(repoPath, version)
	if err != nil {
		return "", err
	}
	g.mu.Lock()
	g.downloads[key] = path
	g.mu.Unlock()
	return path, nil
}
