package proc

import (
	"fmt"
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

// makeStaleTemp creates a /tmp/<prefix><suffix> file whose mtime is set
// to age ago. Returns the path. Test cleans up via t.Cleanup.
func makeStaleTemp(t *testing.T, prefix, suffix string, age time.Duration) string {
	t.Helper()
	p := filepath.Join("/tmp", prefix+suffix)
	if err := os.WriteFile(p, []byte("x"), 0o600); err != nil {
		t.Fatalf("create %s: %v", p, err)
	}
	t.Cleanup(func() { _ = os.Remove(p) })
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
	p := makeStaleTemp(t, "charly-merge-", "held-9913-test.tar", 10*time.Minute)
	// Open the file and KEEP the handle so /proc/self/fd reports it.
	f, err := os.Open(p)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close() //nolint:errcheck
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
	dir, release, err := MkdirTempHeld("/tmp", "charly-tunnel-")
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
// The image is a copy of /bin/sleep inside a private temp root, so no other process's sweep
// reaches it and the arm measures the guard alone. The control arm proves the same file IS reaped
// once its process exits — the guard is liveness, not a name.
func TestSweep_RunningImageKept(t *testing.T) {
	resetCleanupState(t)
	body, err := os.ReadFile("/bin/sleep")
	if err != nil {
		t.Skipf("no /bin/sleep on this host: %v", err)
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

	// Start returns only after the child has exec'd, so /proc/<pid>/exe already names the image
	// and no wait is needed.
	cmd := exec.Command(p, "60")
	if err := cmd.Start(); err != nil {
		t.Fatalf("start %s: %v", p, err)
	}
	exePath := filepath.Join("/proc", strconv.Itoa(cmd.Process.Pid), "exe")

	SweepStaleTemps()
	if _, err := os.Stat(p); err != nil {
		exe, lerr := os.Readlink(exePath)
		_, serr := os.Stat(exePath)
		// The child's /proc state says whether it is a zombie (exited, not yet reaped) or alive;
		// only a zombie is Waited on, so a swept-but-live child never blocks this report.
		state, serr := childState(cmd.Process.Pid)
		fate := "state=" + state
		if serr != nil {
			fate = "state unreadable: " + serr.Error()
		}
		if state == "Z" {
			fate += ", wait: " + cmd.Wait().Error()
		}
		t.Fatalf("a RUNNING image was swept: %v (exe readlink %q, readlink err %v, stat err %v; child %s; held under the root: %v)",
			err, exe, lerr, serr, fate, heldUnder(dir))
	}

	// Control: Wait reaps the child, so /proc/<pid> is gone and the identical file is stale and
	// unheld — the sweep reaps it. Without this arm the test would pass for a sweep that reaps
	// nothing at all.
	_ = cmd.Process.Kill()
	_ = cmd.Wait()
	SweepStaleTemps()
	if _, err := os.Stat(p); !os.IsNotExist(err) {
		t.Errorf("expected the now-unheld image swept, stat = %v (held under the root: %v)", err, heldUnder(dir))
	}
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
