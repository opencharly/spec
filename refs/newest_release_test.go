package refs

import (
	"errors"
	"net/http/httptest"
	"os/exec"
	"strings"
	"testing"
)

// taggedRepo is a repository with one commit per tag, and a branch and a tag that are no releases.
func taggedRepo(t *testing.T, tags ...string) string {
	t.Helper()
	dir := t.TempDir()
	run := func(args ...string) {
		cmd := exec.Command("git", append([]string{"-C", dir, "-c", "user.name=t", "-c", "user.email=t@example.com"}, args...)...)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	run("init", "-q", "--initial-branch=main")
	run("commit", "-q", "--allow-empty", "-m", "first")
	run("branch", "latest")
	for _, tag := range tags {
		run("commit", "-q", "--allow-empty", "-m", tag)
		run("tag", "-a", "-m", tag, tag)
	}
	return dir
}

// TestTheNewestReleaseIsACalVerTag (D-REF-11): the highest tag of another form is no release, and `latest` is the
// newest one, whatever branch has that name.
func TestTheNewestReleaseIsACalVerTag(t *testing.T) {
	dir := taggedRepo(t, "v2026.350.0001", "v2026.351.0408", "v2026.99.1", "v0.2026357.1", "v3000.1.1", "nightly")
	release, err := GitNewestRelease(dir)
	if err != nil || release != "v2026.351.0408" {
		t.Errorf("the newest release = %q, %v", release, err)
	}
	want, err := GitResolveRef(dir, "v2026.351.0408")
	if err != nil {
		t.Fatal(err)
	}
	if got, err := GitResolveRef(dir, "latest"); got != want || err != nil {
		t.Errorf("latest = %s, %v; want %s", got, err, want)
	}
}

// TestNoReleaseIsNotAHostThatDoesNotSay: a caller tells a repository without a release from a host that names none.
func TestNoReleaseIsNotAHostThatDoesNotSay(t *testing.T) {
	useFastGitOp(t)
	for name, dir := range map[string]string{"no tag": taggedRepo(t), "no release": taggedRepo(t, "v1.0.0")} {
		if _, err := GitNewestRelease(dir); !errors.Is(err, ErrNoRelease) {
			t.Errorf("%s: %v", name, err)
		}
		if _, err := GitResolveRef(dir, "latest"); !errors.Is(err, ErrNoRelease) {
			t.Errorf("%s: latest: %v", name, err)
		}
	}
	ts := httptest.NewServer(&gitBackend{root: newBareGitRepo(t)})
	defer ts.Close()
	if _, err := GitNewestRelease(ts.URL + "/missing.git"); err == nil || errors.Is(err, ErrNoRelease) || !strings.Contains(err.Error(), "missing.git") {
		t.Errorf("a host without the repository: %v", err)
	}
}
