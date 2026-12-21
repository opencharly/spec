package refs

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"go.yaml.in/yaml/v4"
)

// git_client_test.go — the centralized git layer: storing and persisting answers. The cache
// lives in the `cache:` section of the per-host charly.yml — NOT a separate JSON file.

func TestGitClientCacheAndPersist(t *testing.T) {
	dir := t.TempDir()
	cacheFile := filepath.Join(dir, "charly.yml")
	client := NewGitClient(cacheFile)

	// Seed the cache directly (no network).
	client.mu.Lock()
	client.latestTags["https://github.com/opencharly/example"] = gitCacheEntry{Value: "v2026.240.0001", Resolved: time.Now()}
	client.defaultBranches["https://github.com/opencharly/example"] = gitCacheEntry{Value: "main", Resolved: time.Now()}
	client.save()
	client.mu.Unlock()

	// A NEW client (same cache file) sees the stored answers.
	client2 := NewGitClient(cacheFile)
	if v := client2.latestTags["https://github.com/opencharly/example"].Value; v != "v2026.240.0001" {
		t.Fatalf("stored latest tag = %q, want v2026.240.0001", v)
	}
	if v := client2.defaultBranches["https://github.com/opencharly/example"].Value; v != "main" {
		t.Fatalf("stored default branch = %q, want main", v)
	}

	// The cache must be persisted in the `cache:` section of the charly.yml.
	data, err := os.ReadFile(cacheFile)
	if err != nil {
		t.Fatalf("cache file missing: %v", err)
	}
	var doc struct {
		Cache *struct {
			Git *struct {
				LatestTags map[string]gitCacheEntry `yaml:"latest_tags"`
			} `yaml:"git"`
		} `yaml:"cache"`
	}
	if err := yaml.Unmarshal(data, &doc); err != nil {
		t.Fatalf("cache file is not valid YAML: %v", err)
	}
	if doc.Cache == nil || doc.Cache.Git == nil {
		t.Fatal("cache file has no cache: git: section")
	}
	if _, ok := doc.Cache.Git.LatestTags["https://github.com/opencharly/example"]; !ok {
		t.Fatal("cache: git: latest_tags missing the seeded entry")
	}
}

func TestGitClientPreservesOtherKeys(t *testing.T) {
	dir := t.TempDir()
	cacheFile := filepath.Join(dir, "charly.yml")

	// Pre-existing per-host config with deploy + provides keys.
	existing := "version: 2026.240.1943\nprovides:\n    mcp:\n        - name: jupyter\n          url: http://x:8888/mcp\nweb-local:\n    pod:\n        image: web\n"
	if err := os.WriteFile(cacheFile, []byte(existing), 0o644); err != nil {
		t.Fatal(err)
	}

	client := NewGitClient(cacheFile)
	client.mu.Lock()
	client.latestTags["https://github.com/opencharly/example"] = gitCacheEntry{Value: "v1", Resolved: time.Now()}
	client.save()
	client.mu.Unlock()

	// The other keys must survive the cache write.
	data, err := os.ReadFile(cacheFile)
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Version  string `yaml:"version"`
		Provides *struct {
			MCP []struct {
				Name string `yaml:"name"`
			} `yaml:"mcp"`
		} `yaml:"provides"`
		WebLocal *struct {
			Pod *struct {
				Image string `yaml:"image"`
			} `yaml:"pod"`
		} `yaml:"web-local"`
		Cache *struct {
			Git *struct {
				LatestTags map[string]gitCacheEntry `yaml:"latest_tags"`
			} `yaml:"git"`
		} `yaml:"cache"`
	}
	if err := yaml.Unmarshal(data, &doc); err != nil {
		t.Fatalf("cache file is not valid YAML: %v", err)
	}
	if doc.Version != "2026.240.1943" {
		t.Fatalf("version key lost: %q", doc.Version)
	}
	if doc.Provides == nil || len(doc.Provides.MCP) != 1 || doc.Provides.MCP[0].Name != "jupyter" {
		t.Fatal("provides key lost or corrupted")
	}
	if doc.WebLocal == nil || doc.WebLocal.Pod == nil || doc.WebLocal.Pod.Image != "web" {
		t.Fatal("deploy node lost or corrupted")
	}
	if doc.Cache == nil || doc.Cache.Git == nil {
		t.Fatal("cache: git: section missing")
	}
	if _, ok := doc.Cache.Git.LatestTags["https://github.com/opencharly/example"]; !ok {
		t.Fatal("cache: git: latest_tags missing the seeded entry")
	}
}

