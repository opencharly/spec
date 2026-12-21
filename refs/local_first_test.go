package refs

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/opencharly/spec/proc"
	"github.com/opencharly/spec/spec"
)

// local_first_test.go pins D-STORE-5: a stored ref is used as it is, and only a refresh asks
// upstream.

// cacheRig is a local bare remote plus an isolated cache and per-host document.
type cacheRig struct {
	t            *testing.T
	remote, work string
}

func newCacheRig(t *testing.T) *cacheRig {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not available")
	}
	root := t.TempDir()
	t.Setenv("CHARLY_CACHE_DIR", filepath.Join(root, "cache"))
	t.Setenv(spec.DeployConfigEnv, filepath.Join(root, "charly.yml"))
	t.Setenv(proc.RefreshEnv, "")
	r := &cacheRig{t: t, remote: filepath.Join(root, "remote.git"), work: filepath.Join(root, "work")}
	r.git(root, "init", "--bare", "-q", "-b", "main", r.remote)
	r.git(root, "init", "-q", "-b", "main", r.work)
	r.git(r.work, "remote", "add", "origin", r.remote)
	r.commit("v1")
	return r
}

func (r *cacheRig) git(dir string, args ...string) {
	r.t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@t", "GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@t")
	if out, err := cmd.CombinedOutput(); err != nil {
		r.t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}

func (r *cacheRig) commit(content string) {
	r.t.Helper()
	if err := os.WriteFile(filepath.Join(r.work, "marker.txt"), []byte(content), 0o644); err != nil {
		r.t.Fatal(err)
	}
	r.git(r.work, "add", "marker.txt")
	r.git(r.work, "commit", "-q", "-m", content)
	r.git(r.work, "push", "-q", "origin", "main")
}

func (r *cacheRig) url() string { return "file://" + r.remote }

// offline removes the remote: any upstream question now fails.
func (r *cacheRig) offline() {
	r.t.Helper()
	if err := os.Rename(r.remote, r.remote+".gone"); err != nil {
		r.t.Fatal(err)
	}
}

func (r *cacheRig) online() {
	r.t.Helper()
	if err := os.Rename(r.remote+".gone", r.remote); err != nil {
		r.t.Fatal(err)
	}
}

func marker(t *testing.T, dir string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(dir, "marker.txt"))
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func useRemote(t *testing.T, url func(repoPath string) string) {
	t.Helper()
	prev := repoURLFor
	repoURLFor = url
	t.Cleanup(func() { repoURLFor = prev })
}

func TestStoredRefsAreServedWithoutUpstream(t *testing.T) {
	r := newCacheRig(t)
	r.git(r.work, "tag", "v2026.001.0001")
	r.git(r.work, "push", "-q", "origin", "v2026.001.0001")
	for _, version := range []string{"main", "v2026.001.0001"} {
		for _, mode := range []fetchMode{fetchProject, fetchFiles} {
			if _, err := downloadRepoFromMode(r.url(), "local/test", version, mode); err != nil {
				t.Fatalf("first download of %s: %v", version, err)
			}
		}
	}
	r.commit("v2")
	r.offline()
	for _, version := range []string{"main", "v2026.001.0001"} {
		for _, mode := range []fetchMode{fetchProject, fetchFiles} {
			dir, err := downloadRepoFromMode(r.url(), "local/test", version, mode)
			if err != nil {
				t.Fatalf("%s offline: %v", version, err)
			}
			if got := marker(t, dir); got != "v1" {
				t.Fatalf("%s = %q, want the stored v1", version, got)
			}
		}
	}
}

func TestDamagedExportIsFetchedAgain(t *testing.T) {
	r := newCacheRig(t)
	dir, err := downloadRepoFromMode(r.url(), "local/test", "main", fetchProject)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(RefProvenancePath(dir)); err != nil {
		t.Fatal(err)
	}
	r.commit("v2")
	dir, err = downloadRepoFromMode(r.url(), "local/test", "main", fetchProject)
	if err != nil {
		t.Fatal(err)
	}
	if got := marker(t, dir); got != "v2" {
		t.Fatalf("an export without provenance was served: %q", got)
	}
}

func TestRefreshEnvReResolvesAMovedBranch(t *testing.T) {
	r := newCacheRig(t)
	if _, err := downloadRepoFromMode(r.url(), "local/env", "main", fetchProject); err != nil {
		t.Fatal(err)
	}
	r.commit("v2")
	t.Setenv(proc.RefreshEnv, "1")
	dir, err := downloadRepoFromMode(r.url(), "local/env", "main", fetchProject)
	if err != nil {
		t.Fatal(err)
	}
	if got := marker(t, dir); got != "v2" {
		t.Fatalf("with %s set = %q, want v2", proc.RefreshEnv, got)
	}
}

// Refresh downloads what moved, leaves everything else exactly as it was, and never empties.
func TestRefreshUpdatesOnlyWhatMoved(t *testing.T) {
	r, still := newCacheRig(t), newCacheRig(t)
	t.Setenv("CHARLY_CACHE_DIR", filepath.Join(t.TempDir(), "cache"))
	urls := map[string]string{"github.com/o/moved": r.url(), "github.com/o/still": still.url()}
	useRemote(t, func(p string) string { return urls[p] })

	dirs := map[string]string{}
	for repo, url := range urls {
		dir, err := downloadRepoFromMode(url, repo, "main", fetchProject)
		if err != nil {
			t.Fatal(err)
		}
		dirs[repo] = dir
	}
	before, err := os.Stat(dirs["github.com/o/still"])
	if err != nil {
		t.Fatal(err)
	}
	r.commit("v2")

	// A reader running alongside always finds a complete copy.
	stop, broken := make(chan struct{}), atomic.Int32{}
	done := make(chan struct{})
	go func() {
		defer close(done)
		for {
			select {
			case <-stop:
				return
			default:
			}
			dir, err := downloadRepoFromMode(r.url(), "github.com/o/moved", "main", fetchProject)
			if err != nil {
				broken.Add(1)
				continue
			}
			if _, ok := ReadRepoCacheProvenance(dir); !ok {
				broken.Add(1)
			}
		}
	}()

	results, err := NewGitClient("").Refresh(nil)
	close(stop)
	<-done
	if err != nil {
		t.Fatalf("Refresh: %v", err)
	}
	if n := broken.Load(); n != 0 {
		t.Fatalf("a reader found no usable copy %d time(s) during the refresh", n)
	}
	changed := map[string]bool{}
	for _, res := range results {
		if res.Changed() {
			changed[res.Repo] = true
		}
	}
	if len(results) != 2 || len(changed) != 1 || !changed["github.com/o/moved"] {
		t.Fatalf("results = %+v, want two checked and only moved changed", results)
	}
	if got := marker(t, dirs["github.com/o/moved"]); got != "v2" {
		t.Fatalf("moved = %q, want v2", got)
	}
	after, err := os.Stat(dirs["github.com/o/still"])
	if err != nil {
		t.Fatal(err)
	}
	if !os.SameFile(before, after) || !before.ModTime().Equal(after.ModTime()) {
		t.Fatal("an unmoved export was replaced")
	}
}

func TestRefreshKeepsTheOldCopyWhenUpstreamFails(t *testing.T) {
	r := newCacheRig(t)
	useRemote(t, func(string) string { return r.url() })
	dir, err := downloadRepoFromMode(r.url(), "github.com/o/r", "main", fetchProject)
	if err != nil {
		t.Fatal(err)
	}
	r.offline()
	results, err := NewGitClient("").Refresh(nil)
	if err == nil || len(results) != 1 || results[0].Err == nil {
		t.Fatalf("Refresh offline = %+v, %v, want the failure reported", results, err)
	}
	if got := marker(t, dir); got != "v1" {
		t.Fatalf("old copy = %q, want v1", got)
	}
	r.online()
}

func TestRefreshReportsADeletedBranchWithoutFailing(t *testing.T) {
	r := newCacheRig(t)
	useRemote(t, func(string) string { return r.url() })
	r.git(r.work, "push", "-q", "origin", "main:feat/gone")
	dir, err := downloadRepoFromMode(r.url(), "github.com/o/r", "feat/gone", fetchProject)
	if err != nil {
		t.Fatal(err)
	}
	r.git(r.work, "push", "-q", "origin", ":feat/gone")
	results, err := NewGitClient("").Refresh([]string{"o/r"})
	if err != nil {
		t.Fatalf("Refresh: %v", err)
	}
	if len(results) != 1 || !results[0].Gone || results[0].Ref != "feat/gone" {
		t.Fatalf("results = %+v, want feat/gone reported gone", results)
	}
	if got := marker(t, dir); got != "v1" {
		t.Fatalf("copy of a deleted branch = %q, want it kept", got)
	}
	if _, err := NewGitClient("").Refresh([]string{"o/never"}); err == nil || !strings.Contains(err.Error(), "o/never") {
		t.Fatalf("Refresh of an uncached repo = %v, want it named", err)
	}
}

// Stored branch names and tags are answers at any age; a refresh replaces them.
func TestStoredNamesHaveNoExpiry(t *testing.T) {
	t.Setenv(proc.RefreshEnv, "")
	file := filepath.Join(t.TempDir(), "charly.yml")
	t.Setenv(spec.DeployConfigEnv, file)
	t.Setenv("CHARLY_CACHE_DIR", t.TempDir())
	const repo = "https://github.com/o/r"
	old := time.Now().Add(-365 * 24 * time.Hour)
	seed := NewGitClient(file)
	seed.latestTags[repo] = gitCacheEntry{Value: "v1", Resolved: old}
	seed.defaultBranches[repo] = gitCacheEntry{Value: "main", Resolved: old}
	seed.save()

	online := false
	prevTag, prevBranch := gitLatestTagFetch, gitDefaultBranchFn
	t.Cleanup(func() { gitLatestTagFetch, gitDefaultBranchFn = prevTag, prevBranch })
	fetch := func(answer string) func(string) (string, error) {
		return func(string) (string, error) {
			if !online {
				return "", errors.New("offline")
			}
			return answer, nil
		}
	}
	gitLatestTagFetch, gitDefaultBranchFn = fetch("v2"), fetch("trunk")

	g := NewGitClient(file)
	if tag, err := g.LatestTag(repo); err != nil || tag != "v1" {
		t.Fatalf("LatestTag = %q, %v, want the stored v1", tag, err)
	}
	if branch, err := g.DefaultBranch(repo); err != nil || branch != "main" {
		t.Fatalf("DefaultBranch = %q, %v, want the stored main", branch, err)
	}

	online = true
	asked := 0
	prevAll := lsRemoteAll
	t.Cleanup(func() { lsRemoteAll = prevAll })
	lsRemoteAll = func(string) (string, error) {
		asked++
		return "ref: refs/heads/trunk\tHEAD\naaa\tHEAD\naaa\trefs/heads/trunk\nbbb\trefs/tags/v1\nccc\trefs/tags/v2\n", nil
	}
	results, err := NewGitClient(file).Refresh(nil)
	if asked != 1 {
		t.Fatalf("one repository was asked %d times", asked)
	}
	if err != nil || len(results) != 2 {
		t.Fatalf("Refresh = %+v, %v", results, err)
	}
	// A client that loaded before the refresh cannot write the old answers back.
	g.defaultBranches["https://github.com/o/other"] = gitCacheEntry{Value: "main", Resolved: time.Now()}
	g.save()
	fresh := NewGitClient(file)
	if got := fresh.latestTags[repo].Value; got != "v2" {
		t.Fatalf("latest tag after an older client saved = %q, want v2", got)
	}
	if got := fresh.defaultBranches[repo].Value; got != "trunk" {
		t.Fatalf("default branch after an older client saved = %q, want trunk", got)
	}
}

// A snapshot answers a ref exactly: a branch or tag it does not hold is not found, however many
// other refs it lists, and an annotated tag resolves to its commit.
func TestUpstreamSnapshotResolves(t *testing.T) {
	u := upstream{lines: []string{"ref: refs/heads/main\tHEAD", "aaa\tHEAD", "aaa\trefs/heads/main", "bbb\trefs/heads/feat/x", "ttt\trefs/tags/v1", "ccc\trefs/tags/v1^{}"}}
	for ref, want := range map[string]string{"": "aaa", "HEAD": "aaa", "main": "aaa", "feat/x": "bbb", "v1": "ccc"} {
		if got, err := u.resolve("url", ref); err != nil || got != want {
			t.Errorf("resolve(%q) = %q, %v, want %q", ref, got, err, want)
		}
	}
	if got, err := u.resolve("url", "gone"); !errors.Is(err, errRefNotFound) {
		t.Errorf("resolve of a missing branch = %q, %v, want not found", got, err)
	}
}

// LatestTagAt dates the answer it returns, and OldestAnswer is the age of the stalest stored
// name: what `cache status` and `box reconcile` report to a user who decides whether to refresh.
func TestStoredAnswersCarryTheirAge(t *testing.T) {
	t.Setenv(proc.RefreshEnv, "")
	file := filepath.Join(t.TempDir(), "charly.yml")
	t.Setenv(spec.DeployConfigEnv, file)
	g := NewGitClient(file)
	if got := g.OldestAnswer(); !got.IsZero() {
		t.Fatalf("OldestAnswer of an empty cache = %v, want zero", got)
	}
	tagAt := time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)
	branchAt := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	g.latestTags["https://github.com/o/r"] = gitCacheEntry{Value: "v1", Resolved: tagAt}
	g.defaultBranches["https://github.com/o/r"] = gitCacheEntry{Value: "main", Resolved: branchAt}
	g.save()

	fresh := NewGitClient(file)
	tag, at, err := fresh.LatestTagAt("https://github.com/o/r")
	if err != nil || tag != "v1" || !at.Equal(tagAt) {
		t.Fatalf("LatestTagAt = %q, %v, %v, want the stored v1 dated %v", tag, at, err, tagAt)
	}
	if got := fresh.OldestAnswer(); !got.Equal(branchAt) {
		t.Fatalf("OldestAnswer = %v, want %v", got, branchAt)
	}
}
