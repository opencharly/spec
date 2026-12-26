// Package refs is the spec fabric slice for the remote-repo GIT primitives — pure git-exec +
// string parsing + cache-path computation, host primitives a plugin composes but the kernel
// itself needs (reconcile's --remote tag query, the collection walk). RELOCATED from sdk/kit
// (#55 fabric-primitive extraction), so charly core reaches them via spec/refs directly and the
// remaining sdk/candy callers keep a thin kit re-export. The FETCH ORCHESTRATION (override →
// cache → clone → migrate) still lives in the refs plugin (candy/plugin-refs); these are the
// reusable mechanisms it composes. The only non-stdlib dependency is the advisory file lock
// (spec/lock) DownloadRepo serializes concurrent cache refresh with.
package refs

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/opencharly/spec/cache"
	"github.com/opencharly/spec/calver"
	"github.com/opencharly/spec/lock"
	"github.com/opencharly/spec/proc"
	root "github.com/opencharly/spec/spec"
)

// ---------------------------------------------------------------------------
// Bounded git-op runner: every NETWORK git subprocess in this package executes
// through runGitOp — a context deadline plus a small bounded retry.
//
// Before this, a `git ls-remote`/`git fetch` whose connection died in a GitHub
// HTTP/2 reset window (curl error 92 CANCEL / "RPC failed; HTTP/2 stream 5
// reset") blocked its caller FOREVER: exec.Command carries no deadline and git's
// libcurl starts with no timeout, so the pre-deploy @github ref-resolution hung
// indefinitely on a dead socket (r9 wave forensics: three 16-lane eval check
// runs froze before deploy-add — 21 threads, 20x futex_wait + 1x do_epoll_wait
// on the killed connection). The deadline turns the hang into an error; the
// bounded retry re-issues the op so a transiently-killed connection re-resolves
// instead of hanging a lane forever.
//
// Deadline split: ref METADATA (ls-remote) is a tiny request-response — 30s is
// a generous bound. TRANSFER (clone/fetch/submodule init) moves real bytes — a
// 60s bound still fires on a stalled connection while leaving a legitimately
// slow-but-moving transfer room. Both are variables (not constants) only so the
// tests can shrink them; production code never mutates them.
// ---------------------------------------------------------------------------

var (
	gitOpMetadataTimeout = 30 * time.Second // ref metadata: ls-remote (resolve/latest-tag/default-branch)
	gitOpTransferTimeout = 60 * time.Second // transfer: clone / fetch / submodule update
	gitOpRetries         = 2                // bounded retries AFTER the first attempt
	gitOpBackoff         = 500 * time.Millisecond
	// gitOpGrace is the D-PROTO-8 grace a git command gets once its deadline fires
	// (proc.Bind): git and every helper it started are asked to stop, and what is
	// left is ended when the grace has passed, when the output pipes are closed
	// too. A git-remote-http(s) helper blocked in its own libcurl read (which has no
	// default response timeout) holds the pipes; ending only the direct git process
	// would leave Output() blocked on it despite the fired context. A var only so a
	// test can shrink it.
	gitOpGrace = proc.CallGrace
)

// gitOpTransientSignatures is the vocabulary of TRANSIENT network faults — the
// stderr strings git and curl actually write when a connection dies in a reset
// window or on a flaky network.
//
// It is a TABLE of fault CLASSES and not one hand-written pattern because the
// same fault family is spelled more than one way: git writes "RPC failed;
// HTTP/2 stream 5 reset" (with a slash) while curl writes "Error in the HTTP2
// framing layer" (without one). A single pattern carrying only the slashed
// spelling classified curl's framing fault as PERMANENT, so the bounded retry
// below never fired and ONE transient fault aborted an entire `charly
// marketplace generate` at entity 253 of ~1400 (opencharly/spec#284).
//
// Each entry is one class, and the class NAME is the key the recorded fixture
// table in refs/git_transient_signatures_test.go is keyed by: that file holds a
// RECORDED stderr string per class, and the test asserts both directions —
// every recorded fault is classified transient, every recorded permanent
// failure is not, and every class here is backed by a record there. A class
// added here with no recorded signature behind it is a guess, and the test says
// so.
//
// A permanently-missing repo ("Repository not found", URL error 404/403) is NOT
// in this table and is NOT retried: retrying a permanent failure would mask the
// real error and triple its latency.
var gitOpTransientSignatures = []gitOpTransientSignature{
	{class: "rpc failed", re: regexp.MustCompile(`(?i)rpc failed`)},
	{class: "http2 protocol fault", re: regexp.MustCompile(`(?i)http/2|http2`)},
	{class: "connect failed", re: regexp.MustCompile(`(?i)failed to connect to`)},
	{class: "connection reset", re: regexp.MustCompile(`(?i)connection (reset|refused|closed|aborted)`)},
	{class: "host unresolvable", re: regexp.MustCompile(`(?i)could not resolve host`)},
	{class: "deadline exceeded", re: regexp.MustCompile(`(?i)timed out`)},
	{class: "early eof", re: regexp.MustCompile(`(?i)early eof`)},
	{class: "network unreachable", re: regexp.MustCompile(`(?i)network is unreachable`)},
	{class: "transfer closed", re: regexp.MustCompile(`(?i)transfer closed with outstanding`)},
	{class: "hung up", re: regexp.MustCompile(`(?i)hung up unexpectedly`)},
	{class: "unexpected disconnect", re: regexp.MustCompile(`(?i)unexpected disconnect`)},
	{class: "empty reply", re: regexp.MustCompile(`(?i)empty reply from server`)},
	{class: "server error", re: regexp.MustCompile(`(?i)returned error: 5\d\d`)},
}

// gitOpTransientSignature is one fault class of the transient vocabulary: the
// class's name, and the pattern that recognises it in git's stderr.
type gitOpTransientSignature struct {
	class string
	re    *regexp.Regexp
}

// transientFaultClass returns the name of the transient fault class carried by
// git's stderr detail, and whether the detail carries one at all. A permanent
// failure — 404, 403, a missing repository, a credential challenge — matches no
// class and is never retried.
//
// The ORDER of gitOpTransientSignatures is the order of the classes: the FIRST
// class that matches is the class reported, so a more specific pattern comes
// before a more general one ("failed to connect to … Connection refused" is
// the connect class, not the connection-reset class).
func transientFaultClass(detail string) (string, bool) {
	for _, sig := range gitOpTransientSignatures {
		if sig.re.MatchString(detail) {
			return sig.class, true
		}
	}
	return "", false
}

