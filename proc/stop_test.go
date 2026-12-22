package proc

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"golang.org/x/sys/unix"
)

// boundShell runs script under sh with the stop sequence bound to ctx.
func boundShell(ctx context.Context, script string, grace time.Duration) (*exec.Cmd, *Stop) {
	cmd := exec.CommandContext(ctx, "sh", "-c", script)
	return cmd, Bind(cmd, grace)
}

// startReady starts s's child, whose processes hold the write end of a pipe as descriptor 3, and
// returns once they have written n ready lines there. So a test ends the context when the
// processes it is about are in place, however long the host took to start them. The returned
// end reads EOF when the last process that holds descriptor 3 has ended.
func startReady(t *testing.T, cmd *exec.Cmd, n int) *os.File {
	t.Helper()
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = r.Close() })
	cmd.ExtraFiles = []*os.File{w}
	err = cmd.Start()
	_ = w.Close()
	if err != nil {
		t.Fatal(err)
	}
	want := strings.Repeat("ready\n", n)
	got := make([]byte, len(want))
	if _, err := io.ReadFull(r, got); err != nil || string(got) != want {
		t.Fatalf("child readiness = %q, %v, want %q", got, err, want)
	}
	return r
}

// D-PROTO-8: a cancelled child is ended with its whole process group, so nothing it started
// outlives the grace. The grandchild ignores SIGTERM and holds none of the child's streams, so the
// child exits at once and only the SIGKILL at the end of the grace ends the grandchild.
func TestStopEndsTheGroupAfterTheGrace(t *testing.T) {
	marker := filepath.Join(t.TempDir(), "grandchild-ran-to-its-end")
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	cmd, s := boundShell(ctx, fmt.Sprintf("(trap '' TERM; echo ready >&3; sleep 30; touch %q) >/dev/null 2>&1 & sleep 30", marker), time.Second)
	alive := startReady(t, cmd, 1)

	cancel()
	_ = s.Wait()
	if _, err := io.Copy(io.Discard, alive); err != nil {
		t.Fatalf("wait for the group to end: %v", err)
	}
	if _, err := os.Stat(marker); err == nil {
		t.Fatal("a grandchild outlived the grace and ran to its end")
	}
}

// D-PROTO-8, sudo's shape: the child relays SIGTERM to a command it runs in a session of its own.
// The sequence asks the child to stop before it ends it, so the relayed SIGTERM stops the command
// and the sequence sends no SIGKILL. An immediate SIGKILL would end the relay before it relayed
// anything, and the command would hold the output pipes.
func TestStopAsksAnEscapedCommandToStop(t *testing.T) {
	stopped := filepath.Join(t.TempDir(), "command-stopped")
	sent := countGroupSignals(t)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	cmd, s := boundShell(ctx, fmt.Sprintf(`setsid sh -c 'trap "kill \$s; touch %s; exit 0" TERM; sleep 30 & s=$!; echo ready >&3; wait' &
kid=$!
trap 'kill -TERM $kid; wait $kid; exit 143' TERM
echo ready >&3
wait $kid`, stopped), time.Minute)
	cmd.Stdout = new(strings.Builder)
	startReady(t, cmd, 2)

	cancel()
	_ = s.Wait()
	if got := sent(); len(got) != 1 || got[0] != syscall.SIGTERM {
		t.Fatalf("signals sent = %v, want one SIGTERM", got)
	}
	if _, err := os.Stat(stopped); err != nil {
		t.Fatalf("the escaped command was never asked to stop: %v", err)
	}
}

// D-PROTO-8: nothing the work leaves behind holds the caller past the grace. The escaped command
// ignores SIGTERM and holds the output pipe for its whole life; Wait still returns once the grace
// has passed, because the pipes are closed then.
func TestStopReturnsAfterTheGrace(t *testing.T) {
	const grace, life = time.Second, 30 * time.Second
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	cmd, s := boundShell(ctx, fmt.Sprintf(`setsid sh -c "trap '' TERM; echo ready >&3; sleep %.0f" & sleep %[1]f`, life.Seconds()), grace)
	cmd.Stdout = new(strings.Builder)
	startReady(t, cmd, 1)

	start := time.Now()
	cancel()
	_ = s.Wait()
	if took := time.Since(start); took < grace || took >= life {
		t.Fatalf("Wait returned %s after the cancellation, want the %s grace and not the escaped command's %s life", took, grace, life)
	}
}

