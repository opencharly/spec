package refs

import (
	"os"
	"path/filepath"
	"testing"
)

// TestGitClientDownloadRefusesDeadCachePath is the content-validity gate for the download memo
// (RCA 2026-09-06 — the same class the materialized-tree cache fixed with component drift
// detection): a memoised PATH is only valid while its export EXISTS. A wiped or evicted
// repo-cache dir must NOT be served — the downloader repopulates it on the next call.
func TestGitClientDownloadRefusesDeadCachePath(t *testing.T) {
	dir := t.TempDir()
	client := NewGitClient()

	// Materialize a "downloaded" export + memoise its path.
	export := filepath.Join(dir, "export")
	if err := os.MkdirAll(export, 0o755); err != nil {
		t.Fatalf("create export: %v", err)
	}
	// A live memo entry must also be a CERTIFIED export (v2 provenance, no declared
	// submodules) — path presence alone is not validity (see the uncertified arm below).
	if err := WriteRepoCacheProvenance(export, "0123456789012345678901234567890123456789"); err != nil {
		t.Fatalf("write provenance: %v", err)
	}
	client.mu.Lock()
	client.downloads["github.com/opencharly/example@v2026.240.0001"] = export
	client.mu.Unlock()

	calls := 0
	downloader := func(repoPath, version string) (string, error) {
		calls++
		return export, nil
	}

	got, err := client.Download("github.com/opencharly/example", "v2026.240.0001", downloader)
	if err != nil || got != export || calls != 0 {
		t.Fatalf("a LIVE, CERTIFIED memo entry must be served without re-download (got=%q err=%v calls=%d)", got, err, calls)
	}

	// Evict the export (the repo-cache wipe): the memoised path is now DEAD.
	if err := os.RemoveAll(export); err != nil {
		t.Fatalf("evict export: %v", err)
	}
	got2, err := client.Download("github.com/opencharly/example", "v2026.240.0001", downloader)
	if err != nil || got2 != export || calls != 1 {
		t.Fatalf("a DEAD memo path must re-download (got=%q err=%v calls=%d, want calls=1)", got2, err, calls)
	}
}

// TestGitClientDownloadRefusesUncertifiedExport: a memoised path that can no longer certify what
// it holds (no provenance sidecar) is downloaded again, never served because it exists.
func TestGitClientDownloadRefusesUncertifiedExport(t *testing.T) {
	dir := t.TempDir()
	client := NewGitClient()

	// An export that CANNOT certify what it holds: the directory exists, the v2 provenance
	// sidecar does not (a wiped cache, a pre-v2 legacy export, or a half-published tree).
	uncertified := filepath.Join(dir, "export-uncertified")
	if err := os.MkdirAll(uncertified, 0o755); err != nil {
		t.Fatalf("create export: %v", err)
	}
	if _, ok := ReadRepoCacheProvenance(uncertified); ok {
		t.Fatalf("fixture must not carry provenance")
	}

	client.mu.Lock()
	client.downloads["github.com/opencharly/example@main"] = uncertified
	client.mu.Unlock()

	calls := 0
	fresh := filepath.Join(dir, "export-fresh")
	if err := os.MkdirAll(fresh, 0o755); err != nil {
		t.Fatalf("create fresh export: %v", err)
	}
	downloader := func(repoPath, version string) (string, error) {
		calls++
		return fresh, nil
	}

	got, err := client.Download("github.com/opencharly/example", "main", downloader)
	if err != nil {
		t.Fatalf("Download: %v", err)
	}
	if calls != 1 {
		t.Fatalf("an UNCERTIFIED export must NOT be served from the memo: the downloader must run "+
			"(calls=%d, want 1) — a path that exists is not a path whose content is certified", calls)
	}
	if got != fresh {
		t.Fatalf("Download returned %q, want the freshly downloaded %q", got, fresh)
	}
}
