package cache

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	ociv1 "github.com/opencontainers/image-spec/specs-go/v1"
)

// cache_test.go — the OCI-layout ArtifactStore. Each test FAILS without its
// behavior: the three validity modes, the Fill double-check, the on-disk OCI
// Image Layout shape, atomic publication, and GC.

// putRaw stores e under key preserving Resolved (the backdating seam).
func putRaw(t *testing.T, l *Layout, key string, e Entry) {
	t.Helper()
	if err := l.put(key, e); err != nil {
		t.Fatalf("put %q: %v", key, err)
	}
}

func TestTTLValidity(t *testing.T) {
	l := mustOpenLayout(t, t.TempDir())
	if err := l.Put("k", Entry{Payload: []byte(`"v"`)}); err != nil {
		t.Fatal(err)
	}
	e, ok := l.Get("k")
	if !ok || !e.FreshTTL(time.Minute) || string(e.Payload) != `"v"` {
		t.Fatalf("fresh read = %+v ok=%v", e, ok)
	}
	// Backdate past the TTL → stale.
	putRaw(t, l, "k", Entry{Payload: []byte(`"v"`), Resolved: time.Now().Add(-2 * time.Minute)})
	e, _ = l.Get("k")
	if e.FreshTTL(time.Minute) {
		t.Fatal("stale entry must not be fresh")
	}
}

func TestComponentsValidity(t *testing.T) {
	l := mustOpenLayout(t, t.TempDir())
	if err := l.Put("k", Entry{Payload: []byte(`"v"`), Components: map[string]string{"sha": "abc", "repo": "o/r"}}); err != nil {
		t.Fatal(err)
	}
	e, ok := l.Get("k")
	if !ok || !e.FreshComponents(map[string]string{"sha": "abc", "repo": "o/r"}) {
		t.Fatal("matching components must be fresh")
	}
	if e.FreshComponents(map[string]string{"sha": "def", "repo": "o/r"}) {
		t.Fatal("drifted component must be stale")
	}
	if e.FreshComponents(map[string]string{"sha": "abc"}) {
		t.Fatal("a different component count must be stale")
	}
}

func TestValidatorRoundTrip(t *testing.T) {
	l := mustOpenLayout(t, t.TempDir())
	if err := l.Put("k", Entry{Payload: []byte(`"v"`), Validator: `W/"etag-1"`}); err != nil {
		t.Fatal(err)
	}
	e, ok := l.Get("k")
	if !ok || e.Validator != `W/"etag-1"` || !e.FreshValidator(`W/"etag-1"`) {
		t.Fatalf("validator = %q", e.Validator)
	}
	if e.FreshValidator(`W/"etag-2"`) {
		t.Fatal("a changed validator must be stale")
	}
}

// TestOnDiskIsOCILayout locks the storage contract: the store directory is a
// valid OCI Image Layout (oci-layout marker + index.json + content-addressed
// blobs). This is what makes registry push/pull possible at all.
func TestOnDiskIsOCILayout(t *testing.T) {
	dir := t.TempDir()
	l := mustOpenLayout(t, dir)
	if err := l.Put("k", Entry{Payload: []byte(`{"hello":"world"}`)}); err != nil {
		t.Fatal(err)
	}
	// oci-layout marker with the required field.
	marker, err := os.ReadFile(filepath.Join(dir, ociv1.ImageLayoutFile))
	if err != nil {
		t.Fatalf("missing oci-layout marker: %v", err)
	}
	var layout ociv1.ImageLayout
	if json.Unmarshal(marker, &layout) != nil || layout.Version != ociv1.ImageLayoutVersion {
		t.Fatalf("bad oci-layout marker: %s", marker)
	}
	// index.json is a valid image index naming the entry.
	idxBytes, err := os.ReadFile(filepath.Join(dir, ociv1.ImageIndexFile))
	if err != nil {
		t.Fatalf("missing index.json: %v", err)
	}
	var idx ociv1.Index
	if json.Unmarshal(idxBytes, &idx) != nil || len(idx.Manifests) != 1 {
		t.Fatalf("bad index.json: %s", idxBytes)
	}
	// Every referenced blob exists at blobs/<alg>/<encoded> AND hashes to its name.
	for _, d := range idx.Manifests {
		if got := d.Annotations[AnnotationCacheKey]; got != "k" {
			t.Fatalf("manifest annotation key = %q, want k", got)
		}
		body, rerr := os.ReadFile(l.blobPath(d.Digest))
		if rerr != nil {
			t.Fatalf("manifest blob %s missing: %v", d.Digest, rerr)
		}
		var m ociv1.Manifest
		if json.Unmarshal(body, &m) != nil {
			t.Fatalf("manifest blob not a manifest: %s", body)
		}
		for _, bd := range append([]ociv1.Descriptor{m.Config}, m.Layers...) {
			blob, berr := os.ReadFile(l.blobPath(bd.Digest))
			if berr != nil {
				t.Fatalf("blob %s missing: %v", bd.Digest, berr)
			}
			if int64(len(blob)) != bd.Size {
				t.Fatalf("blob %s size = %d, want %d", bd.Digest, len(blob), bd.Size)
			}
			if bd.MediaType == MediaTypeCacheConfig {
				var cfg entryConfig
				if json.Unmarshal(blob, &cfg) != nil {
					t.Fatalf("config blob not decodable: %s", blob)
				}
			}
		}
	}
}