// runGitOp executes one `git` subprocess under a context deadline with a bounded
// retry. transfer selects the transfer (60s) vs metadata (30s) timeout; dir is
// the working directory ("" = process cwd); tee (may be nil) receives git's
// stderr live (clone progress) IN ADDITION to the capture that is folded into
// the returned error on failure. Returns the stdout bytes of the first attempt
// that completes within the deadline. A permanent failure (non-transient error)
// fails fast without retrying.
func runGitOp(transfer bool, dir string, tee io.Writer, args ...string) ([]byte, error) {
	timeout := gitOpMetadataTimeout
	if transfer {
		timeout = gitOpTransferTimeout
	}
	var (
		out        []byte
		lastErr    error
		lastDetail string
		timedOut   bool
	)
	for attempt := 0; attempt <= gitOpRetries; attempt++ {
		if attempt > 0 {
			time.Sleep(gitOpBackoff * time.Duration(attempt)) // short backoff: 1x, 2x
		}
		ctx, cancel := context.WithTimeout(context.Background(), timeout)
		var stderr bytes.Buffer
		// core.autocrlf is off for every fetch: a checkout that rewrote line endings would make
		// the fetched tree of one rev differ per host. A `-c` setting also reaches submodule clones.
		cmd := exec.CommandContext(ctx, "git", append([]string{"-c", "core.autocrlf=false"}, args...)...)
		stop := proc.Bind(cmd, gitOpGrace)
		cmd.Env = nonInteractiveGitEnv()
		if dir != "" {
			cmd.Dir = dir
		}
		if tee != nil {
			cmd.Stderr = io.MultiWriter(&stderr, tee)
		} else {
			cmd.Stderr = &stderr
		}
		var err error
		out, err = stop.Output()
		// Capture the deadline verdict BEFORE cancel(): after cancel, `ctx.Err()` is
		// always Canceled even when the deadline fired, which would otherwise hide
		// the hang case and, worse, skip the stderr-signature check for fast
		// failures (a killed connection reports "Empty reply from server" etc.
		// before any deadline).
		timedOut = ctx.Err() == context.DeadlineExceeded
		cancel()
		if err == nil {
			return out, nil
		}
		lastErr, lastDetail = err, strings.TrimSpace(stderr.String())
		if !timedOut {
			if _, transient := transientFaultClass(lastDetail); !transient {
				break // permanent failure — retrying cannot help
			}
		}
	}
	wrapped := lastErr
	if timedOut {
		wrapped = fmt.Errorf("timed out after %s", timeout)
	}
	// Name the fault CLASS a transient failure carries, so the reader learns what
	// killed the op without reading the vocabulary table: the class is the key
	// the recorded fixture table (refs/git_transient_signatures_test.go) is
	// keyed by, and it is what tells a reader that the op failed in the network
	// rather than in the repository.
	if class, transient := transientFaultClass(lastDetail); transient {
		wrapped = fmt.Errorf("%w (transient network fault: %s)", wrapped, class)
	}
	// Bare error: every caller wraps with its own "git <op> <url>" context
	// (e.g. GitLatestTag: "git ls-remote --tags %s"), so a prefix here would
	// duplicate (the pre-runGitOp callers already name the op).
	if lastDetail != "" {
		return nil, fmt.Errorf("%w\n%s", wrapped, lastDetail)
	}
	return nil, wrapped
}

// nonInteractiveGitEnv returns the parent environment with git's terminal
// credential prompts disabled. A network git op that hits an auth challenge
// (a private or renamed repo — GitHub answers 401) otherwise blocks on an
// interactive username/password prompt written to /dev/tty — INVISIBLE here,
// because runGitOp captures stderr into the error buffer, so the operator
// sees nothing but silence while the prompt eats the full deadline, and a
// 194-repo cold warmup with one bad repo reads as a hang. Disabling the
// prompt turns the challenge into an immediate permanent failure
// ("terminal prompts disabled") whose error the caller can report. The
// operator's own GIT_TERMINAL_PROMPT is stripped so an exported =1 cannot
// re-introduce the interactive block; an askpass helper, when the operator
// configures one deliberately, still works (this does not touch GIT_ASKPASS).
func nonInteractiveGitEnv() []string {
	env := make([]string, 0, len(os.Environ())+1)
	for _, kv := range os.Environ() {
		if before, _, ok := strings.Cut(kv, "="); ok && before == "GIT_TERMINAL_PROMPT" {
			continue
		}
		env = append(env, kv)
	}
	return append(env, "GIT_TERMINAL_PROMPT=0")
}

// GitResolveRef resolves a reference to the rev it names (D-REF-11). Forty hex digits are a rev and
// are returned as they are; anything else is a tag: a git tag, or, when no git tag has the name, a
// branch. A name in the CalVer form is only ever a git tag, and `latest` is the newest release.
//
// NOTE: deliberately NOT cached. DownloadRepo's freshness contract resolves the ref to its
// CURRENT commit on every call, so a mutable branch (main) that moved upstream is re-downloaded
// instead of serving stale content (refs/git_test.go TestDownloadRepoFrom_RefreshesMovedBranch).
// A TTL cache here would break that contract — the freshness check must see the live commit.
func GitResolveRef(repoURL string, ref string) (string, error) {
	if len(ref) == 40 && isHex(ref) {
		return ref, nil
	}
	if ref == "latest" {
		release, err := GitNewestRelease(repoURL)
		if err != nil {
			return "", err
		}
		ref = string(release)
	}

	// The full names, so no other ref that merely ends in the same words matches; the peeled ^{}
	// form resolves an annotated tag to the underlying COMMIT, not the tag object.
	names := []string{"refs/tags/" + ref, "refs/tags/" + ref + "^{}"}
	if !isReleaseName(ref) {
		names = append(names, "refs/heads/"+ref)
	}
	out, err := runGitOp(false, "", nil, append([]string{"ls-remote", repoURL}, names...)...)
	if err != nil {
		return "", fmt.Errorf("git ls-remote %s %s: %w", repoURL, ref, err)
	}

	if commit := pickResolvedCommit(strings.Split(strings.TrimSpace(string(out)), "\n"), ref); commit != "" {
		return commit, nil
	}
	return "", fmt.Errorf("could not resolve ref %q in %s", ref, repoURL)
}

