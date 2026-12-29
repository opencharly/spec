package proc

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

// resetCleanupState wipes the temp-cleanup registry between tests so
// state from one test doesn't leak into another. Required because the
// registry is package-global.
func resetCleanupState(t *testing.T) {
	t.Helper()
	tempCleanupsMu.Lock()
	tempCleanups = map[string]struct{}{}
	tempCleanupsMu.Unlock()
}

func TestRegisterAndRunCleanups(t *testing.T) {
	resetCleanupState(t)
	dir := t.TempDir()
	a := filepath.Join(dir, "a")
	b := filepath.Join(dir, "b")
	for _, p := range []string{a, b} {
		if err := os.WriteFile(p, []byte("x"), 0o600); err != nil {
			t.Fatalf("seed %s: %v", p, err)
		}
		RegisterTempCleanup(p)
	}
	runRegisteredCleanups()
	for _, p := range []string{a, b} {
		if _, err := os.Stat(p); !os.IsNotExist(err) {
			t.Errorf("expected %s removed, stat err = %v", p, err)
		}
	}
}

func TestRegisterIdempotent(t *testing.T) {
	resetCleanupState(t)
	p := filepath.Join(t.TempDir(), "x")
	RegisterTempCleanup(p)
	RegisterTempCleanup(p)
	RegisterTempCleanup(p)
	tempCleanupsMu.Lock()
	n := len(tempCleanups)
	tempCleanupsMu.Unlock()
	if n != 1 {
		t.Errorf("registry size = %d, want 1 (deduped)", n)
	}
}