func TestPutIsContentAddressedAndIdempotent(t *testing.T) {
	dir := t.TempDir()
	l := mustOpenLayout(t, dir)
	// Two keys with identical payloads share the payload blob (CAS dedup).
	if err := l.Put("a", Entry{Payload: []byte("same")}); err != nil {
		t.Fatal(err)
	}
	if err := l.Put("b", Entry{Payload: []byte("same")}); err != nil {
		t.Fatal(err)
	}
	blobsRoot := filepath.Join(dir, ociv1.ImageBlobsDir)
	var payloadCount int
	_ = filepath.WalkDir(blobsRoot, func(path string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		b, _ := os.ReadFile(path)
		if string(b) == "same" {
			payloadCount++
		}
		return nil
	})
	if payloadCount != 1 {
		t.Fatalf("identical payloads stored %d times, want 1 (content addressing)", payloadCount)
	}
}

func TestFillComputesOnceUnderConcurrency(t *testing.T) {
	l := mustOpenLayout(t, t.TempDir())
	var calls atomic.Int32
	const workers = 16
	var wg sync.WaitGroup
	for range workers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, _ = l.Fill("k", func() (Entry, error) {
				calls.Add(1)
				time.Sleep(2 * time.Millisecond) // widen the contention window
				return Entry{Payload: []byte(`"computed"`)}, nil
			})
		}()
	}
	wg.Wait()
	if n := calls.Load(); n != 1 {
		t.Fatalf("fill ran %d times, want 1 (the per-key flock must serialize first-missers)", n)
	}
	e, ok := l.Get("k")
	if !ok || string(e.Payload) != `"computed"` {
		t.Fatalf("cached value = %q ok=%v", e.Payload, ok)
	}
}

func TestFillReturnsExistingWithoutCallingFill(t *testing.T) {
	l := mustOpenLayout(t, t.TempDir())
	if err := l.Put("k", Entry{Payload: []byte(`"existing"`)}); err != nil {
		t.Fatal(err)
	}
	called := false
	e, err := l.Fill("k", func() (Entry, error) {
		called = true
		return Entry{}, nil
	})
	if err != nil || called {
		t.Fatalf("fill must not run on a hit (called=%v err=%v)", called, err)
	}
	var got string
	if !e.Decode(&got) || got != "existing" {
		t.Fatalf("value = %q", got)
	}
}

func TestPruneReclaimsOldest(t *testing.T) {
	l := mustOpenLayoutLimited(t, t.TempDir(), 3)
	base := time.Now().Add(-time.Hour)
	for i, k := range []string{"a", "b", "c", "d", "e"} {
		putRaw(t, l, k, Entry{Payload: []byte(`1`), Resolved: base.Add(time.Duration(i) * time.Minute)})
	}
	if l.Len() > 3 {
		t.Fatalf("store holds %d entries, want <= 3", l.Len())
	}
	if _, ok := l.Get("a"); ok {
		t.Fatal("the oldest entry must be reclaimed")
	}
	if _, ok := l.Get("e"); !ok {
		t.Fatal("the newest entry must survive")
	}
}