// isReleaseName reports whether ref is in the CalVer form of a release tag.
func isReleaseName(ref string) bool {
	version, tagged := strings.CutPrefix(ref, "v")
	_, ok := calver.ParseCalVer(version)
	return tagged && ok
}

// pickResolvedCommit selects the commit hash for ref from `git ls-remote` output lines: the peeled
// commit of an annotated tag, then a lightweight tag, then a branch (D-REF-11). Returns "" when ref
// isn't present. Keeping this pure makes the precedence unit-testable without a network round-trip.
func pickResolvedCommit(lines []string, ref string) string {
	for _, want := range []string{"refs/tags/" + ref + "^{}", "refs/tags/" + ref, "refs/heads/" + ref} {
		for _, line := range lines {
			parts := strings.Fields(line)
			if len(parts) >= 2 && parts[1] == want {
				return parts[0]
			}
		}
	}
	return ""
}

// fetchMode says WHICH CONTENT a fetch must certify. It is the discriminator the
// two public entry points (DownloadRepo, DownloadRepoFiles) set, and it reaches
// exactly two decisions: whether the clone populates submodules, and which cache
// entry the export is published to.
//
// It is deliberately NOT a caller-visible option. Two named fetches read better
// at a call site than one variadic-option signature, and the kit seam both
// generators already take (candywalk.RemoteResolver) is a plain
// func(repoPath, version string) (string, error) — so the files-only fetch
// threads through it with no SDK change at all, while DownloadRepo keeps the
// signature a `--repo` caller has always used.
type fetchMode int

const (
	// fetchProject is the `--repo` cache: a WHOLE PROJECT a user drives with
	// nothing but the charly binary. Every declared submodule may be load-bearing
	// for a documented command, so every one is populated (see populateSubmodules).
	fetchProject fetchMode = iota
	// fetchFiles is a corpus/docs SOURCE read: the repo's OWN TREE — its
	// charly.yml and its .agents/ trees — and nothing else. Its submodules are
	// never read, so they are never fetched, and an unreachable one cannot fail
	// it. This is not a relaxation of fetchProject: it is a different caller with
	// a different, smaller contract.
	fetchFiles
)

// GitClone clones a git repository at a specific ref into the target directory.
// Uses shallow clone for efficiency. It is the WHOLE-PROJECT clone (fetchProject),
// so it populates submodules.
func GitClone(repoURL string, ref string, commit string, targetDir string) error {
	return gitCloneMode(repoURL, ref, commit, targetDir, fetchProject)
}

// gitCloneMode is GitClone parameterised by fetchMode. fetchFiles clones the
// repo's own tree and deliberately stops there: populateSubmodules is never
// called, so no submodule URL is contacted and no submodule can fail the clone.
func gitCloneMode(repoURL string, ref string, commit string, targetDir string, mode fetchMode) error {
	// Ensure parent directory exists
	if err := os.MkdirAll(filepath.Dir(targetDir), 0755); err != nil {
		return fmt.Errorf("creating parent directory: %w", err)
	}

	// Primary: shallow-clone the resolved COMMIT directly. `commit` is already
	// peeled to a real commit by GitResolveRef, and GitHub/GitLab allow fetching
	// a reachable commit by sha. This avoids git's
	// "refs/tags/<tag> <sha> is not a commit!" warning that
	// `git clone --depth 1 --branch <annotated-tag>` emits (the annotated tag
	// ref is a tag object, not a commit).
	if len(commit) >= 7 && isHex(commit) {
		if err := gitCloneByCommit(repoURL, commit, targetDir); err == nil {
			return populateByMode(targetDir, mode)
		}
		_ = os.RemoveAll(targetDir) // clean up partial clone before falling back
	}

	// Fallback: clone by ref name (servers that don't allow fetch-by-sha).
	if _, err := runGitOp(true, "", os.Stderr, "clone", "--depth", "1", "--branch", ref, repoURL, targetDir); err != nil {
		_ = os.RemoveAll(targetDir) // clean up partial clone
		return fmt.Errorf("git clone --branch %s %s: %w", ref, repoURL, err)
	}

	return populateByMode(targetDir, mode)
}

// populateByMode populates submodules for a whole-project fetch and does nothing
// for a files-only one. One branch, no duplicated clone logic (R2).
func populateByMode(targetDir string, mode fetchMode) error {
	if mode == fetchFiles {
		return nil
	}
	return populateSubmodules(targetDir)
}