// A child that stops on the SIGTERM leaves nothing for the SIGKILL, and no SIGKILL is sent once
// it is reaped: the group's id it would address is free to belong to another process.
func TestStopSendsNoKillAfterTheChildStopped(t *testing.T) {
	var mu sync.Mutex
	sent := map[syscall.Signal]int{}
	orig := killGroup
	killGroup = func(pgid int, sig syscall.Signal) error {
		mu.Lock()
		sent[sig]++
		mu.Unlock()
		return orig(pgid, sig)
	}
	t.Cleanup(func() { killGroup = orig })

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	cmd, s := boundShell(ctx, "exec sleep 30", time.Second)
	// Establish that there is a child to signal before testing cancellation.
	if err := cmd.Start(); err != nil {
		t.Fatalf("start child: %v", err)
	}
	cancel()
	var exitErr *exec.ExitError
	if err := s.Wait(); !errors.As(err, &exitErr) {
		t.Fatalf("wait for terminated child: got %v, want an exit error", err)
	}
	// Past the grace, when a pending SIGKILL would have fired.
	time.Sleep(1500 * time.Millisecond)
	mu.Lock()
	defer mu.Unlock()
	if sent[syscall.SIGTERM] != 1 || sent[syscall.SIGKILL] != 0 {
		t.Fatalf("signals sent = %v, want one SIGTERM and no SIGKILL after the child stopped", sent)
	}
}

// OnStop runs when the context ends, before any signal, with the child's pid — while the child
// is still exactly as the bound found it.
func TestStopOnStopSeesTheLiveChild(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	_, s := boundShell(ctx, "exec sleep 30", time.Second)
	var alive bool
	var seen int
	s.OnStop(func(pid int) { seen, alive = pid, syscall.Kill(pid, 0) == nil })
	_ = s.Run()
	if seen == 0 || !alive {
		t.Fatalf("OnStop saw pid %d alive=%v, want the running child", seen, alive)
	}
}

// Output returns the child's stdout and carries its stderr on the exit error, as
// exec.Cmd.Output does.
func TestStopOutput(t *testing.T) {
	_, s := boundShell(context.Background(), "echo out; echo err >&2; exit 3", time.Second)
	out, err := s.Output()
	if string(out) != "out\n" {
		t.Fatalf("Output = %q, want %q", out, "out\n")
	}
	var ee *exec.ExitError
	if !errors.As(err, &ee) {
		t.Fatalf("Output error = %v, want an exit error", err)
	}
	if ee.ExitCode() != 3 || string(ee.Stderr) != "err\n" {
		t.Fatalf("Output exit %d stderr %q, want exit 3 carrying the child's stderr", ee.ExitCode(), ee.Stderr)
	}
}

// countGroupSignals substitutes killGroup to record the group signals a stop sequence sends.
func countGroupSignals(t *testing.T) func() []syscall.Signal {
	t.Helper()
	var mu sync.Mutex
	var sent []syscall.Signal
	orig := killGroup
	killGroup = func(pgid int, sig syscall.Signal) error {
		mu.Lock()
		sent = append(sent, sig)
		mu.Unlock()
		return orig(pgid, sig)
	}
	t.Cleanup(func() { killGroup = orig })
	return func() []syscall.Signal { mu.Lock(); defer mu.Unlock(); return append([]syscall.Signal(nil), sent...) }
}

// runAndObserveGroup runs a sleeping child under cmd's bound sequence, ends it through cancel
// (which the caller has armed), and returns the child's pid and its process group as the
// sequence found them.
func runAndObserveGroup(t *testing.T, s *Stop) (pid, pgid int) {
	t.Helper()
	seen := make(chan [2]int, 1)
	s.OnStop(func(p int) {
		g, err := syscall.Getpgid(p)
		if err != nil {
			g = -1
		}
		seen <- [2]int{p, g}
	})
	start := time.Now()
	_ = s.Run()
	if took := time.Since(start); took > 5*time.Second {
		t.Fatalf("Run returned after %s; the child was not stopped", took)
	}
	got := <-seen
	return got[0], got[1]
}

// Every child leads its own process group and the sequence addresses the group, on a deadline
// and on a plain cancellation alike: D-PROTO-8's ending reaches everything the work started on
// any cancellation.
func TestStopEveryCallLeadsItsOwnGroup(t *testing.T) {
	for _, tc := range []struct {
		name string
		ctx  func() (context.Context, context.CancelFunc)
	}{
		{"deadline", func() (context.Context, context.CancelFunc) {
			return context.WithTimeout(context.Background(), 300*time.Millisecond)
		}},
		{"cancellation", func() (context.Context, context.CancelFunc) {
			ctx, cancel := context.WithCancel(context.Background())
			time.AfterFunc(300*time.Millisecond, cancel)
			return ctx, cancel
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			sent := countGroupSignals(t)
			ctx, cancel := tc.ctx()
			defer cancel()
			_, s := boundShell(ctx, "exec sleep 30", time.Second)
			pid, pgid := runAndObserveGroup(t, s)
			if pgid != pid {
				t.Fatalf("the child's process group = %d, want its own pid %d", pgid, pid)
			}
			if len(sent()) == 0 {
				t.Fatal("the sequence sent no group signal")
			}
		})
	}
}

