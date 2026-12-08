package proc

import (
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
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

// TestSweep_RunningImageKept proves the sweep treats a process's EXECUTABLE IMAGE as held. Without
// the /proc/<pid>/exe leg, the replicated controller charly — a `charly-*` file in $TMPDIR that a
// deploy RUNS FROM — looked unheld and was swept while running, and the process's next self-fork
// answered ENOENT (opencharly/spec#590). The control arm proves the same file IS swept once its
// process exits: the guard is liveness, not a name exception.
func TestSweep_RunningImageKept(t *testing.T) {
	resetCleanupState(t)
	const src = "/bin/sleep"
	body, err := os.ReadFile(src)
	if err != nil {
		t.Skipf("no %s on this host: %v", src, err)
	}
	p := filepath.Join("/tmp", "charly-image-9917-test")
	if err := os.WriteFile(p, body, 0o755); err != nil {
		t.Fatalf("write %s: %v", p, err)
	}
	t.Cleanup(func() { _ = os.Remove(p) })
	old := time.Now().Add(-10 * time.Minute)
	if err := os.Chtimes(p, old, old); err != nil {
		t.Fatalf("chtimes %s: %v", p, err)
	}

	cmd := exec.Command(p, "60")
	if err := cmd.Start(); err != nil {
		t.Fatalf("start %s: %v", p, err)
	}
	waitForImage(t, cmd.Process.Pid, p)

	SweepStaleTemps()
	if _, err := os.Stat(p); err != nil {
		t.Fatalf("a RUNNING image was swept: %v", err)
	}

	// Control: once the process is gone the identical file is stale and unheld, so the sweep must
	// reap it — otherwise this test would pass for a sweep that reaps nothing at all.
	_ = cmd.Process.Kill()
	_ = cmd.Wait()
	deadline := time.Now().Add(5 * time.Second)
	for {
		if _, err := os.Stat(filepath.Join("/proc", strconv.Itoa(cmd.Process.Pid), "exe")); err != nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("pid %d still has an image after Wait", cmd.Process.Pid)
		}
		time.Sleep(10 * time.Millisecond)
	}
	SweepStaleTemps()
	if _, err := os.Stat(p); !os.IsNotExist(err) {
		t.Errorf("expected the now-unheld image swept, stat = %v", err)
	}
}

// waitForImage waits (bounded) until /proc/<pid>/exe names want — the readiness condition that the
// child has actually exec'd the copied image.
func waitForImage(t *testing.T, pid int, want string) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for {
		got, err := os.Readlink(filepath.Join("/proc", strconv.Itoa(pid), "exe"))
		if err == nil && got == want {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("pid %d never ran %s (last exe=%q err=%v)", pid, want, got, err)
		}
		time.Sleep(10 * time.Millisecond)
	}
}
