package proc

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"
)

// commandRunning reports whether a process whose command line equals cmdline is running.
func commandRunning(t *testing.T, cmdline string) bool {
	t.Helper()
	paths, err := filepath.Glob("/proc/[0-9]*/cmdline")
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range paths {
		raw, err := os.ReadFile(p)
		if err != nil {
			continue
		}
		if strings.TrimRight(strings.ReplaceAll(string(raw), "\x00", " "), " ") == cmdline {
			return true
		}
	}
	return false
}

// longSleep is a command that outlives any wait of a test, so only the stop sequence ends it in time.
// Its command line is that of no other run of these tests on the host. A failed test ends it with
// sudo's words before the kill.
func longSleep(t *testing.T, seconds int, sudo ...string) string {
	t.Helper()
	command := fmt.Sprintf("sleep %d.%07d", seconds, os.Getpid())
	t.Cleanup(func() {
		if t.Failed() {
			argv := slices.Concat(sudo, []string{"pkill", "-KILL", "-x", "-f", command})
			if err := exec.Command(argv[0], argv[1:]...).Run(); err != nil {
				t.Logf("%s: %v", argv, err)
			}
		}
	})
	return command
}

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
	background := longSleep(t, 7200)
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
	case <-time.After(5 * time.Second):
		t.Fatal("the relay shell did not stop on SIGTERM")
	}
	// The signalled process may end a moment after the shell.
	until(t, "a process the script backgrounded outlived the relay shell's SIGTERM", func() bool { return !commandRunning(t, background) })
}

// Live, through sudo: a root script bound by the stop sequence leaves no root descendant at the
// deadline. It runs only where `sudo -n` works without a password, and skips visibly otherwise.
func TestSudoScriptLeavesNoRootDescendantAtTheDeadline(t *testing.T) {
	if err := exec.Command("sudo", "-n", "true").Run(); err != nil {
		t.Skipf("sudo -n is unavailable on this host (%v): the live sudo leg is not exercised", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	background := longSleep(t, 7201, "sudo", "-n")
	argv := SudoScript([]string{"sudo", "-n"}, "sh", background+" & echo started; sleep 300")
	cmd := exec.CommandContext(ctx, argv[0], argv[1:]...)
	start := time.Now()
	_ = Bind(cmd, 2*time.Second).Run()
	if took := time.Since(start); took > 10*time.Second {
		t.Fatalf("the bound sudo script returned after %s", took)
	}
	until(t, "a root descendant of the sudo script outlived the deadline", func() bool { return !commandRunning(t, background) })
}

// SudoScriptLine is the same argv as one shell line.
func TestSudoScriptLineRunsTheSameCommand(t *testing.T) {
	out, err := exec.Command("sh", "-c", SudoScriptLine(nil, "sh", `printf '%s' "it's quoted"`)).Output()
	if err != nil || string(out) != "it's quoted" {
		t.Fatalf("output = %q, %v; want the script's own output", out, err)
	}
}
