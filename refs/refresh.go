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
	g.addNames(jobs, want)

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
	g.mu.Lock()
	saveErr := g.persistCache(true)
	g.mu.Unlock()

	sort.Slice(results, func(i, j int) bool {
		if results[i].Repo != results[j].Repo {
			return results[i].Repo < results[j].Repo
		}
		return results[i].Ref < results[j].Ref
	})
	errs := []error{saveErr}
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
	name := ref
	if name == "" {
		name = "HEAD"
	}
	var matching []string
	for _, line := range u.lines {
		f := strings.Fields(line)
		if len(f) == 2 && (f[1] == name || f[1] == "refs/heads/"+name || f[1] == "refs/tags/"+name || f[1] == "refs/tags/"+name+"^{}") {
			matching = append(matching, line)
		}
	}
	if commit := pickResolvedCommit(matching, name); commit != "" {
		return commit, nil
	}
	if len(ref) >= 7 && isHex(ref) {
		return ref, nil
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
func (g *GitClient) addNames(jobs refreshJobs, want func(string) bool) {
	g.mu.Lock()
	defer g.mu.Unlock()
	add := func(kind string, entries map[string]gitCacheEntry, answer func(upstream) (string, error)) {
		for url, old := range entries {
			name := repoName(url)
			if !want(name) {
				continue
			}
			jobs[name] = append(jobs[name], func(snap upstream, err error) RefreshResult {
				res := RefreshResult{Ref: kind, Old: old.Value}
				if err == nil {
					res.New, err = answer(snap)
				}
				if err != nil {
					res.Err = err
					return res
				}
				g.mu.Lock()
				defer g.mu.Unlock()
				entries[url] = gitCacheEntry{Value: res.New, Resolved: nowFn()}
				g.fetched[kind+" "+url] = true
				return res
			})
		}
	}
	add(latestTagName, g.latestTags, upstream.latestTag)
	add(defaultBranchName, g.defaultBranches, upstream.defaultBranch)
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
			if !ok || !IsMutableRef(version) || strings.Contains(version, ".view.") || !want(repo) {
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