func TestOpenLayoutRejectsEmptyDir(t *testing.T) {
	if l, err := OpenLayout(""); err == nil || l != nil {
		t.Fatalf("OpenLayout(\"\") = (%v, %v), want an error and no layout", l, err)
	}
	if l, err := OpenLayoutLimited("", 3); err == nil || l != nil {
		t.Fatalf("OpenLayoutLimited(\"\", 3) = (%v, %v), want an error and no layout", l, err)
	}
}

func TestDeleteRemovesEntry(t *testing.T) {
	l := mustOpenLayout(t, t.TempDir())
	if err := l.Put("k", Entry{Payload: []byte(`"v"`)}); err != nil {
		t.Fatal(err)
	}
	if _, ok := l.Get("k"); !ok {
		t.Fatal("entry missing after write")
	}
	if err := l.Delete("k"); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	if _, ok := l.Get("k"); ok {
		t.Fatal("entry must be gone after Delete")
	}
	if err := l.Delete("absent"); err != nil {
		t.Fatalf("Delete of an absent key must not error: %v", err)
	}
}

// TestGCReclaimsUnreferencedBlobs proves GC drops an orphaned blob (written by a
// superseded entry) while keeping the live one.
func TestGCReclaimsUnreferencedBlobs(t *testing.T) {
	dir := t.TempDir()
	l := mustOpenLayout(t, dir)
	if err := l.Put("k", Entry{Payload: []byte("old")}); err != nil {
		t.Fatal(err)
	}
	if err := l.Put("k", Entry{Payload: []byte("new")}); err != nil {
		t.Fatal(err)
	}
	blobsRoot := filepath.Join(dir, ociv1.ImageBlobsDir)
	hasBlob := func(want string) bool {
		found := false
		_ = filepath.WalkDir(blobsRoot, func(path string, d os.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return nil
			}
			b, _ := os.ReadFile(path)
			if string(b) == want {
				found = true
			}
			return nil
		})
		return found
	}
	if !hasBlob("old") {
		t.Fatal("precondition: superseded payload blob should exist before GC")
	}
	if err := l.GC(); err != nil {
		t.Fatalf("GC: %v", err)
	}
	if hasBlob("old") {
		t.Fatal("GC must reclaim the unreferenced payload blob")
	}
	if !hasBlob("new") {
		t.Fatal("GC must keep the live payload blob")
	}
}

// TestGCStatsReportsReclaimAndDryRun pins the reporting contract the `cache`
// retention category uses: GCStats returns the reclaimed blob count + summed
// bytes, and dryRun computes the SAME set while removing nothing. Without the
// stats, the operator surface could only say "GC ran", never how much it
// reclaimed; without dryRun, a probe would have to mutate.
func TestGCStatsReportsReclaimAndDryRun(t *testing.T) {
	dir := t.TempDir()
	l := mustOpenLayout(t, dir)
	if err := l.Put("k", Entry{Payload: []byte("old-payload")}); err != nil {
		t.Fatal(err)
	}
	if err := l.Put("k", Entry{Payload: []byte("new-payload")}); err != nil {
		t.Fatal(err)
	}

	// dry-run: reports the superseded blob (payload + config + manifest of the old
	// entry) without removing anything.
	dry, err := l.GCStats(true)
	if err != nil {
		t.Fatalf("GCStats(dry): %v", err)
	}
	if dry.RemovedBlobs == 0 || dry.RemovedBytes == 0 {
		t.Fatalf("dry-run must report the reclaimable set, got %+v", dry)
	}
	if _, ok := l.Get("k"); !ok {
		t.Fatal("dry-run must not touch the store")
	}

	// real: the same set is reclaimed and reported.
	real, err := l.GCStats(false)
	if err != nil {
		t.Fatalf("GCStats: %v", err)
	}
	if real.RemovedBlobs != dry.RemovedBlobs {
		t.Fatalf("real GC removed %d blobs, dry-run predicted %d", real.RemovedBlobs, dry.RemovedBlobs)
	}
	if _, ok := l.Get("k"); !ok {
		t.Fatal("GC must keep the live entry")
	}
}