// populateSubmodules initializes EVERY submodule a freshly-fetched repo declares.
// The raw clone/fetch above populates none of them, and a `--repo` cache is a
// WHOLE PROJECT a user drives with nothing but the charly binary — so any
// submodule may be load-bearing for a documented command:
//
//   - sdk + spec — every out-of-process plugin candy builds STANDALONE in its own
//     module (GOWORK=off) against `replace … => ../../sdk` and `=> ../../spec`.
//     ALL 86 candy go.mod files carry BOTH replaces, so populating only `sdk`
//     left every such build failing on `../../spec/go.mod: no such file`, and no
//     out-of-process verb could be reached through --repo at all.
//   - box/<distro> — the box definitions themselves; main owns none.
//   - plugins, docs, pkg/* — skills, the docs site, and the packaging sources.
//
// This deliberately replaces an `sdk`-only special case whose stated rationale
// ("the ONLY submodule a plugin build depends on … never the heavy box/* ones")
// was wrong on both counts: spec is equally required, and a shallow init of all
// twelve costs ~8s and adds 24MB to a 36MB clone (60MB total) — the cost that
// "heavy" was guarding against does not exist at --depth 1. A repo declaring no
// submodules is a clean no-op.
//
// The insteadOf rewrite forces the .gitmodules SSH URL (git@github.com:) to
// HTTPS — matching how the parent repo is cloned — so no SSH key is needed in a
// headless/CI run. Non-recursive, matching the configuration proven to build.
//
// A SUBMODULE THAT CANNOT BE FETCHED FAILS THE WHOLE CLONE, deliberately. This
// is a real widening: the old code was a silent no-op for any repo not
// declaring `sdk`, so a third-party project with a private or dead submodule
// used to fetch "fine" and now errors here. That is the correct trade, because a
// SILENTLY PARTIAL cache is the exact defect this function exists to fix — it
// cost a full debugging session, surfacing three layers down as
// `../../spec/go.mod: no such file` with nothing pointing back at the fetch. A
// caller that cannot reach a declared submodule has an incomplete project and is
// told so HERE, naming the submodule, rather than at some later build whose
// error does not mention fetching at all. git's own stderr is wrapped in, so the
// specific submodule and cause survive into the message.
//
// The blast radius is narrower than .gitmodules suggests: only the gitlinks of the
// INDEX are fetched, so an entry declared in .gitmodules with no gitlink
// (mode 160000) recorded is ignored and cannot fail a fetch. Only submodules
// genuinely committed into the tree are attempted.
//
// ONLY a whole-project fetch reaches this function (populateByMode). A caller
// that reads the repo's own tree — the corpus/docs generators — uses
// DownloadRepoFiles, which never calls it: making a corpus source pay for 412
// submodules it never reads is the defect spec#267 measured, and failing the
// fetch when one of them is unreachable (spec#279) made such a repo unusable as
// a source at all. That opt-out is PER FETCH, not global: the `--repo` cache
// still populates, and still fails loud here when it cannot.
//
// Each submodule is an operation of its own, with the deadline and the retries of
// one transfer, so the time allowed grows with the number of submodules. `--force`
// makes a retry check a submodule out again whose HEAD is already right: an attempt
// that the deadline stops in the middle of a checkout leaves that HEAD with an
// incomplete index, and git skips such a submodule without it.
func populateSubmodules(targetDir string) error {
	gm := filepath.Join(targetDir, ".gitmodules")
	if _, err := os.Stat(gm); err != nil {
		return nil // no submodules declared — nothing to populate
	}
	index, err := runGitOp(false, targetDir, nil, "ls-files", "--stage", "-z")
	if err != nil {
		return fmt.Errorf("listing gitlinks in %s: %w", targetDir, err)
	}
	for entry := range strings.SplitSeq(string(index), "\x00") {
		if !strings.HasPrefix(entry, "160000 ") {
			continue
		}
		meta, path, ok := strings.Cut(entry, "\t")
		if !ok || !filepath.IsLocal(path) {
			return fmt.Errorf("invalid gitlink path %q in %s", path, targetDir)
		}
		if err := updateSubmodule(targetDir, path); err != nil {
			// runGitOp captures git stderr into the error: git names the offending
			// submodule and the reason (auth, missing ref, unreachable host) — the only
			// thing that makes this failure actionable.
			return fmt.Errorf("populating submodules in %s: %q: %w", targetDir, path, err)
		}
		if err := verifySubmoduleCheckout(targetDir, path, strings.Fields(meta)[1]); err != nil {
			return err
		}
	}
	return nil
}

// updateSubmodule fetches one submodule. When the fetch fails and left residue,
// it clears what the stopped attempt of ours left there and fetches once more: a
// deadline that a git process does not answer on its first signal ends in
// SIGKILL (proc.Bind), and that leaves a stale lock in the module's gitdir or a
// module directory made only in part. The update's own --force removes neither.
// Any other failure (an unreachable host, a missing ref) is returned as it is.
func updateSubmodule(targetDir, path string) error {
	update := func() error {
		_, err := runGitOp(true, targetDir, nil,
			"-c", "url.https://github.com/.insteadOf=git@github.com:",
			"-c", "advice.detachedHead=false",
			"submodule", "update", "--init", "--force", "--depth", "1", "-q", "--", ":(literal)"+path)
		return err
	}
	err := update()
	if err == nil {
		return nil
	}
	residue, rerr := submoduleResidue(targetDir, path)
	if rerr != nil {
		return errors.Join(err, rerr)
	}
	if !residue {
		return err
	}
	if cerr := clearSubmoduleResidue(targetDir, path); cerr != nil {
		return errors.Join(err, cerr)
	}
	return update()
}

// submoduleResidue reports whether a stopped fetch left anything for the
// submodule at path: a lock in its gitdir, or a gitdir without a HEAD (a module
// made only in part). A whole, unlocked gitdir or no gitdir at all is no
// residue of ours.
func submoduleResidue(targetDir, path string) (bool, error) {
	name, err := submoduleName(targetDir, path)
	if err != nil {
		return false, err
	}
	dir, err := submoduleGitdir(targetDir, name)
	if err != nil {
		return false, err
	}
	if _, err := os.Stat(dir); err != nil {
		return false, nil // nothing was created for it
	}
	locks, err := filepath.Glob(filepath.Join(dir, "*.lock"))
	if err != nil {
		return false, err
	}
	if len(locks) > 0 {
		return true, nil
	}
	if _, err := runGitOp(false, dir, nil, "rev-parse", "--verify", "HEAD"); err != nil {
		return true, nil
	}
	return false, nil
}

// submoduleGitdir answers the path of the gitdir of the named submodule.
func submoduleGitdir(targetDir, name string) (string, error) {
	out, err := runGitOp(false, targetDir, nil, "rev-parse", "--git-path", "modules/"+name)
	if err != nil {
		return "", fmt.Errorf("finding the gitdir of submodule %q: %w", name, err)
	}
	dir := strings.TrimSpace(string(out))
	if !filepath.IsAbs(dir) {
		dir = filepath.Join(targetDir, dir)
	}
	return dir, nil
}

// clearSubmoduleResidue removes the gitdir and the worktree directory of one
// submodule, so that the next update clones it anew. deinit unregisters it first;
// its exit is not trusted, because a stopped attempt can leave a state that
// deinit refuses, and the removals below do not depend on it.
func clearSubmoduleResidue(targetDir, path string) error {
	_, _ = runGitOp(false, targetDir, nil, "submodule", "deinit", "-f", "--", path)
	name, err := submoduleName(targetDir, path)
	if err != nil {
		return err
	}
	dir, err := submoduleGitdir(targetDir, name)
	if err != nil {
		return err
	}
	for _, d := range []string{dir, filepath.Join(targetDir, path)} {
		if err := os.RemoveAll(d); err != nil {
			return fmt.Errorf("removing the residue of submodule %q at %s: %w", path, d, err)
		}
	}
	return nil
}

