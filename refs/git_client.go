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
// Policy (D-STORE-5): a stored answer is the answer, at any age. Upstream is asked for a name
// that is not stored, and for every name a refresh covers (Refresh, RefreshEnv, the bypass).
// An export's durable record is its own v2 provenance sidecar (RepoCacheProvenance), never an
// entry here, and every export is certified on the read path (IsCertifiedExport).

import (
	"maps"
	"os"
	"sort"
	"strconv"
	"sync"
	"time"

	"github.com/opencharly/spec/perhost"
	"github.com/opencharly/spec/proc"
	"github.com/opencharly/spec/spec"
	"go.yaml.in/yaml/v4"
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
	// latestTags and defaultBranches are the stored answers, keyed by repository URL.
	latestTags      map[string]gitCacheEntry
	defaultBranches map[string]gitCacheEntry
	// fetched marks the answers this process took from upstream.
	fetched map[string]bool
	// downloads is the in-process memo of resolved export paths (repoPath@version -> path).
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
		defaultBranches: map[string]gitCacheEntry{},
		fetched:         map[string]bool{},
		downloads:       map[string]string{},
	}
	g.load()
	return g
}

// load reads the `cache:` section of the per-host charly.yml (best-effort; a
// corrupt/absent file starts empty).
func (g *GitClient) load() {
	doc, err := perhost.Read(g.cacheFile)
	if err != nil || doc == nil {
		return
	}
	stored := decodeGitCache(doc.Content[0])
	for k, v := range stored.LatestTags {
		g.latestTags[k] = v
	}
	for k, v := range stored.HeadBranch {
		g.defaultBranches[k] = v
	}
	if stored.Bypass {
		g.disabled = true
		g.bypass = true
	}
}

// storedGitCache is the decoded `cache: git:` section.
type storedGitCache struct {
	Bypass     bool                     `yaml:"bypass"`
	LatestTags map[string]gitCacheEntry `yaml:"latest_tags"`
	HeadBranch map[string]gitCacheEntry `yaml:"head_branch"`
}

func decodeGitCache(root *yaml.Node) storedGitCache {
	var body struct {
		Git storedGitCache `yaml:"git"`
	}
	node := perhost.Get(root, "cache")
	if node == nil || node.Decode(&body) != nil {
		return storedGitCache{}
	}
	return body.Git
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
	err := g.persistCache(true)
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
	return g.cacheFile, len(g.latestTags) + len(g.defaultBranches)
}

// ClearCache drops every stored git answer (the in-memory entries and the persisted
// `cache:` section) — the `charly cache clear` surface. Refresh is what updates them.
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
	g.fetched = map[string]bool{}
	g.defaultBranches = map[string]gitCacheEntry{}
	g.downloads = map[string]string{}
	g.mu.Unlock()
	// Clear the SECTION through the ONE per-host writer. The former implementation called
	// os.Remove on this path, and that path is the per-host DEPLOY config: `charly cache
	// refresh` deleted every deploy, provides, ledger and system entry (measured 2026-11-24).
	// Deliberately NOT gated on suppressSave: a clear is an operator action, never one of the
	// prefetch writes that flag coalesces.
	return g.persistCache(false)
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

// cacheNode builds the `cache:` section body.
//
// LOCK-FREE: see bypassToPersist.
func cacheNode(bypass bool, latest, branches map[string]gitCacheEntry) *yaml.Node {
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

// newest overlays ours on the file's entries; per key the answer resolved last wins, so a
// process that loaded before a refresh cannot write the old answer back.
func newest(file, ours map[string]gitCacheEntry) map[string]gitCacheEntry {
	merged := maps.Clone(ours)
	for k, v := range file {
		if mine, ok := merged[k]; !ok || v.Resolved.After(mine.Resolved) {
			merged[k] = v
		}
	}
	return merged
}

// persistCache is the ONE write of the `cache:` section, through the ONE per-host writer
// (perhost.Update): it takes the shared `<file>.lock`, re-reads the file inside the lock and
// replaces it atomically, preserving every other key. merge is false only for a clear.
func (g *GitClient) persistCache(merge bool) error {
	saveHook()
	return perhost.Update(g.cacheFile, func(root *yaml.Node) (bool, error) {
		latest, branches := g.latestTags, g.defaultBranches
		if merge {
			stored := decodeGitCache(root)
			latest, branches = newest(stored.LatestTags, latest), newest(stored.HeadBranch, branches)
		}
		return perhost.Set(root, cacheNode(g.bypassToPersist(root), latest, branches), "cache"), nil
	})
}

func (g *GitClient) save() {
	_ = g.persistCache(true)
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

// gitLatestTagFetch and gitDefaultBranchFn are the network seams (vars so tests stay hermetic).
var (
	gitLatestTagFetch  = GitLatestTag
	gitDefaultBranchFn = GitDefaultBranch
)

// nowFn is the clock of stored answers.
var nowFn = time.Now

// saveHook is called once per write of the cache section (a test seam).
var saveHook = func() {}

// The two kinds of stored name.
const (
	latestTagName     = "latest tag"
	defaultBranchName = "default branch"
)

// name returns the stored answer for repoURL, asking upstream when there is none, or when this
// run refreshes and has not asked yet.
func (g *GitClient) name(kind string, entries map[string]gitCacheEntry, fetch func(string) (string, error), repoURL string) (gitCacheEntry, error) {
	key := kind + " " + repoURL
	g.mu.Lock()
	e := entries[repoURL]
	usable := e.Value != "" && !g.disabled && (os.Getenv(proc.RefreshEnv) == "" || g.fetched[key])
	g.mu.Unlock()
	if usable {
		return e, nil
	}
	value, err := fetch(repoURL)
	if err != nil {
		return gitCacheEntry{}, err
	}
	e = gitCacheEntry{Value: value, Resolved: time.Now()}
	g.mu.Lock()
	defer g.mu.Unlock()
	entries[repoURL] = e
	g.fetched[key] = true
	g.save()
	return e, nil
}

// LatestTag returns the highest semver tag of repoURL.
func (g *GitClient) LatestTag(repoURL string) (string, error) {
	tag, _, err := g.LatestTagAt(repoURL)
	return tag, err
}

// LatestTagAt is LatestTag with the time the answer was taken from upstream.
func (g *GitClient) LatestTagAt(repoURL string) (string, time.Time, error) {
	e, err := g.name(latestTagName, g.latestTags, gitLatestTagFetch, repoURL)
	return e.Value, e.Resolved, err
}

// DefaultBranch returns the branch repoURL's HEAD names.
func (g *GitClient) DefaultBranch(repoURL string) (string, error) {
	e, err := g.name(defaultBranchName, g.defaultBranches, gitDefaultBranchFn, repoURL)
	return e.Value, err
}

// OldestAnswer is the time of the least recently resolved stored name, zero when none is stored.
func (g *GitClient) OldestAnswer() time.Time {
	g.mu.Lock()
	defer g.mu.Unlock()
	var oldest time.Time
	for _, entries := range []map[string]gitCacheEntry{g.latestTags, g.defaultBranches} {
		for _, e := range entries {
			if oldest.IsZero() || e.Resolved.Before(oldest) {
				oldest = e.Resolved
			}
		}
	}
	return oldest
}

// Download fetches repoPath@version into the repo cache and returns the cache path, deduped by
// the in-process memo. download serves a stored export as it is, so nothing is persisted here:
// the export's provenance sidecar is its record. A memoised path is re-certified, so a wiped or
// half-populated export is never served.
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
