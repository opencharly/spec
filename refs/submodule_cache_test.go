package refs

import (
	"testing"
	"time"
)

// submodule_cache_test.go — the persistent submodule-populated verdict cache.
// Each test FAILS without its behavior.

func TestSubmoduleCacheRoundTrip(t *testing.T) {
	t.Setenv("CHARLY_CACHE_DIR", t.TempDir())
	mustWrite(t, "/tmp/repo1", true)
	mustWrite(t, "/tmp/repo2", false)
	got, ok, _ := readSubmoduleCache("/tmp/repo1")
	if !ok || !got {
		t.Fatalf("readSubmoduleCache(repo1): got %v, ok %v", got, ok)
	}
	got, ok, _ = readSubmoduleCache("/tmp/repo2")
	if !ok || got {
		t.Fatalf("readSubmoduleCache(repo2): got %v, ok %v", got, ok)
	}
	if _, ok, _ := readSubmoduleCache("/tmp/repo3"); ok {
		t.Fatal("readSubmoduleCache(repo3): unknown path should miss")
	}
}

func TestSubmoduleCacheTTLExpiry(t *testing.T) {
	t.Setenv("CHARLY_CACHE_DIR", t.TempDir())
	mustWrite(t, "/tmp/repo1", true)
	// Backdate the entry beyond the TTL through the shared Store's PutEntry seam.
	store, err := submoduleCacheStore()
	if err != nil {
		t.Fatal(err)
	}
	e, ok := store.Get("/tmp/repo1")
	if !ok {
		t.Fatal("store.Get: entry missing after write")
	}
	e.Resolved = time.Now().Add(-2 * submoduleCacheTTL)
	_ = store.PutEntry("/tmp/repo1", e)
	if _, ok, _ := readSubmoduleCache("/tmp/repo1"); ok {
		t.Fatal("readSubmoduleCache: stale entry should miss")
	}
}

// TestSubmoduleCacheUnresolvableRoot: a cache root that cannot be resolved is the
// caller's error, never a silent miss (D-LAW-5).
func TestSubmoduleCacheUnresolvableRoot(t *testing.T) {
	for _, k := range []string{"HOME", "XDG_CACHE_HOME", "CHARLY_CACHE_HOME", "CHARLY_CACHE_DIR"} {
		t.Setenv(k, "")
	}
	if err := writeSubmoduleCache("/tmp/repo1", true); err == nil {
		t.Fatal("writeSubmoduleCache: want the root's error")
	}
	if _, _, err := readSubmoduleCache("/tmp/repo1"); err == nil {
		t.Fatal("readSubmoduleCache: want the root's error")
	}
}

func mustWrite(t *testing.T, cachePath string, populated bool) {
	t.Helper()
	if err := writeSubmoduleCache(cachePath, populated); err != nil {
		t.Fatal(err)
	}
}