// submoduleName returns the name .gitmodules gives the submodule at path: its
// section key, which also names its directory under modules/.
func submoduleName(targetDir, path string) (string, error) {
	out, err := runGitOp(false, targetDir, nil, "config", "-f", ".gitmodules", "-z", "--get-regexp", `^submodule\..*\.path$`)
	if err != nil {
		return "", fmt.Errorf("reading .gitmodules of %s: %w", targetDir, err)
	}
	for rec := range strings.SplitSeq(string(out), "\x00") {
		key, value, ok := strings.Cut(rec, "\n")
		if ok && value == path && strings.HasPrefix(key, "submodule.") && strings.HasSuffix(key, ".path") {
			return strings.TrimSuffix(strings.TrimPrefix(key, "submodule."), ".path"), nil
		}
	}
	return "", fmt.Errorf("no .gitmodules entry names the path %q in %s", path, targetDir)
}

// verifySubmoduleCheckout proves that a submodule holds its pinned commit in full. A
// successful exit of git alone does not prove a usable tree.
func verifySubmoduleCheckout(targetDir, path, pin string) error {
	dir := filepath.Join(targetDir, path)
	head, err := runGitOp(false, dir, nil, "rev-parse", "--verify", "HEAD")
	if err != nil {
		return fmt.Errorf("reading submodule %q HEAD: %w", path, err)
	}
	if strings.TrimSpace(string(head)) != pin {
		return fmt.Errorf("submodule %q HEAD does not match pinned commit %s", path, pin)
	}
	// Check the index and materialization separately. A worktree
	// diff can run clean filters; inspecting missing files does not.
	if _, err := runGitOp(false, dir, nil, "diff-index", "--cached", "--quiet",
		"--ignore-submodules=all", "HEAD", "--"); err != nil {
		return fmt.Errorf("verifying submodule %q index at %s: %w", path, pin, err)
	}
	missing, err := runGitOp(false, dir, nil, "ls-files", "--deleted", "-z")
	if err != nil {
		return fmt.Errorf("verifying submodule %q checkout at %s: %w", path, pin, err)
	}
	if len(missing) != 0 {
		first, _, _ := strings.Cut(string(missing), "\x00")
		return fmt.Errorf("verifying submodule %q checkout at %s: tracked file %q missing", path, pin, first)
	}
	return nil
}

// gitCloneByCommit clones a repo and checks out a specific commit
func gitCloneByCommit(repoURL string, commit string, targetDir string) error {
	if err := os.MkdirAll(targetDir, 0755); err != nil {
		return err
	}

	cmds := [][]string{
		// Keep the throwaway clone SILENT on success (zero-warnings gate):
		// -c init.defaultBranch suppresses git's "using 'master' ... suppress
		// this warning" hint; -q + advice.detachedHead=false silence the
		// remaining init / fetch / detached-checkout chatter.
		{"-c", "init.defaultBranch=main", "init", "-q"},
		{"remote", "add", "origin", repoURL},
		{"fetch", "--depth", "1", "-q", "origin", commit}, // the ONE network step
		{"-c", "advice.detachedHead=false", "checkout", "-q", "FETCH_HEAD"},
	}

	for _, args := range cmds {
		// Only the fetch moves bytes across the network: it gets the transfer
		// (60s) deadline + retry; the local steps are routed through the same
		// bounded runner purely for uniformity — they cannot hang, and their
		// failures carry no transient stderr signature, so they never retry.
		transfer := args[0] == "fetch"
		if _, err := runGitOp(transfer, targetDir, os.Stderr, args...); err != nil {
			_ = os.RemoveAll(targetDir) // clean up on failure
			return fmt.Errorf("git %s: %w", strings.Join(args, " "), err)
		}
	}

	return nil
}

// RepoGitURL converts a repo path to a git clone URL.
//
// DESIGN gives a reference's `repo` two forms — `owner/name` for a repository on GitHub and
// `host/owner/name` for one on any other host — and this builder needs a host either way, so it
// takes the host from spec.NormalizeRepoSpec, the ONE implementation of that rule.
//
// e.g. "github.com/opencharly/ml-layers" -> "https://github.com/opencharly/ml-layers.git"
func RepoGitURL(repoPath string) string {
	hosted, _ := root.NormalizeRepoSpec(repoPath)
	return "https://" + hosted + ".git"
}

// IsMutableRef reports whether a repo ref version can ADVANCE upstream (a
// branch name such as main, or an empty version that resolves to the default
// branch). Immutable coordinates — CalVer/semver tags (v…) and full commit
// SHAs — never change what they point at; the project's tags are add-only.
// Mutable refs must re-resolve on every access: a cache hit on a branch
// otherwise freezes it at first-download content forever (the pre-#146 @main
// protocol skew — a stale main export served protocol-v1 plugin sources
// indefinitely).
func IsMutableRef(version string) bool {
	if version == "" {
		return true
	}
	if strings.HasPrefix(version, "v") {
		return false
	}
	if len(version) == 40 && isHex(version) {
		return false
	}
	return true
}

// RepoCacheProvenance is the sidecar record describing how a cache export was
// produced. Version 2 replaced the legacy bare-commit text file: the version
// gate is what makes an already-POLLUTED cache self-heal.
//
// WHY THE VERSION GATE. Legacy exports (v1: a file holding only the commit
// hash) were written by a code path that could MUTATE the export in place — the
// loader's auto-migration rewrote the fetched charly.yml to the CONSUMER
// binary's schema CalVer, so a v1 cache could carry content that no longer
// matched the commit it named. A v1 sidecar therefore cannot certify the tree,
// so it is treated as stale and re-fetched once, restoring pristine content.
// After the derive-not-mutate cutover no consumer rewrites an export, so a v2
// export's content is always exactly what the commit names.
const repoCacheProvenanceVersion = 2

// RepoCacheProvenance is the parsed provenance sidecar.
type RepoCacheProvenance struct {
	Version int    `json:"version"`
	Commit  string `json:"commit"`
}

// RefProvenancePath is the sidecar recording how a cache export was produced.
func RefProvenancePath(cachePath string) string {
	return cachePath + ".ref"
}

// WriteRepoCacheProvenance records the clone's resolved commit next to the export.
func WriteRepoCacheProvenance(cachePath, commit string) error {
	data, err := json.Marshal(RepoCacheProvenance{Version: repoCacheProvenanceVersion, Commit: commit})
	if err != nil {
		return err
	}
	return os.WriteFile(RefProvenancePath(cachePath), append(data, '\n'), 0o644)
}

