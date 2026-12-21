package refs

import (
	"os/exec"
	"strings"
	"testing"
)

// A reference resolves as D-REF-11 reads it: the git tag where a tag and a branch share a name, a
// CalVer name as a tag only, and a rev only as forty hex digits.
func TestGitResolveRefNames(t *testing.T) {
	dir := t.TempDir()
	git := func(args ...string) string {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", dir, "-c", "user.name=t", "-c", "user.email=t@example.invalid"}, args...)...)
		out, err := cmd.Output()
		if err != nil {
			t.Fatalf("git %v: %v", args, err)
		}
		return strings.TrimSpace(string(out))
	}
	git("init", "-q", "-b", "main")
	git("commit", "-q", "--allow-empty", "-m", "one")
	first := git("rev-parse", "HEAD")
	git("tag", "dup")
	git("commit", "-q", "--allow-empty", "-m", "two")
	second := git("rev-parse", "HEAD")
	git("branch", "dup")
	git("branch", "v2026.001.0000")
	git("branch", "feature/only")
	url := "file://" + dir

	for _, c := range []struct{ ref, want string }{
		{"dup", first},
		{"main", second},
		{first, first},
		{"v2026.001.0000", ""},
		{"only", ""},
		{second[:12], ""},
	} {
		got, err := GitResolveRef(url, c.ref)
		if c.want == "" {
			if err == nil {
				t.Errorf("GitResolveRef(%q) = %q, want an error", c.ref, got)
			}
			continue
		}
		if err != nil || got != c.want {
			t.Errorf("GitResolveRef(%q) = %q, %v, want %q", c.ref, got, err, c.want)
		}
	}
}
