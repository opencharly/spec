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

	"github.com/opencharly/spec/internal/boundtest"
	"golang.org/x/sys/unix"
)

// boundShell runs script under sh with the stop sequence bound to ctx.
func boundShell(ctx context.Context, script string, grace time.Duration) (*exec.Cmd, *Stop) {
	cmd := exec.CommandContext(ctx, "sh", "-c", script)
	return cmd, Bind(cmd, grace)
}

// D-PROTO-8: a child with a deadline is ended at that deadline — its whole process group, so a
// grandchild cannot keep the caller waiting. The grandchild ignores SIGTERM and holds none of the
// child's streams, so the child exits at once and only the SIGKILL at the end of the grace ends
// the grandchild. Neither ends by itself, so a return of Run and an empty group are the sequence's
// work, however slow the host is.
func TestStopEndsTheGroupAtTheDeadline(t *testing.T) {
	ready := filepath.Join(t.TempDir(), "grandchild-ready")
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	cmd, s := boundShell(ctx, fmt.Sprintf("(trap '' TERM; touch %q; while :; do sleep 1; done) >/dev/null 2>&1 & while :; do sleep 1; done", ready), time.Second)
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	group := cmd.Process.Pid
	defer func() {
		if t.Failed() { // a member is left, so the id is still this group's
			_ = syscall.Kill(-group, syscall.SIGKILL)
		}
	}()
	boundtest.Until(t, "the grandchild never started", func() bool {
		_, err := os.Stat(ready)
		return err == nil
	})

	cancel()
	_ = s.Wait()
	// SIGKILL is sent before Wait returns; a killed process ends when it is next scheduled.
	boundtest.Until(t, "a grandchild outlived the deadline and the grace", func() bool { return !groupHasOtherMembers(group) })
}