// ReadRepoCacheProvenance parses the sidecar. The legacy bare-commit format (and
// any unknown version) is NOT a provenance: it returns ok=false so the caller
// re-fetches, which is how a polluted legacy cache self-heals.
func ReadRepoCacheProvenance(cachePath string) (RepoCacheProvenance, bool) {
	data, err := os.ReadFile(RefProvenancePath(cachePath))
	if err != nil {
		return RepoCacheProvenance{}, false
	}
	var p RepoCacheProvenance
	if json.Unmarshal(data, &p) != nil {
		return RepoCacheProvenance{}, false
	}
	if p.Version != repoCacheProvenanceVersion || p.Commit == "" {
		return RepoCacheProvenance{}, false
	}
	return p, true
}

// repoCacheFreshMode reports whether the cache at cachePath is a complete export
// for fetchMode, cloned from exactly commit AND carrying v2 provenance. A missing export, a
// legacy/invalid provenance sidecar (see RepoCacheProvenance), a sidecar naming
// a different commit (the ref moved upstream), or an INCOMPLETE export all count
// as stale.
//
// Completeness is checked, not assumed. This function has always claimed to
// verify "a complete export" and never did — it compared only the commit — so a
// cache whose CONTENT was wrong stayed a permanent hit as long as the ref did
// not move. That is not hypothetical: every cache written before
// populateSubmodules holds one of twelve submodules, records the correct commit,
// and is therefore served forever. Without this check the submodule fix would
// only ever help caches created AFTER it, and every existing user would stay
// broken until main happened to advance — with no CLI verb to invalidate a repo
// cache entry (`charly clean --invalidate` targets image tags), leaving hand-
// deleting a cache directory as the only remedy. Verifying content instead makes
// every such cache self-heal on next access.
//
// Completeness is MODE-RELATIVE (see fetchMode): a whole-project export must
// carry its submodule content, while a files-only export is complete the moment
// its own tree is there — that is the whole content its reader asked for. The
// two never share a cache path, so this predicate is never asked to judge one
// mode's export by the other mode's contract.
func repoCacheFreshMode(cachePath, commit string, mode fetchMode) (bool, error) {
	if commit == "" {
		return false, nil
	}
	if st, err := os.Stat(cachePath); err != nil || !st.IsDir() {
		return false, nil
	}
	p, ok := ReadRepoCacheProvenance(cachePath)
	if !ok || p.Commit != commit {
		return false, nil
	}
	if mode == fetchFiles {
		// A files-only export is produced by a clone of exactly this commit and
		// published by an atomic rename, so its tree IS complete by construction;
		// the submodule verdict says nothing about the content it certified.
		return true, nil
	}
	return submodulesPopulated(cachePath)
}

// submodulesPopulatedCache caches the submodule-populated verdict per cache path.
// The verdict is stable for the process lifetime (the cache dirs do not change
// during a run), so a process-wide cache eliminates the repeated
// `git config -f .gitmodules` subprocess spawns that dominated `charly status`
// (one spawn per cached repo, measured). A PERSISTENT cache file extends this
// across runs — the repos are fetched once and cached, so the verdict does not
// change between runs either.
var submodulesPopulatedCache sync.Map // cachePath -> bool

// submodulesPopulated reports whether every submodule the export declares has
// content on disk. An export declaring none is trivially complete. Cached
// process-wide per cache path, with a persistent cache file across runs.
//
// The export has had its .git removed (see downloadRepoFromMode), so this reads
// .gitmodules directly — via `git config -f`, the same parser git itself uses,
// rather than a second hand-rolled INI reader that could disagree with it. An
// unreadable or absent .gitmodules means nothing to verify, which keeps a
// non-submodule repo on the pure cache-hit path.
func submodulesPopulated(cachePath string) (bool, error) {
	if v, ok := submodulesPopulatedCache.Load(cachePath); ok {
		return v.(bool), nil
	}
	v, ok, err := readSubmoduleCache(cachePath)
	if err != nil {
		return false, err
	}
	if ok {
		submodulesPopulatedCache.Store(cachePath, v)
		return v, nil
	}
	result := submodulesPopulatedUncached(cachePath)
	if err := writeSubmoduleCache(cachePath, result); err != nil {
		return false, err
	}
	submodulesPopulatedCache.Store(cachePath, result)
	return result, nil
}

// submoduleCacheTTL is how long a cached submodule-populated verdict is trusted.
// The repo cache dirs change only on a re-fetch, so a 1-hour TTL makes
// consecutive status runs fast while still seeing a re-fetched repo within an
// hour.
const submoduleCacheTTL = time.Hour

// submoduleCacheValue is the cached verdict for one cache path.
type submoduleCacheValue struct {
	Populated bool `json:"populated"`
}

// submoduleCacheStore opens the persistent submodule-verdict Store (the ONE
// shared cache mechanism).
func submoduleCacheStore() (*cache.Layout, error) {
	return cache.OpenNamedLayout("submodules")
}

// readSubmoduleCache returns the cached verdict for cachePath if fresh, else
// (false, false). A corrupt/absent entry is a cache miss.
func readSubmoduleCache(cachePath string) (bool, bool, error) {
	store, err := submoduleCacheStore()
	if err != nil {
		return false, false, err
	}
	e, ok := store.Get(cachePath)
	if !ok || !e.FreshTTL(submoduleCacheTTL) {
		return false, false, nil
	}
	var v submoduleCacheValue
	if !e.Decode(&v) {
		return false, false, nil
	}
	return v.Populated, true, nil
}

// writeSubmoduleCache persists the verdict.
func writeSubmoduleCache(cachePath string, populated bool) error {
	store, err := submoduleCacheStore()
	if err != nil {
		return err
	}
	raw, err := json.Marshal(submoduleCacheValue{Populated: populated})
	if err != nil {
		return fmt.Errorf("caching the submodule verdict: %w", err)
	}
	if err := store.Put(cachePath, cache.Entry{Payload: raw}); err != nil {
		return fmt.Errorf("caching the submodule verdict: %w", err)
	}
	return nil
}

