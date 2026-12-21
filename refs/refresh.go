package refs

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"sync"

	"github.com/opencharly/spec/cache"
)

// refresh.go updates what the cache already holds. It never removes anything.

// RefreshResult is the outcome for one stored name.
type RefreshResult struct {
	Repo string // host/owner/name
	Ref  string // the branch, or "latest tag" / "default branch"
	Old  string
	New  string
	Gone bool // upstream no longer has the ref; the stored copy is kept
	Err  error
}

// Changed reports whether the stored answer moved.
func (r RefreshResult) Changed() bool { return r.Err == nil && !r.Gone && r.Old != r.New }

// refreshWorkers bounds the repositories asked at once.
const refreshWorkers = 16

// repoURLFor is RepoGitURL (a var so tests point a repository at a local remote).
var repoURLFor = RepoGitURL

// Refresh re-resolves every stored branch, default branch and latest tag (of repos, or of every
// repository when repos is empty), fetches what moved and keeps the old copy where that fails.
// It asks each repository once. Tags and commits are immutable and are not touched. The error
// joins every failure and names each requested repository the cache holds nothing for.
func (g *GitClient) Refresh(repos []string) ([]RefreshResult, error) {
	wanted := map[string]bool{}
	for _, r := range repos {
		wanted[repoName(r)] = false
	}
	want := func(name string) bool {
		if len(wanted) == 0 {
			return true
		}
		if _, ok := wanted[name]; ok {
			wanted[name] = true
			return true
		}
		return false
	}

	jobs := refreshJobs{}
	if err := jobs.addExports(want); err != nil {
		return nil, err
	}
	store, err := refStore()
	if err != nil {
		return nil, err
	}
	g.addNames(jobs, store, want)

	var (
		mu      sync.Mutex
		results []RefreshResult
		wg      sync.WaitGroup
	)
	next := make(chan string)
	for range refreshWorkers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for repo := range next {
				snap, err := askUpstream(repoURLFor(repo))
				for _, job := range jobs[repo] {
					res := job(snap, err)
					res.Repo = repo
					mu.Lock()
					results = append(results, res)
					mu.Unlock()
				}
			}
		}()
	}
	for repo := range jobs {
		next <- repo
	}
	close(next)
	wg.Wait()
	// Every rewritten answer leaves its former blobs behind.
	gcErr := store.GC()

	sort.Slice(results, func(i, j int) bool {
		if results[i].Repo != results[j].Repo {
			return results[i].Repo < results[j].Repo
		}
		return results[i].Ref < results[j].Ref
	})
	errs := []error{gcErr}
	for _, r := range results {
		if r.Err != nil {
			errs = append(errs, fmt.Errorf("%s %s: %w", r.Repo, r.Ref, r.Err))
		}
	}
	for name, found := range wanted {
		if !found {
			errs = append(errs, fmt.Errorf("%s: nothing stored to refresh", name))
		}
	}
	return results, errors.Join(errs...)
}

// upstream is one repository's answer to `ls-remote --symref`: HEAD, every branch and every tag.
type upstream struct{ lines []string }

// lsRemoteAll is the network seam of a refresh (a var so tests stay hermetic).
var lsRemoteAll = func(repoURL string) (string, error) {
	out, err := runGitOp(false, "", nil, "ls-remote", "--symref", repoURL)
	if err != nil {
		return "", fmt.Errorf("git ls-remote --symref %s: %w", repoURL, err)
	}
	return string(out), nil
}

func askUpstream(repoURL string) (upstream, error) {
	out, err := lsRemoteAll(repoURL)
	if err != nil {
		return upstream{}, err
	}
	return upstream{lines: strings.Split(strings.TrimSpace(out), "\n")}, nil
}

// resolve answers GitResolveRef from the snapshot.
func (u upstream) resolve(repoURL, ref string) (string, error) {
	if len(ref) == 40 && isHex(ref) {
		return ref, nil
	}
	// The `ref: <branch>\tHEAD` symref line names a branch, never a commit; a CalVer name is only
	// ever a tag (D-REF-11).
	release := isReleaseName(ref)
	lines := slices.DeleteFunc(slices.Clone(u.lines), func(l string) bool {
		return strings.HasPrefix(l, "ref: ") || (release && strings.Contains(l, "\trefs/heads/"))
	})
	if commit := pickResolvedCommit(lines, ref); commit != "" {
		return commit, nil
	}
	return "", fmt.Errorf("%w: %q in %s", errRefNotFound, ref, repoURL)
}