// A terminal that is not the caller's controlling terminal is not handed to the child: the child
// runs in its own group with that terminal as an ordinary stdin.
func TestStopDoesNotHandOverATerminalTheCallerDoesNotControl(t *testing.T) {
	_, replica := openPty(t)
	cmd := exec.CommandContext(context.Background(), "sh", "-c", "exit 0")
	cmd.Stdin = replica
	s := Bind(cmd, time.Second)
	if cmd.SysProcAttr.Foreground {
		t.Fatal("a terminal the caller does not control was handed to the child")
	}
	if err := s.Run(); err != nil {
		t.Fatalf("Run: %v", err)
	}
}

// A child whose stdin is the caller's controlling terminal, with the caller in the foreground,
// becomes the terminal's foreground group: it reads the terminal (a background group reading it
// would be stopped by SIGTTIN), and Wait hands the terminal back to the caller. The test runs a
// helper under script(1), which gives it a controlling terminal.
func TestStopHandsTheForegroundTerminalToTheChild(t *testing.T) {
	if os.Getenv("SPEC_PROC_FOREGROUND_HELPER") == "1" {
		cmd := exec.CommandContext(context.Background(), "sh", "-c", "read x; echo got=$x")
		cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
		if err := Bind(cmd, time.Second).Run(); err != nil {
			t.Fatalf("Run: %v", err)
		}
		fmt.Printf("terminal-given-back=%v\n", isForegroundTerminal(os.Stdin))
		return
	}
	if _, err := exec.LookPath("script"); err != nil {
		t.Skipf("script(1) unavailable: %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	helper := exec.CommandContext(ctx, "script", "-qec",
		os.Args[0]+" -test.run '^TestStopHandsTheForegroundTerminalToTheChild$' -test.v", "/dev/null")
	helper.Env = append(os.Environ(), "SPEC_PROC_FOREGROUND_HELPER=1")
	helper.Stdin = strings.NewReader("hello\n")
	out, err := helper.CombinedOutput()
	got := strings.ReplaceAll(string(out), "\r", "")
	if err != nil || !strings.Contains(got, "got=hello") || !strings.Contains(got, "terminal-given-back=true") {
		t.Fatalf("helper under a terminal: err=%v (ctx %v)\n%s", err, ctx.Err(), got)
	}
}

// The close ladder (ShutdownProcessGroup) keeps its order on the shared sequence: after the stdin
// stage, the group gets SIGTERM, then, after the grace, SIGKILL.
func TestShutdownProcessGroupSignalsTermThenKill(t *testing.T) {
	sent := countGroupSignals(t)
	cmd := exec.Command("sh", "-c", "trap '' TERM; echo ready; while :; do sleep 60; done")
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	stdin, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	ready := make([]byte, 6)
	if _, err := io.ReadFull(stdout, ready); err != nil || string(ready) != "ready\n" {
		t.Fatalf("child readiness = %q, %v", ready, err)
	}
	done := make(chan struct{})
	go func() { _ = cmd.Wait(); close(done) }()
	ShutdownProcessGroup(cmd, stdin, done)
	if got := sent(); len(got) != 2 || got[0] != syscall.SIGTERM || got[1] != syscall.SIGKILL {
		t.Fatalf("close ladder signals = %v, want [SIGTERM SIGKILL]", got)
	}
}

// openPty returns a pseudo-terminal pair; the replica side is a real terminal device that is not
// this process's controlling terminal.
func openPty(t *testing.T) (*os.File, *os.File) {
	t.Helper()
	master, err := os.OpenFile("/dev/ptmx", os.O_RDWR|unix.O_NOCTTY, 0)
	if err != nil {
		t.Skipf("no pseudo-terminal available: %v", err)
	}
	t.Cleanup(func() { _ = master.Close() })
	if err := unix.IoctlSetPointerInt(int(master.Fd()), unix.TIOCSPTLCK, 0); err != nil {
		t.Fatalf("unlock pty: %v", err)
	}
	n, err := unix.IoctlGetInt(int(master.Fd()), unix.TIOCGPTN)
	if err != nil {
		t.Fatalf("pty number: %v", err)
	}
	replica, err := os.OpenFile(fmt.Sprintf("/dev/pts/%d", n), os.O_RDWR|unix.O_NOCTTY, 0)
	if err != nil {
		t.Fatalf("open pty replica: %v", err)
	}
	t.Cleanup(func() { _ = replica.Close() })
	return master, replica
}

// A dead group member nobody has collected yet can no longer run, so the stop does not wait out
// the grace for it.
func TestStopDoesNotWaitForADeadUncollectedMember(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	grace := 10 * time.Second
	cmd := exec.CommandContext(ctx, "sleep", "100")
	s := Bind(cmd, grace)
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	member := exec.Command("true")
	member.SysProcAttr = &syscall.SysProcAttr{Setpgid: true, Pgid: cmd.Process.Pid}
	if err := member.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = member.Wait() }()
	if err := waitExitedUnreaped(member.Process.Pid); err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	cancel()
	_ = s.Wait()
	if took := time.Since(start); took >= grace {
		t.Fatalf("Wait returned after %s: it waited out the grace for a dead process", took)
	}
}