func submodulesPopulatedUncached(cachePath string) bool {
	gm := filepath.Join(cachePath, ".gitmodules")
	if _, err := os.Stat(gm); err != nil {
		return true
	}
	out, err := exec.Command("git", "config", "-f", gm, "--get-regexp", `submodule\..*\.path`).Output()
	if err != nil {
		return true // no submodule.*.path entries — nothing to verify
	}
	for line := range strings.SplitSeq(strings.TrimSpace(string(out)), "\n") {
		fields := strings.Fields(line)
		if len(fields) < 2 {
			continue
		}
		entries, err := os.ReadDir(filepath.Join(cachePath, fields[1]))
		if err != nil {
			// ABSENT is not incomplete. git materializes an empty placeholder
			// directory for every GITLINK it clones, so a path missing entirely
			// was never gitlinked — a .gitmodules entry with no index entry, which
			// populateSubmodules cannot fetch either (it walks the index). Treating
			// that as incomplete would make the export permanently unfresh and
			// re-clone the repo on EVERY command, forever. Only an existing-but-
			// empty directory is the real unpopulated-gitlink case.
			continue
		}
		if len(entries) == 0 {
			return false
		}
	}
	return true
}

// DownloadRepo downloads a remote repo to the cache, as a WHOLE PROJECT: every
// submodule it declares is populated (see populateSubmodules), because a `--repo`
// cache is driven by the charly binary and any submodule may be load-bearing.
// Returns the cache path where the repo was stored.
//
// Freshness contract: the cache is reused ONLY when its recorded provenance
// (the commit the export was cloned from) equals the ref's CURRENTLY resolved
// commit — so a branch that advanced upstream (main) is re-downloaded instead
// of silently serving stale content. The check costs the one ls-remote
// GitResolveRef already performs; for immutable tags the provenance always
// matches, so their cache-hit behavior is unchanged. A cache written before
// this contract has no provenance and is re-downloaded once, then self-heals.
//
// A caller that reads only the repo's OWN TREE uses DownloadRepoFiles instead.
func DownloadRepo(repoPath string, version string) (string, error) {
	return downloadRepoWithOverride(repoPath, version, fetchProject)
}

// DownloadRepoFiles downloads a remote repo to the cache FILES-ONLY: the repo's
// own tree (its charly.yml, its .agents/ trees, its candy/ dirs) and nothing
// else. Declared submodules are NEITHER fetched NOR required, so an unreachable
// one can never fail this fetch.
//
// It exists for the corpus/docs SOURCE readers — `charly marketplace generate`
// (via candywalk.CollectEntitiesRemote) is the caller that forced it: it reads a
// manifest and a skills tree and never a submodule, yet had to inherit a
// whole-project fetch that initialised all 412 gitlinks of
// opencharly/opencharly and failed outright when one could not be reached
// (spec#279). Fetching content the reader cannot use is a cost defect (spec#267);
// failing on it is a correctness defect.
//
// The returned export is a DIFFERENT CACHE ENTRY from DownloadRepo's
// (<cache>/.files/<repo>@<version> vs <cache>/<repo>@<version>): content decides
// the key, so a
// corpus run and a `--repo` run never re-download each other's entry, and the
// submodule-completeness predicate the `--repo` cache needs is never applied to
// a tree export (see repoCacheFreshMode).
//
// The signature is exactly candywalk.RemoteResolver's, so a generator passes it
// as the seam with no SDK change:
//
//	candywalk.CollectEntitiesRemote(roots, refs.DownloadRepoFiles)
func DownloadRepoFiles(repoPath string, version string) (string, error) {
	return downloadRepoWithOverride(repoPath, version, fetchFiles)
}

// downloadRepoWithOverride is the ONE entry-point body both public fetches share:
// the RDD local override first, then the mode-specific fetch.
func downloadRepoWithOverride(repoPath, version string, mode fetchMode) (string, error) {
	// RDD local-override (CHARLY_REPO_OVERRIDE): resolve a remote repo ref to a LOCAL
	// working tree instead of fetching, so an UNCOMMITTED candy/charly.yml change can
	// be built and evaluated by ANY consumer before it is pushed. Enforced HERE, at the
	// fetch LEAF, so every caller inherits it — the loader-side orchestration AND the
	// direct callers (`charly marketplace generate`, `charly docs generate`,
	// pluginsgen). The override tree is the dev's LIVE tree: used verbatim, never
	// migrated (migration would mutate the working tree). It is a live checkout, so it
	// already holds whatever submodule content the dev has: the override is mode-neutral.
	if dir, ok, err := proc.RepoOverrideDir(repoPath, os.Getenv(proc.RepoOverrideEnv)); err != nil {
		return "", err
	} else if ok {
		return dir, nil
	}
	return downloadRepoFromMode(RepoGitURL(repoPath), repoPath, version, mode)
}

// downloadRepoFromMode is the ONE fetch implementation, parameterised by
// fetchMode: resolve → lock → fresh? → clone (mode) → publish. It takes
// the clone URL explicitly (rather than deriving it from repoPath) so the
// freshness contract is testable against a local file:// remote.
func downloadRepoFromMode(repoURL, repoPath, version string, mode fetchMode) (string, error) {
	// Resolve the ref to a commit hash
	commit, err := GitResolveRef(repoURL, version)
	if err != nil {
		return "", fmt.Errorf("resolving %s:%s: %w", repoPath, version, err)
	}

	cachePath, err := repoCachePathFor(repoPath, version, mode)
	if err != nil {
		return "", err
	}

	// Serialize concurrent download/refresh of the SAME cache path (a blocking
	// per-path file lock, the plugin build-cache pattern): the loser re-checks
	// provenance under the lock and reuses the winner's fresh export instead of
	// cloning over it.
	release, err := lock.AcquireFileLock(cachePath+".lock", true)
	if err != nil {
		return "", fmt.Errorf("acquiring repo cache lock %s: %w", cachePath, err)
	}
	defer func() { _ = release() }()

	fresh, err := repoCacheFreshMode(cachePath, commit, mode)
	if err != nil {
		return "", err
	}
	if fresh {
		return cachePath, nil
	}

	if mode == fetchFiles {
		fmt.Fprintf(os.Stderr, "Downloading %s:%s (files only)...\n", repoPath, version)
	} else {
		fmt.Fprintf(os.Stderr, "Downloading %s:%s...\n", repoPath, version)
	}

	// Clone into a sibling temp dir first, then swap: readers see either the
	// complete old export or the complete new one, never a half-cloned tree.
	tmpPath := cachePath + ".download"
	_ = os.RemoveAll(tmpPath) // leftover from an interrupted earlier download
	if err := gitCloneMode(repoURL, version, commit, tmpPath, mode); err != nil {
		_ = os.RemoveAll(tmpPath)
		return "", fmt.Errorf("downloading %s:%s: %w", repoPath, version, err)
	}

	// Remove .git directory to save space (cache is read-only)
	_ = os.RemoveAll(filepath.Join(tmpPath, ".git"))

	// Publish: swing any old export aside, move the fresh one in, then drop the
	// old — the no-tree window is the single rename between them, and a publish
	// failure restores the old export.
	gcPath := cachePath + ".gc"
	_ = os.RemoveAll(gcPath)
	hadOld := false
	if _, err := os.Stat(cachePath); err == nil {
		hadOld = true
		if err := os.Rename(cachePath, gcPath); err != nil {
			_ = os.RemoveAll(tmpPath)
			return "", fmt.Errorf("parking old repo cache %s: %w", cachePath, err)
		}
	}
	if err := os.Rename(tmpPath, cachePath); err != nil {
		if hadOld {
			_ = os.Rename(gcPath, cachePath)
		}
		_ = os.RemoveAll(tmpPath)
		return "", fmt.Errorf("publishing repo cache %s: %w", cachePath, err)
	}
	_ = os.RemoveAll(gcPath)

	return cachePath, WriteRepoCacheProvenance(cachePath, commit)
}

