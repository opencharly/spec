package refs

// git_client.go — the centralized git layer: the stored answers to "what is this repository's
// latest tag" and "which branch is its default", and the in-process memo of fetched exports.
//
// Policy (D-STORE-5): a stored answer is the answer, at any age. Upstream is asked for a name
// that is not stored, and for every name a refresh covers (Refresh, or RefreshEnv). The answers
// are entries of the `refs` store under the cache root (D-STORE-3), one per name, the time each
// was resolved in the entry's config blob (D-STORE-6). An export's durable record is its own v2
// provenance sidecar (RepoCacheProvenance), never an entry here, and every export is certified
// on the read path (IsCertifiedExport).

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/opencharly/spec/cache"
	"github.com/opencharly/spec/proc"
)

// GitClient is the centralized git layer. Construct once per process (or per
// project) and share it.
type GitClient struct {
	mu sync.Mutex
	// fetched marks the names this process took from upstream, so a refreshing run asks once.
	fetched map[string]bool
	// downloads is the in-process memo of resolved export paths (repoPath@version -> path).
	downloads map[string]string
}

// NewGitClient returns a GitClient over the stored answers.
func NewGitClient() *GitClient {
	return &GitClient{fetched: map[string]bool{}, downloads: map[string]string{}}
}

// storedName is the payload of one entry.
type storedName struct {
	Value string `json:"value"`
}

// The two kinds of stored name; a key is the kind and the repository URL.
const (
	latestTagName     = "latest-tag"
	defaultBranchName = "default-branch"
)

func nameKey(kind, repoURL string) string { return kind + " " + repoURL }

// refStore opens the store of answers. It is uncapped: an evicted answer would be asked again.
func refStore() (*cache.Layout, error) {
	dir, err := cache.StoreDir("refs")
	if err != nil {
		return nil, fmt.Errorf("opening the ref store: %w", err)
	}
	return cache.OpenLayoutLimited(dir, 0)
}

func storedAnswer(store *cache.Layout, key string) (string, time.Time, bool) {
	e, ok := store.Get(key)
	var n storedName
	if !ok || !e.Decode(&n) || n.Value == "" {
		return "", time.Time{}, false
	}
	return n.Value, e.Resolved, true
}

func putAnswer(store *cache.Layout, key, value string) error {
	payload, err := json.Marshal(storedName{Value: value})
	if err != nil {
		return err
	}
	if err := store.Put(key, cache.Entry{Payload: payload}); err != nil {
		return fmt.Errorf("storing %s: %w", key, err)
	}
	return nil
}

// gitLatestTagFetch and gitDefaultBranchFn are the network seams (vars so tests stay hermetic).
var (
	gitLatestTagFetch  = GitLatestTag
	gitDefaultBranchFn = GitDefaultBranch
)

// name returns the stored answer for repoURL, asking upstream when there is none, or when this
// run refreshes and has not asked yet.
func (g *GitClient) name(kind, repoURL string, fetch func(string) (string, error)) (string, time.Time, error) {
	store, err := refStore()
	if err != nil {
		return "", time.Time{}, err
	}
	key := nameKey(kind, repoURL)
	g.mu.Lock()
	asked := g.fetched[key]
	g.mu.Unlock()
	if asked || os.Getenv(proc.RefreshEnv) == "" {
		if value, at, ok := storedAnswer(store, key); ok {
			return value, at, nil
		}
	}
	value, err := fetch(repoURL)
	if err != nil {
		return "", time.Time{}, err
	}
	if err := putAnswer(store, key, value); err != nil {
		return "", time.Time{}, err
	}
	g.mu.Lock()
	g.fetched[key] = true
	g.mu.Unlock()
	return value, time.Now(), nil
}

// LatestTag returns the highest semver tag of repoURL.
func (g *GitClient) LatestTag(repoURL string) (string, error) {
	tag, _, err := g.LatestTagAt(repoURL)
	return tag, err
}

// LatestTagAt is LatestTag with the time the answer was taken from upstream.
func (g *GitClient) LatestTagAt(repoURL string) (string, time.Time, error) {
	return g.name(latestTagName, repoURL, gitLatestTagFetch)
}

// DefaultBranch returns the branch repoURL's HEAD names.
func (g *GitClient) DefaultBranch(repoURL string) (string, error) {
	branch, _, err := g.name(defaultBranchName, repoURL, gitDefaultBranchFn)
	return branch, err
}

// storedKeys returns the keys of the store that are stored names.
func storedKeys(store *cache.Layout) (keys []string) {
	for _, key := range store.Keys() {
		if kind, _, ok := strings.Cut(key, " "); ok && (kind == latestTagName || kind == defaultBranchName) {
			keys = append(keys, key)
		}
	}
	return keys
}

// OldestAnswer is the time of the least recently resolved stored name, zero when none is stored.
func (g *GitClient) OldestAnswer() (time.Time, error) {
	store, err := refStore()
	if err != nil {
		return time.Time{}, err
	}
	var oldest time.Time
	for _, key := range storedKeys(store) {
		if _, at, ok := storedAnswer(store, key); ok && (oldest.IsZero() || at.Before(oldest)) {
			oldest = at
		}
	}
	return oldest, nil
}

// CacheStatus reports the store's directory and the number of stored answers.
func (g *GitClient) CacheStatus() (string, int, error) {
	store, err := refStore()
	if err != nil {
		return "", 0, err
	}
	return store.Dir(), len(storedKeys(store)), nil
}

// ClearCache drops every stored answer — the `charly cache clear` surface. Refresh is what
// updates them.
func (g *GitClient) ClearCache() error {
	g.mu.Lock()
	g.fetched = map[string]bool{}
	g.downloads = map[string]string{}
	g.mu.Unlock()
	store, err := refStore()
	if err != nil {
		return err
	}
	return store.Clear()
}

// Download fetches repoPath@version into the repo cache and returns the cache path, deduped by
// the in-process memo. download serves a stored export as it is, so nothing is persisted here:
// the export's provenance sidecar is its record. A memoised path is re-certified, so a wiped or
// half-populated export is never served.
func (g *GitClient) Download(repoPath, version string, download func(repoPath, version string) (string, error)) (string, error) {
	key := repoPath + "@" + version
	g.mu.Lock()
	memo, ok := g.downloads[key]
	g.mu.Unlock()
	if ok {
		certified, err := IsCertifiedExport(memo)
		if err != nil {
			return "", err
		}
		if certified {
			return memo, nil
		}
	}

	path, err := download(repoPath, version)
	if err != nil {
		return "", err
	}
	g.mu.Lock()
	g.downloads[key] = path
	g.mu.Unlock()
	return path, nil
}