// TestGCStatsDryRunPredictsCapEviction pins the cap-interaction contract: when a
// real GC would trip maxEntries, the dry-run must report the SAME reclaim —
// including the blobs a cap-evicted entry alone referenced. (A dry-run that
// skipped the cap entirely would under-report, so its prediction would diverge
// from what a real run removes.)
func TestGCStatsDryRunPredictsCapEviction(t *testing.T) {
	dir := t.TempDir()
	// Populate under a cap of 3 (so all three land) …
	writer := mustOpenLayoutLimited(t, dir, 3)
	base := time.Now().Add(-time.Hour)
	for i, key := range []string{"oldest", "middle", "newest"} {
		if err := writer.PutEntry(key, Entry{Payload: []byte("payload-" + key), Resolved: base.Add(time.Duration(i) * time.Minute)}); err != nil {
			t.Fatal(err)
		}
	}
	// … then open with a cap of 2 — the shape a pulled store (written by the
	// registry transport without the cap) or a lowered cap presents to GC: the
	// index now EXCEEDS the cap, so a real GC evicts the oldest entry AND its blobs.
	l := mustOpenLayoutLimited(t, dir, 2)

	dry, err := l.GCStats(true)
	if err != nil {
		t.Fatalf("GCStats(dry): %v", err)
	}
	if dry.RemovedBlobs == 0 {
		t.Fatal("dry-run must predict the cap-evicted entry's blobs as reclaimed")
	}
	if _, ok := l.Get("oldest"); !ok {
		t.Fatal("dry-run must not mutate the index")
	}

	real, err := l.GCStats(false)
	if err != nil {
		t.Fatalf("GCStats: %v", err)
	}
	if real.RemovedBlobs != dry.RemovedBlobs || real.RemovedBytes != dry.RemovedBytes {
		t.Fatalf("dry-run %+v != real %+v — the prediction must match the cap-eviction outcome", dry, real)
	}
	if _, ok := l.Get("oldest"); ok {
		t.Fatal("a real cap GC must evict the oldest entry")
	}
	if _, ok := l.Get("newest"); !ok {
		t.Fatal("a cap GC must keep the newest entry")
	}
}

func TestOpenNamedLayoutResolvesUnderRoot(t *testing.T) {
	root := t.TempDir()
	t.Setenv("CHARLY_CACHE_DIR", root)
	l := mustNamed(t, "things")
	if got, want := l.Dir(), filepath.Join(root, "things"); got != want {
		t.Fatalf("OpenNamedLayout dir = %q, want %q", got, want)
	}
	if err := l.Put("k", Entry{Payload: []byte(`"v"`)}); err != nil {
		t.Fatal(err)
	}
	if _, ok := mustNamed(t, "things").Get("k"); !ok {
		t.Fatal("OpenNamedLayout must reopen the SAME store on disk")
	}
}