func (u upstream) latestTag() (string, error) {
	tags := parseTagRefs(strings.Join(u.lines, "\n"))
	if len(tags) == 0 {
		return "", errors.New("no version tags found")
	}
	return slices.MaxFunc(tags, CompareSemver), nil
}

func (u upstream) defaultBranch() (string, error) {
	if branch := parseDefaultBranch(strings.Join(u.lines, "\n")); branch != "" {
		return branch, nil
	}
	return "", errors.New("could not determine the default branch")
}

// refreshJobs holds, per repository, what to update once that repository has answered.
type refreshJobs map[string][]func(upstream, error) RefreshResult

// repoName is the host/owner/name form of a repository given as that, as owner/name (GitHub),
// or as a clone URL.
func repoName(repo string) string {
	repo = strings.TrimSuffix(strings.TrimPrefix(repo, "https://"), ".git")
	if host, _, _ := strings.Cut(repo, "/"); !strings.Contains(host, ".") {
		repo = "github.com/" + repo
	}
	return repo
}

// addNames plans every stored latest tag and default branch.
func (g *GitClient) addNames(jobs refreshJobs, store *cache.Layout, want func(string) bool) {
	answers := map[string]func(upstream) (string, error){latestTagName: upstream.latestTag, defaultBranchName: upstream.defaultBranch}
	for _, key := range storedKeys(store) {
		kind, url, _ := strings.Cut(key, " ")
		name := repoName(url)
		old, _, ok := storedAnswer(store, key)
		if !ok || !want(name) {
			continue
		}
		jobs[name] = append(jobs[name], func(snap upstream, err error) RefreshResult {
			res := RefreshResult{Ref: kind, Old: old}
			if err == nil {
				res.New, err = answers[kind](snap)
			}
			if err == nil {
				err = putAnswer(store, key, res.New)
			}
			if err != nil {
				res.Err = err
				return res
			}
			g.mu.Lock()
			defer g.mu.Unlock()
			g.fetched[key] = true
			return res
		})
	}
}

// addExports plans every stored export of a mutable ref, in both fetch modes.
func (jobs refreshJobs) addExports(want func(string) bool) error {
	root, err := RepoCacheDir()
	if err != nil {
		return err
	}
	walk := func(base string, mode fetchMode) error {
		return filepath.WalkDir(base, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				if errors.Is(err, fs.ErrNotExist) {
					return nil
				}
				return err
			}
			if d.IsDir() {
				// An export is a leaf, as is a derived view; the files-only tree has its own walk.
				_, statErr := os.Stat(RefProvenancePath(path))
				if statErr == nil || strings.Contains(d.Name(), ".view.") || (path != base && d.Name() == filesCacheDir) {
					return filepath.SkipDir
				}
				return nil
			}
			export, ok := strings.CutSuffix(path, ".ref")
			if !ok {
				return nil
			}
			rel, err := filepath.Rel(base, export)
			if err != nil {
				return err
			}
			repo, version, ok := strings.Cut(filepath.ToSlash(rel), "@")
			// "" and "HEAD" are not tags or revs (D-REF-11): nothing can ask for such an export.
			if !ok || version == "" || version == "HEAD" || !IsMutableRef(version) || strings.Contains(version, ".view.") || !want(repo) {
				return nil
			}
			if st, err := os.Stat(export); err != nil || !st.IsDir() {
				return nil
			}
			jobs[repo] = append(jobs[repo], func(snap upstream, err error) RefreshResult {
				return refreshExport(export, repo, version, mode, snap, err)
			})
			return nil
		})
	}
	if err := walk(root, fetchProject); err != nil {
		return err
	}
	return walk(filepath.Join(root, filesCacheDir), fetchFiles)
}

func refreshExport(export, repo, version string, mode fetchMode, snap upstream, err error) RefreshResult {
	old, _ := ReadRepoCacheProvenance(export)
	res := RefreshResult{Ref: version, Old: old.Commit}
	var path string
	if err == nil {
		path, err = fetchRepo(repoURLFor(repo), repo, version, mode, true, snap.resolve)
	}
	switch {
	case errors.Is(err, errRefNotFound):
		res.Gone = true
	case err != nil:
		res.Err = err
	default:
		fetched, _ := ReadRepoCacheProvenance(path)
		res.New = fetched.Commit
	}
	return res
}