func TestGitClientFreshFileHasCacheSection(t *testing.T) {
	dir := t.TempDir()
	cacheFile := filepath.Join(dir, "charly.yml")
	client := NewGitClient(cacheFile)

	// A fresh file (no pre-existing charly.yml) must carry a `cache:` section the
	// unified loader recognizes as a document directive, not an entity node.
	client.mu.Lock()
	client.latestTags["https://github.com/opencharly/example"] = gitCacheEntry{Value: "v1", Resolved: time.Now()}
	client.save()
	client.mu.Unlock()

	data, err := os.ReadFile(cacheFile)
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Cache *struct {
			Git *struct {
				LatestTags map[string]gitCacheEntry `yaml:"latest_tags"`
			} `yaml:"git"`
		} `yaml:"cache"`
	}
	if err := yaml.Unmarshal(data, &doc); err != nil {
		t.Fatalf("cache file is not valid YAML: %v", err)
	}
	if doc.Cache == nil || doc.Cache.Git == nil {
		t.Fatal("cache: git: section missing")
	}
	// The schema-versioning removal cutover dropped the per-host `version:` stamp:
	// a fresh cache file must carry NO top-level `version:` key (a closed-CUE
	// unknown field would make the file unloadable). This assertion FAILS if the
	// stamp write is reinstated.
	if strings.Contains(string(data), "version:") {
		t.Fatalf("fresh cache file must not carry a version: stamp, got:\n%s", data)
	}
}

func TestGitClientCacheSurface(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "cache.yml")
	g := NewGitClient(file)

	// CacheStatus starts at zero entries.
	if _, n := g.CacheStatus(); n != 0 {
		t.Fatalf("fresh client: status %d entries, want 0", n)
	}

	// Prime the maps directly (no network): the cache is consulted before any fetch.
	g.mu.Lock()
	g.latestTags["repo/A"] = gitCacheEntry{Value: "v1", Resolved: time.Now()}
	g.defaultBranches["https://github.com/opencharly/example"] = gitCacheEntry{Value: "main", Resolved: time.Now()}
	g.mu.Unlock()

	if _, n := g.CacheStatus(); n != 2 {
		t.Fatalf("primed: status %d entries, want 2", n)
	}

	// BypassCache: the switch is the mechanism every lookup honors before any cached
	// read (LatestTag/DefaultBranch/Download check !g.disabled first) — observable via
	// the field itself.
	g.BypassCache()
	if !g.disabled {
		t.Fatalf("bypass: disabled flag not set")
	}

	// ClearCache: entries drop, and the persisted FILE SURVIVES. That file is the per-host
	// deploy config, not a cache-only file — removing it wiped every deploy entry on a real
	// host (2026-11-24); see git_client_clear_test.go.
	if err := g.ClearCache(); err != nil {
		t.Fatalf("clear: %v", err)
	}
	if _, n := g.CacheStatus(); n != 0 {
		t.Fatalf("after clear: %d entries, want 0", n)
	}
	data, err := os.ReadFile(file)
	if err != nil {
		t.Fatalf("after clear: the config file must still exist: %v", err)
	}
	if strings.Contains(string(data), "opencharly/example") {
		t.Fatalf("after clear: the cache section still holds entries:\n%s", data)
	}
}

func TestGitClientSetBypassPersists(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "cache.yml")

	// SetBypass(true) persists the flag: a FRESH client (a new process) honors it.
	g := NewGitClient(file)
	if err := g.SetBypass(true); err != nil {
		t.Fatalf("set bypass: %v", err)
	}
	if !g.disabled {
		t.Fatalf("set bypass: disabled flag not set")
	}

	fresh := NewGitClient(file)
	if !fresh.disabled {
		t.Fatalf("fresh client after SetBypass(true): bypass not honored at construction")
	}

	// SetBypass(false) clears it: a fresh client resumes the cache.
	if err := g.SetBypass(false); err != nil {
		t.Fatalf("clear bypass: %v", err)
	}
	fresh2 := NewGitClient(file)
	if fresh2.disabled {
		t.Fatalf("fresh client after SetBypass(false): bypass still set")
	}
}

// The persisted HEAD-branch cache round-trips under its own key: git's "default branch" is a
// repository's HEAD branch, and the per-host cache names it `head_branch` (DESIGN D-DEF-1, D-NAME-3).
// This FAILS when the save and the load disagree on the key, or when either still writes the
// retired `default_branches`.
func TestGitClientHeadBranchPersists(t *testing.T) {
	file := filepath.Join(t.TempDir(), "charly.yml")
	repo := "https://github.com/opencharly/example"
	{
		g := NewGitClient(file)
		g.mu.Lock()
		g.defaultBranches[repo] = gitCacheEntry{Value: "main", Resolved: time.Now()}
		g.save()
		g.mu.Unlock()
	}
	raw, err := os.ReadFile(file)
	if err != nil {
		t.Fatalf("reading the per-host file: %v", err)
	}
	if !strings.Contains(string(raw), "head_branch:") || strings.Contains(string(raw), "default_branches") {
		t.Fatalf("the per-host cache must name the HEAD branch `head_branch`:\n%s", raw)
	}
	g := NewGitClient(file)
	g.mu.Lock()
	got := g.defaultBranches[repo].Value
	g.mu.Unlock()
	if got != "main" {
		t.Fatalf("a fresh client loaded HEAD branch %q, want main", got)
	}
}
