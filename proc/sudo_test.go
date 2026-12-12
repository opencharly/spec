package proc

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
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
	argv := SudoScript(nil, "sh", "sleep 48 & echo started; sleep 300")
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
	if commandRunning(t, "sleep 48") {
		t.Fatal("a process the script backgrounded outlived the relay shell's SIGTERM")
	}
}

// Live, through sudo: a root script bound by the stop sequence leaves no root descendant at the
// deadline. It runs only where `sudo -n` works without a password, and skips visibly otherwise.
func TestSudoScriptLeavesNoRootDescendantAtTheDeadline(t *testing.T) {
	if err := exec.Command("sudo", "-n", "true").Run(); err != nil {
		t.Skipf("sudo -n is unavailable on this host (%v): the live sudo leg is not exercised", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	argv := SudoScript([]string{"sudo", "-n"}, "sh", "sleep 49 & echo started; sleep 300")
	cmd := exec.CommandContext(ctx, argv[0], argv[1:]...)
	start := time.Now()
	_ = Bind(cmd, 2*time.Second).Run()
	if took := time.Since(start); took > 10*time.Second {
		t.Fatalf("the bound sudo script returned after %s", took)
	}
	if commandRunning(t, "sleep 49") {
		t.Fatal("a root descendant of the sudo script outlived the deadline")
	}
}

// SudoScriptLine is the same argv as one shell line.
func TestSudoScriptLineRunsTheSameCommand(t *testing.T) {
	out, err := exec.Command("sh", "-c", SudoScriptLine(nil, "sh", `printf '%s' "it's quoted"`)).Output()
	if err != nil || string(out) != "it's quoted" {
		t.Fatalf("output = %q, %v; want the script's own output", out, err)
	}
}
