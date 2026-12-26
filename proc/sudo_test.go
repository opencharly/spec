package proc

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"syscall"
	"testing"
	"time"

	"github.com/opencharly/spec/internal/boundtest"
)

// The relay hands the script's exit status back as its own.
func TestSudoScriptKeepsTheScriptsExitStatus(t *testing.T) {
	argv := SudoScript(nil, "sh", "echo out; exit 7")
	out, err := exec.Command(argv[0], argv[1:]...).Output()
	var ee *exec.ExitError
	if !errors.As(err, &ee) || ee.ExitCode() != 7 {
		t.Fatalf("exit = %v, want status 7", err)
	}
	if string(out) != "out\n" {
		t.Fatalf("output = %q, want the script's own", out)
	}
}

// What sudo does with the stop sequence's SIGTERM: it relays it to the one command it runs, the
// relay shell. The relay then ends its whole process group, so a process the script backgrounded
// goes too. Run here without sudo: the SIGTERM goes to the relay shell alone, as sudo sends it.
func TestSudoScriptEndsTheScriptsGroupWhenItsShellIsStopped(t *testing.T) {
	background := boundtest.LongSleep(t, 7200)
	argv := SudoScript(nil, "sh", background+" & echo started; sleep 300")
	cmd := exec.Command(argv[0], argv[1:]...)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	buf := make([]byte, len("started\n"))
	if _, err := stdout.Read(buf); err != nil {
		t.Fatal(err)
	}
	if err := cmd.Process.Signal(syscall.SIGTERM); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	select {
	case err := <-done:
		// The relay shell stops on the signal: Wait reports its signalled exit, or nil when the
		// shell traps TERM and exits cleanly. Any other error is a failure to wait at all.
		var exitErr *exec.ExitError
		if err != nil && !errors.As(err, &exitErr) {
			t.Fatalf("waiting for the relay shell: %v", err)
		}
	case <-boundtest.Limit(t):
		t.Fatal("the relay shell did not stop on SIGTERM")
	}
	// The signalled process may end a moment after the shell.
	boundtest.Until(t, "a process the script backgrounded outlived the relay shell's SIGTERM", func() bool { return !boundtest.CommandRunning(t, background) })
}

// Live, through sudo: a root script bound by the stop sequence leaves no root descendant at the
// deadline. It runs only where `sudo -n` works without a password, and skips visibly otherwise.
func TestSudoScriptLeavesNoRootDescendantAtTheDeadline(t *testing.T) {
	if err := exec.Command("sudo", "-n", "true").Run(); err != nil {
		t.Skipf("sudo -n is unavailable on this host (%v): the live sudo leg is not exercised", err)
	}
	const life = 5 * time.Minute // of the script: a call that returns earlier did not wait for it
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	background := boundtest.LongSleep(t, 7201, "sudo", "-n")
	argv := SudoScript([]string{"sudo", "-n"}, "sh", fmt.Sprintf("%s & echo started; sleep %.0f", background, life.Seconds()))
	cmd := exec.CommandContext(ctx, argv[0], argv[1:]...)
	start := time.Now()
	_ = Bind(cmd, 2*time.Second).Run()
	if took := time.Since(start); took >= life {
		t.Fatalf("the bound sudo script returned after %s: it ran to its end", took)
	}
	boundtest.Until(t, "a root descendant of the sudo script outlived the deadline", func() bool { return !boundtest.CommandRunning(t, background) })
}

// SudoScriptLine is the same argv as one shell line.
func TestSudoScriptLineRunsTheSameCommand(t *testing.T) {
	out, err := exec.Command("sh", "-c", SudoScriptLine(nil, "sh", `printf '%s' "it's quoted"`)).Output()
	if err != nil || string(out) != "it's quoted" {
		t.Fatalf("output = %q, %v; want the script's own output", out, err)
	}
}