// D-PROTO-8, sudo's shape: the child relays SIGTERM to a command it runs in a session of its own.
// The sequence asks the child to stop before it ends it, so the relayed SIGTERM stops the command
// and the sequence sends no SIGKILL. An immediate SIGKILL would end the relay before it relayed
// anything, and the command would hold the output pipes.
func TestStopAsksAnEscapedCommandToStop(t *testing.T) {
	sent := countGroupSignals(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	cmd, s := boundShell(ctx, `setsid sh -c 'trap "kill \$s; touch command-stopped; exit 0" TERM; sleep 30 & s=$!; touch command-ready; wait' &
kid=$!
trap 'kill -TERM $kid; wait $kid; exit 143' TERM
touch relay-ready
wait $kid`, time.Minute)
	made := startIn(t, cmd)
	boundtest.Until(t, "the relay and its command never started", func() bool { return made("command-ready") && made("relay-ready") })

	cancel()
	_ = s.Wait()
	if got := sent(); len(got) != 1 || got[0] != syscall.SIGTERM {
		t.Fatalf("signals sent = %v, want one SIGTERM", got)
	}
	if !made("command-stopped") {
		t.Fatal("the escaped command was never asked to stop")
	}
}

// startIn starts cmd in a directory of its own, with its output on a pipe, and returns a function
// that reports whether the script has made the named file there.
func startIn(t *testing.T, cmd *exec.Cmd) func(name string) bool {
	t.Helper()
	cmd.Dir = t.TempDir()
	cmd.Stdout = new(strings.Builder)
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	return func(name string) bool {
		_, err := os.Stat(filepath.Join(cmd.Dir, name))
		return err == nil
	}
}

// D-PROTO-8: nothing the work leaves behind holds the caller past the deadline plus the grace.
// The escaped command ignores SIGTERM and holds the output pipe for its whole life; Wait still
// returns once the grace has passed, because the pipes are closed then.
func TestStopReturnsByTheDeadlinePlusTheGrace(t *testing.T) {
	const grace, life = time.Second, 30 * time.Second
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	cmd, s := boundShell(ctx, fmt.Sprintf(`setsid sh -c "trap '' TERM; touch command-ready; sleep %.0f" & sleep %[1]f`, life.Seconds()), grace)
	started := time.Now()
	made := startIn(t, cmd)
	boundtest.Until(t, "the escaped command never started", func() bool { return made("command-ready") })

	cancelled := time.Now()
	cancel()
	_ = s.Wait()
	if took := time.Since(cancelled); took < grace {
		t.Fatalf("Wait returned %s after the cancellation, before the %s grace", took, grace)
	}
	if took := time.Since(started); took >= life {
		t.Fatalf("Wait returned %s after the start: it waited for the escaped command, which lives %s", took, life)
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

// What OnStart registers runs once, when the child has started or could not, and not at its end.
func TestStopOnStart(t *testing.T) {
	for name, starts := range map[string]bool{"sleep": true, "/no/such/program": false} {
		began := make(chan struct{})
		s := Bind(exec.CommandContext(t.Context(), name, boundtest.LongSleep(t, 60)[len("sleep "):]), time.Second)
		s.OnStart(func() { close(began) })
		if err := s.Start(); (err == nil) != starts {
			t.Fatalf("%s: %v", name, err)
		}
		<-began
		if starts {
			s.stop()
			_ = s.Wait()
		}
	}
}

// OnStop runs when the context ends, before any signal, with the child's pid — while the child
// is still exactly as the bound found it.
func TestStopOnStopSeesTheLiveChild(t *testing.T) {
	// The context ends only once the child runs: a deadline that also covers the start can pass before it.
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	_, s := boundShell(ctx, "exec sleep 30", time.Second)
	var alive bool
	var seen int
	s.OnStop(func(pid int) { seen, alive = pid, syscall.Kill(pid, 0) == nil })
	if err := s.Start(); err != nil {
		t.Fatalf("start child: %v", err)
	}
	cancel()
	_ = s.Wait()
	if seen == 0 || !alive {
		t.Fatalf("OnStop saw pid %d alive=%v, want the running child", seen, alive)
	}
}

// A child that ended by itself was not ended by its context, and a signal to this process has nothing
// to stop.
func TestAChildThatHasEndedIsNotStopped(t *testing.T) {
	cmd, s := boundShell(t.Context(), "exit 0", time.Second)
	stopped := false
	s.OnStop(func(int) { stopped = true })
	if err := s.Run(); err != nil {
		t.Fatal(err)
	}
	if err := cmd.Cancel(); !errors.Is(err, os.ErrProcessDone) || stopped {
		t.Errorf("the context ends after the child: %v, it was stopped: %t", err, stopped)
	}
	said, err := os.Create(filepath.Join(t.TempDir(), "stderr"))
	if err != nil {
		t.Fatal(err)
	}
	stderr := os.Stderr
	os.Stderr = said
	s.stop()
	os.Stderr = stderr
	if size, err := said.Seek(0, io.SeekCurrent); size != 0 || err != nil || stopped {
		t.Errorf("a signal after the child ended says %d bytes, %v, and stops it: %t", size, err, stopped)
	}
}

// A child whose context has ended is asked to stop once, also when a signal to this process comes then. It says nothing
// when nobody is left to ask, and why when it cannot ask.
func TestAChildIsAskedToStopOnce(t *testing.T) {
	for refused, says := range map[error]string{nil: "", syscall.ESRCH: "", syscall.EPERM: "operation not permitted\n"} {
		t.Run(fmt.Sprint(refused), func(t *testing.T) {
			_, s := boundShell(t.Context(), "exec sleep 30", time.Hour)
			if err := s.Start(); err != nil {
				t.Fatal(err)
			}
			signals := countGroupSignals(t)
			stopped := 0
			s.OnStop(func(int) { stopped++ })
			ask := killGroup
			killGroup = func(pgid int, sig syscall.Signal) error { return errors.Join(ask(pgid, sig), refused) }
			said, err := os.Create(filepath.Join(t.TempDir(), "stderr"))
			if err != nil {
				t.Fatal(err)
			}
			stderr := os.Stderr
			os.Stderr = said
			s.stop()
			s.stop()
			os.Stderr = stderr
			_ = s.Wait()
			if got := signals(); stopped != 1 || len(got) != 1 {
				t.Errorf("it was asked %d times, with %v", stopped, got)
			}
			if text, err := os.ReadFile(said.Name()); err != nil || !strings.HasSuffix(string(text), says) || (len(text) == 0) != (says == "") {
				t.Errorf("it says %q, %v", text, err)
			}
		})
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
	_ = s.Run()
	// How the child ended says whether it was stopped; how long that took says how busy the host is.
	if ws := s.cmd.ProcessState.Sys().(syscall.WaitStatus); !ws.Signaled() || ws.Signal() != syscall.SIGTERM {
		t.Fatalf("the child ended with %v, want it stopped by %v", s.cmd.ProcessState, syscall.SIGTERM)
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
	replica := openPty(t)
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
		fmt.Printf("terminal-given-back=%v\n", IsForegroundTerminal(os.Stdin))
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

// A terminal has a foreground and a background only for a process that it controls. The helper is
// the leader of a session of its own whose controlling terminal is its stdin. What it starts in one more session has
// that terminal open, and is not controlled by it.
func TestWhoHasTheTerminal(t *testing.T) {
	who := func(f *os.File) string {
		return fmt.Sprintf("foreground=%v background=%v", IsForegroundTerminal(f), IsBackgroundTerminal(f))
	}
	helper := func(role string, stdin *os.File, how syscall.SysProcAttr) (string, error) {
		cmd := exec.CommandContext(t.Context(), os.Args[0], "-test.run", "^TestWhoHasTheTerminal$")
		cmd.Env, cmd.Stdin, cmd.SysProcAttr = append(os.Environ(), "SPEC_PROC_TERMINAL_HELPER="+role), stdin, &how
		out, err := cmd.CombinedOutput()
		return string(out), err
	}
	switch os.Getenv("SPEC_PROC_TERMINAL_HELPER") {
	case "another session":
		fmt.Println("in a session of its own:", who(os.Stdin))
		return
	case "leader":
		fmt.Println("at first:", who(os.Stdin))
		out, err := helper("another session", os.Stdin, syscall.SysProcAttr{Setsid: true}) // as under setsid(1) and su -c
		if err != nil {
			t.Fatal(err)
		}
		fmt.Print(out)
		other := exec.CommandContext(t.Context(), "sleep", "60")
		other.SysProcAttr = &syscall.SysProcAttr{Setpgid: true, Foreground: true, Ctty: 0}
		if err := other.Start(); err != nil {
			t.Fatal(err)
		}
		fmt.Println("after another took it:", who(os.Stdin))
		_ = other.Process.Kill()
		_ = other.Wait()
		return
	}
	replica := openPty(t)
	const neither = "foreground=false background=false"
	if got := who(replica); got != neither {
		t.Errorf("a terminal that does not control this process: %s", got)
	}
	file, err := os.Open(os.Args[0])
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = file.Close() }()
	if got := who(file); got != neither {
		t.Errorf("a file: %s", got)
	}
	out, err := helper("leader", replica, syscall.SysProcAttr{Setsid: true, Setctty: true})
	for _, says := range []string{"at first: foreground=true background=false\n", "in a session of its own: " + neither + "\n", "after another took it: foreground=false background=true\n"} {
		if err != nil || !strings.Contains(out, says) {
			t.Errorf("a terminal that controls a process: %v, want %q in\n%s", err, says, out)
		}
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

// openPty is the replica side of a pseudo-terminal: a real terminal device that is not
// this process's controlling terminal.
func openPty(t *testing.T) *os.File {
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
	return replica
}

// A dead group member nobody has collected yet can no longer run, so the stop does not wait out
// the grace for it.
func TestStopDoesNotWaitForADeadUncollectedMember(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	grace := 5 * time.Minute
	cmd := exec.CommandContext(ctx, "sleep", "1000")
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