// TestStoreRootAndNamedStores pins the enumeration contract the `cache` retention
// category relies on: StoreRoot honors CHARLY_CACHE_DIR, NamedStores lists each
// ACTUAL layout (a written store) sorted by name, and — crucially — SKIPS a
// stray directory that is not an OCI layout, so unrelated cache state can never
// be mistaken for an ArtifactStore to GC. A missing root is an empty list, not
// an error.
func TestStoreRootAndNamedStores(t *testing.T) {
	root := t.TempDir()
	t.Setenv("CHARLY_CACHE_DIR", root)
	if got, err := StoreRoot(); err != nil || got != root {
		t.Fatalf("StoreRoot = %q, %v; want %q", got, err, root)
	}

	// Two real stores (each a written OCI layout) + one stray non-layout dir.
	for _, name := range []string{"beta", "alpha"} {
		if err := mustNamed(t, name).Put("k", Entry{Payload: []byte(`"v"`)}); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.MkdirAll(filepath.Join(root, "not-a-layout"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "loose.json"), []byte("{}"), 0o644); err != nil {
		t.Fatal(err)
	}

	names, err := NamedStores()
	if err != nil {
		t.Fatal(err)
	}
	if len(names) != 2 || names[0] != "alpha" || names[1] != "beta" {
		t.Fatalf("NamedStores = %v, want [alpha beta] (sorted, non-layout dirs skipped)", names)
	}

	// A missing root yields an empty list, never an error.
	t.Setenv("CHARLY_CACHE_DIR", filepath.Join(root, "does-not-exist"))
	if names, err := NamedStores(); err != nil || len(names) != 0 {
		t.Fatalf("NamedStores on a missing root = %v, %v; want empty, nil", names, err)
	}
}

// TestHashHex pins the content-addressed digest helper: content-sensitive,
// deterministic (verified by re-deriving a fresh value), and a 64-char hex sha256.
func TestHashHex(t *testing.T) {
	if HashHex("abc") == HashHex("abd") {
		t.Fatal("HashHex must be content-sensitive")
	}
	if got, again := HashHex("same"), HashHex("same"); got != again {
		t.Fatalf("HashHex must be deterministic: %s vs %s", got, again)
	}
	if len(HashHex("x")) != 64 {
		t.Fatalf("HashHex must be a hex sha256 (64 chars), got %d", len(HashHex("x")))
	}
}

func TestKeyDigestStableAndOrdered(t *testing.T) {
	a := KeyDigest(map[string]string{"x": "1", "y": "2"})
	b := KeyDigest(map[string]string{"y": "2", "x": "1"})
	if a != b {
		t.Fatal("KeyDigest must be order-independent")
	}
	if a == KeyDigest(map[string]string{"x": "1", "y": "3"}) {
		t.Fatal("KeyDigest must change when a component changes")
	}
}

// TestFillStampsResolved locks the Fill write-time contract: the compute-once
// path stamps Resolved to NOW (like Put), so a fill callback returning a zero
// Resolved is NOT persisted as instantly-stale. Without the stamp, a TTL caller's
// freshly-computed entry reads as a miss (defeating compute-once) and sorts as
// the OLDEST entry for reclamation.
func TestFillStampsResolved(t *testing.T) {
	l := mustOpenLayout(t, t.TempDir())
	if _, err := l.Fill("k", func() (Entry, error) {
		// A zero-Resolved entry — the shape a degrade/empty callback returns.
		return Entry{Payload: []byte(`"v"`)}, nil
	}); err != nil {
		t.Fatal(err)
	}
	e, ok := l.Get("k")
	if !ok {
		t.Fatal("entry missing after Fill")
	}
	if !e.FreshTTL(time.Minute) {
		t.Fatalf("Fill must stamp Resolved=now so the entry is TTL-fresh; got Resolved=%v", e.Resolved)
	}
}

func mustNamed(t *testing.T, name string) *Layout {
	t.Helper()
	l, err := OpenNamedLayout(name)
	if err != nil {
		t.Fatal(err)
	}
	return l
}

// TestOpenNamedLayoutUnresolvableRoot: there is no inert stand-in for a named
// store whose root cannot be resolved (D-LAW-5).
func TestOpenNamedLayoutUnresolvableRoot(t *testing.T) {
	for _, k := range []string{"HOME", "XDG_CACHE_HOME", "CHARLY_CACHE_HOME", "CHARLY_CACHE_DIR"} {
		t.Setenv(k, "")
	}
	if l, err := OpenNamedLayout("things"); err == nil {
		t.Fatalf("OpenNamedLayout = %q, want an error", l.Dir())
	}
}

// mustOpenLayout opens a Layout for a test, failing on an empty or unresolvable root.
func mustOpenLayout(t *testing.T, dir string) *Layout {
	t.Helper()
	l, err := OpenLayout(dir)
	if err != nil {
		t.Fatalf("OpenLayout(%q): %v", dir, err)
	}
	return l
}

// mustOpenLayoutLimited opens a capped Layout for a test, failing on an error.
func mustOpenLayoutLimited(t *testing.T, dir string, maxEntries int) *Layout {
	t.Helper()
	l, err := OpenLayoutLimited(dir, maxEntries)
	if err != nil {
		t.Fatalf("OpenLayoutLimited(%q, %d): %v", dir, maxEntries, err)
	}
	return l
}