func TestUnregisterRemovesFromRegistry(t *testing.T) {
	resetCleanupState(t)
	p := filepath.Join(t.TempDir(), "x")
	if err := os.WriteFile(p, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	RegisterTempCleanup(p)
	UnregisterTempCleanup(p)
	runRegisteredCleanups()
	// File must still exist — the unregister means the signal handler
	// no longer claims responsibility for it.
	if _, err := os.Stat(p); err != nil {
		t.Errorf("file should still exist after unregister, stat = %v", err)
	}
}

// makeStaleTemp creates a <prefix><suffix> file whose mtime is set to age ago and returns its path.
// The file lies in a temp root of this test alone, which the sweep under test scans: another
// process, such as a second run of this suite, neither sweeps it nor writes the same file.
func makeStaleTemp(t *testing.T, prefix, suffix string, age time.Duration) string {
	t.Helper()
	root := t.TempDir()
	t.Setenv("TMPDIR", root)
	p := filepath.Join(root, prefix+suffix)
	if err := os.WriteFile(p, []byte("x"), 0o600); err != nil {
		t.Fatalf("create %s: %v", p, err)
	}
	old := time.Now().Add(-age)
	if err := os.Chtimes(p, old, old); err != nil {
		t.Fatalf("chtimes %s: %v", p, err)
	}
	return p
}

func TestSweep_OldNotHeld_Removed(t *testing.T) {
	resetCleanupState(t)
	p := makeStaleTemp(t, "charly-merge-", "fakestale-9911-test.tar", 10*time.Minute)
	SweepStaleTemps()
	if _, err := os.Stat(p); !os.IsNotExist(err) {
		t.Errorf("expected swept (mtime > 5min, no holder), stat = %v", err)
	}
}

func TestSweep_RecentNotHeld_Kept(t *testing.T) {
	resetCleanupState(t)
	// 1-minute-old: under the 5-minute safety floor.
	p := makeStaleTemp(t, "charly-merge-", "fresh-9912-test.tar", 1*time.Minute)
	SweepStaleTemps()
	if _, err := os.Stat(p); err != nil {
		t.Errorf("expected kept (under safety floor), stat = %v", err)
	}
}

func TestSweep_HeldByCurrentProcess_Kept(t *testing.T) {
	resetCleanupState(t)
	// Create the temp, take the descriptor, and only THEN make it look stale. The order is
	// the property under test: a sweep — this one or another process's — that judges the
	// file old must also see the holder, because the descriptor exists before the mtime
	// does. Backdating first leaves a window in which a concurrent sweep sees a stale file
	// with no holder yet and removes it, which no sweep can avoid and no test may demand.
	// The fixture lives in a temp root only THIS process's sweep scans: another
	// process — a concurrent test binary, a `charly` invocation — sweeps its own
	// os.TempDir() and /tmp, and must not decide the outcome of this test. The sweep
	// under test runs here, over the same private root.
	root := t.TempDir()
	t.Setenv("TMPDIR", root)
	p := filepath.Join(root, "charly-merge-held-9913-test.tar")
	if err := os.WriteFile(p, []byte("x"), 0o600); err != nil {
		t.Fatalf("create %s: %v", p, err)
	}
	t.Cleanup(func() { _ = os.Remove(p) })
	f, err := os.Open(p)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close() //nolint:errcheck
	old := time.Now().Add(-10 * time.Minute)
	if err := os.Chtimes(p, old, old); err != nil {
		t.Fatalf("chtimes %s: %v", p, err)
	}
	SweepStaleTemps()
	if _, err := os.Stat(p); err != nil {
		t.Errorf("expected kept (held open by current process), stat = %v", err)
	}
}

func TestSweep_NonCharlyFile_Untouched(t *testing.T) {
	resetCleanupState(t)
	// Outside the charly- namespace.
	p := makeStaleTemp(t, "junk-", "9914-test.tar", 10*time.Minute)
	SweepStaleTemps()
	if _, err := os.Stat(p); err != nil {
		t.Errorf("expected non-charly file kept, stat = %v", err)
	}
}

// TestSweep_AnyCharlyNameSwept proves the sweep reaps a stale, unheld temp under ANY charly- name —
// including the creators the old per-creator list never named (the leak this replaced).
func TestSweep_AnyCharlyNameSwept(t *testing.T) {
	resetCleanupState(t)
	for _, prefix := range []string{"charly-systemd-", "charly-venue-builder-tar-", "charly-bed-cfg-", "charly-anything-new-"} {
		p := makeStaleTemp(t, prefix, "9916-test.x", 10*time.Minute)
		SweepStaleTemps()
		if _, err := os.Stat(p); !os.IsNotExist(err) {
			t.Errorf("prefix %q: expected swept, stat = %v", prefix, err)
		}
	}
}

// TestSweep_HeldTunnelDirKept proves a live forward's socket directory survives another
// process's sweep however old it is: it is held (MkdirTempHeld), which is what keeps a live
// charly temp out of the sweep — not a name exception.
func TestSweep_HeldTunnelDirKept(t *testing.T) {
	resetCleanupState(t)
	// A private temp root, as in TestSweep_HeldByCurrentProcess_Kept: another process's
	// sweep must not decide this test's outcome, and a hold can only be observed by the
	// sweep that scans the root the held entry lives in.
	root := t.TempDir()
	t.Setenv("TMPDIR", root)
	dir, release, err := MkdirTempHeld(root, "charly-tunnel-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { release(); _ = os.RemoveAll(dir) })
	old := time.Now().Add(-30 * time.Minute)
	if err := os.Chtimes(dir, old, old); err != nil {
		t.Fatal(err)
	}
	SweepStaleTemps()
	if _, err := os.Stat(dir); err != nil {
		t.Errorf("expected the held tunnel directory kept, stat = %v", err)
	}
}

// TestSweep_RunningImageKept proves the sweep treats a process's EXECUTABLE IMAGE as held, the
// way it treats an open descriptor: a binary that runs from a swept temp root stays while it runs.
// The image is a copy of THIS test binary inside a private temp root, so no other process's sweep
// reaches it and the arm measures the guard alone; the copy blocks on its stdin, so it lives until
// its parent closes the pipe and no sleep is involved. The control arm proves the same file IS
// reaped once its process exits — the guard is liveness, not a name.
func TestSweep_RunningImageKept(t *testing.T) {
	resetCleanupState(t)
	self, err := os.Executable()
	if err != nil {
		t.Skipf("no executable path on this host: %v", err)
	}
	body, err := os.ReadFile(self)
	if err != nil {
		t.Skipf("cannot read %s: %v", self, err)
	}
	// A private root: the sweep scans $TMPDIR as well as /tmp, and this keeps the image out of
	// every other process's reach so the assertion measures the guard and nothing else.
	dir := t.TempDir()
	t.Setenv("TMPDIR", dir)
	p := filepath.Join(dir, "charly-image-test")
	if err := os.WriteFile(p, body, 0o755); err != nil {
		t.Fatalf("write %s: %v", p, err)
	}
	old := time.Now().Add(-10 * time.Minute)
	if err := os.Chtimes(p, old, old); err != nil {
		t.Fatalf("chtimes %s: %v", p, err)
	}

	// The copy re-executes this test binary as the helper test, which says that it runs and then blocks on
	// stdin. Start returns before /proc/<pid>/exe names the new program, so the sweep waits for the helper's
	// line: from then until the pipe is closed below the image runs.
	cmd := exec.Command(p, "-test.run=^TestSweepImageHelper$")
	cmd.Env = append(os.Environ(), imageHelperEnv+"=1")
	stdin, err := cmd.StdinPipe()
	if err != nil {
		t.Fatalf("stdin pipe: %v", err)
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatalf("stdout pipe: %v", err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatalf("start %s: %v", p, err)
	}
	if said, err := bufio.NewReader(stdout).ReadString('\n'); err != nil || said != imageRuns {
		t.Fatalf("the helper said %q before it ran: %v", said, err)
	}
	exePath := filepath.Join("/proc", strconv.Itoa(cmd.Process.Pid), "exe")

	SweepStaleTemps()
	if _, err := os.Stat(p); err != nil {
		exe, lerr := os.Readlink(exePath)
		state, _ := childState(cmd.Process.Pid)
		t.Fatalf("a RUNNING image was swept: %v (exe readlink %q, err %v; child state %q; held under the root: %v)",
			err, exe, lerr, state, heldUnder(dir))
	}

	// Control: after the child exits and is reaped the same file is stale and unheld, so the sweep
	// reaps it. Without this arm the test would pass for a sweep that reaps nothing at all.
	_ = stdin.Close()
	_ = cmd.Wait()
	SweepStaleTemps()
	if _, err := os.Stat(p); !os.IsNotExist(err) {
		t.Errorf("expected the now-unheld image swept, stat = %v (held under the root: %v)", err, heldUnder(dir))
	}
}

// imageHelperEnv marks the re-executed child of TestSweep_RunningImageKept.
const imageHelperEnv = "CHARLY_SPEC_SWEEP_IMAGE_HELPER"

// imageRuns is the line the helper writes once its own program runs.
const imageRuns = "the image runs\n"

// TestSweepImageHelper is the re-executed child: it says that it runs, blocks on stdin so the image stays
// running while its parent sweeps, and returns when the parent closes the pipe. It skips in an ordinary run.
func TestSweepImageHelper(t *testing.T) {
	if os.Getenv(imageHelperEnv) != "1" {
		t.Skip("helper process only")
	}
	if _, err := os.Stdout.WriteString(imageRuns); err != nil {
		t.Fatal(err)
	}
	_, _ = io.Copy(io.Discard, os.Stdin)
}

// childState is the one-letter state field of /proc/<pid>/stat ("R", "S", "Z", …). A zombie keeps
// its /proc entry while /proc/<pid>/exe is already gone, which is how a child that exits after a
// successful exec is told apart from one that is still running.
func childState(pid int) (string, error) {
	b, err := os.ReadFile(filepath.Join("/proc", strconv.Itoa(pid), "stat"))
	if err != nil {
		return "", err
	}
	s := string(b)
	i := strings.LastIndex(s, ")")
	if i < 0 || i+3 > len(s) {
		return "", fmt.Errorf("unparsable stat: %q", s)
	}
	return string(s[i+2]), nil
}

// heldUnder lists the paths the sweep's collector reports under root — the diagnostic that says
// WHICH guard answered when an arm fails.
func heldUnder(root string) []string {
	var out []string
	for p := range openedFilesByAnyProcess() {
		if strings.HasPrefix(p, root) {
			out = append(out, p)
		}
	}
	return out
}

// TestSweepCandidate_OpenAfterTheSnapshotIsKept pins the per-candidate re-probe: the entry
// snapshot is one answer at one instant, and a descriptor that exists when the candidate is
// judged keeps the temp even though the snapshot, taken before it was opened, has no entry
// for it. The test fails if the re-probe is removed: an empty snapshot alone would sweep.
func TestSweepCandidate_OpenAfterTheSnapshotIsKept(t *testing.T) {
	root := t.TempDir()
	p := filepath.Join(root, "charly-merge-probe-9915-test.tar")
	if err := os.WriteFile(p, []byte("x"), 0o600); err != nil {
		t.Fatalf("create %s: %v", p, err)
	}
	t.Cleanup(func() { _ = os.Remove(p) })
	f, err := os.Open(p)
	if err != nil {
		t.Fatal(err)
	}
	old := time.Now().Add(-10 * time.Minute)
	if err := os.Chtimes(p, old, old); err != nil {
		t.Fatalf("chtimes %s: %v", p, err)
	}

	if sweepCandidate(p, map[string]bool{}, os.Getuid()) {
		t.Fatal("removed a temp a process holds open: the entry snapshot is not the liveness answer")
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	if !sweepCandidate(p, map[string]bool{}, os.Getuid()) {
		t.Fatal("kept a stale, unheld temp: the re-probe must not block the sweep")
	}
}