// GitDefaultBranch detects the default branch of a remote repository.
// Uses git ls-remote --symref to find what HEAD points to.
// Returns the branch name (e.g., "main", "master").
//
// This is the RAW primitive — it always hits the network. Caching is the
// GitClient's job (refs/git_client.go): every consumer that needs a cached answer
// goes through GitClient.DefaultBranch: one cache, one layer (R3/R5).
func GitDefaultBranch(repoURL string) (string, error) {
	out, err := runGitOp(false, "", nil, "ls-remote", "--symref", repoURL, "HEAD")
	if err != nil {
		return "", fmt.Errorf("git ls-remote --symref %s HEAD: %w", repoURL, err)
	}
	branch := parseDefaultBranch(string(out))
	if branch == "" {
		return "", fmt.Errorf("could not determine default branch for %s", repoURL)
	}
	return branch, nil
}

// parseDefaultBranch extracts the branch name from git ls-remote --symref output.
// Example line: "ref: refs/heads/main\tHEAD"
func parseDefaultBranch(output string) string {
	for line := range strings.SplitSeq(output, "\n") {
		line = strings.TrimSpace(line)
		if after, ok := strings.CutPrefix(line, "ref: refs/heads/"); ok {
			// "ref: refs/heads/main\tHEAD" -> "main"
			ref := after
			if before, _, ok := strings.Cut(ref, "\t"); ok {
				return before
			}
		}
	}
	return ""
}

// GitLatestTag queries a remote repo for tags and returns the highest semver tag.
// Looks for tags matching v* pattern, sorts by semver, returns the highest.
// Returns an error if no version tags are found.
//
// This is the RAW primitive — it always hits the network. Caching is the
// GitClient's job (refs/git_client.go): every consumer that needs a cached answer
// goes through GitClient.LatestTag, which wraps this primitive with the persistent
// `cache:` section of the per-host charly.yml: one cache, one layer (R3/R5).
func GitLatestTag(repoURL string) (string, error) {
	out, err := runGitOp(false, "", nil, "ls-remote", "--tags", repoURL)
	if err != nil {
		return "", fmt.Errorf("git ls-remote --tags %s: %w", repoURL, err)
	}

	tags := parseTagRefs(string(out))
	if len(tags) == 0 {
		return "", fmt.Errorf("no version tags found in %s", repoURL)
	}

	sort.Slice(tags, func(i, j int) bool {
		return CompareSemver(tags[i], tags[j]) < 0
	})

	return tags[len(tags)-1], nil
}

// ErrNoRelease is the answer of GitNewestRelease for a repository without a release.
var ErrNoRelease = errors.New("the repository has no release")

// GitNewestRelease asks a repository's host for its newest release, the highest git tag in the CalVer form (D-REF-11).
// It keeps no answer. Its error is ErrNoRelease when the host lists no such tag, and any other one when the host does
// not say which tags there are.
func GitNewestRelease(repoURL string) (root.Release, error) {
	out, err := runGitOp(false, "", nil, "ls-remote", "--tags", repoURL)
	if err != nil {
		return "", fmt.Errorf("git ls-remote --tags %s: %w", repoURL, err)
	}
	releases := slices.DeleteFunc(parseTagRefs(string(out)), func(tag string) bool { return !isReleaseName(tag) })
	if len(releases) == 0 {
		return "", fmt.Errorf("%s: %w", repoURL, ErrNoRelease)
	}
	return root.Release(slices.MaxFunc(releases, CompareSemver)), nil
}

// parseTagRefs extracts tag names from git ls-remote --tags output.
// Filters for v* tags and excludes peeled refs (^{}).
func parseTagRefs(output string) []string {
	var tags []string
	seen := make(map[string]bool)
	for line := range strings.SplitSeq(output, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		parts := strings.Fields(line)
		if len(parts) < 2 {
			continue
		}
		ref := parts[1]
		// Skip peeled refs
		if strings.HasSuffix(ref, "^{}") {
			continue
		}
		tag := strings.TrimPrefix(ref, "refs/tags/")
		if !strings.HasPrefix(tag, "v") {
			continue
		}
		if !seen[tag] {
			seen[tag] = true
			tags = append(tags, tag)
		}
	}
	return tags
}

// CompareSemver compares two semver-like version strings (e.g. "v1.2.3").
// Returns -1 if a < b, 0 if equal, 1 if a > b.
// It delegates to spec/calver.CompareCalVer — the single dotted-version comparator
// (which strips the "v" prefix and falls back to lexical comparison for
// non-numeric parts) — so semver and CalVer strings share ONE implementation.
func CompareSemver(a, b string) int {
	return calver.CompareCalVer(a, b)
}

// isHex returns true if s contains only hexadecimal characters
func isHex(s string) bool {
	for _, c := range s {
		if (c < '0' || c > '9') && (c < 'a' || c > 'f') && (c < 'A' || c > 'F') {
			return false
		}
	}
	return len(s) > 0
}

// cache freshness: see latest_tag_cache.go
