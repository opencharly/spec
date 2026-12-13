package refs

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func digestFixture(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	for name, body := range map[string]string{"a": "one", "sub/b": "two", "sub-c": "three"} {
		path := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink("a", filepath.Join(dir, "link")); err != nil {
		t.Fatal(err)
	}
	return dir
}

func mustDigest(t *testing.T, dir string) string {
	t.Helper()
	d, err := TreeDigest(dir)
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func TestTreeDigestFollowsContentModeLinkAndName(t *testing.T) {
	base := mustDigest(t, digestFixture(t))
	if again := mustDigest(t, digestFixture(t)); again != base {
		t.Fatalf("two identical trees digest differently: %s, %s", base, again)
	}
	for name, change := range map[string]func(dir string) error{
		"content": func(dir string) error { return os.WriteFile(filepath.Join(dir, "sub/b"), []byte("2"), 0o644) },
		"mode":    func(dir string) error { return os.Chmod(filepath.Join(dir, "a"), 0o755) },
		"name":    func(dir string) error { return os.Rename(filepath.Join(dir, "a"), filepath.Join(dir, "z")) },
		"target": func(dir string) error {
			link := filepath.Join(dir, "link")
			if err := os.Remove(link); err != nil {
				return err
			}
			return os.Symlink("sub-c", link)
		},
	} {
		dir := digestFixture(t)
		if err := change(dir); err != nil {
			t.Fatal(err)
		}
		if mustDigest(t, dir) == base {
			t.Errorf("a changed %s left the digest unchanged", name)
		}
	}
}

func TestTreeDigestSkipsGitEntriesAtAnyDepth(t *testing.T) {
	dir := digestFixture(t)
	base := mustDigest(t, dir)
	if err := os.WriteFile(filepath.Join(dir, "sub", ".git"), []byte("gitdir: /elsewhere"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(dir, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, ".git", "HEAD"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := mustDigest(t, dir); got != base {
		t.Fatalf("a .git entry changed the digest: %s, want %s", got, base)
	}
}

func TestVerifyTreeNamesBothDigests(t *testing.T) {
	dir := digestFixture(t)
	want := mustDigest(t, dir)
	if err := VerifyTree(dir, want); err != nil {
		t.Fatal(err)
	}
	zero := "sha256:" + strings.Repeat("0", 64)
	err := VerifyTree(dir, zero)
	if err == nil || !strings.Contains(err.Error(), zero) || !strings.Contains(err.Error(), want) {
		t.Fatalf("mismatch error = %v", err)
	}
}
