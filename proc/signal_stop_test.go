package proc

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/opencharly/spec/internal/boundtest"
)

// signalStopEnv holds the script the helper process runs.
const signalStopEnv = "SPEC_PROC_TEST_SIGNAL_STOP"

const wentOn = "went on after the command"

// TestSignalStopHelper is the process the signal ends: it runs one bound command and then says that
// it went on. TestSignalStopsRunningCommands starts it.
func TestSignalStopHelper(t *testing.T) {
	script := os.Getenv(signalStopEnv)
	if script == "" {
		t.Skip("run by TestSignalStopsRunningCommands")
	}
	InstallSignalHandler()
	RegisterTempCleanup(os.Getenv(signalStopEnv + "_TEMP"))
	cmd, s := boundShell(context.Background(), script, 300*time.Millisecond)
	cmd.Stdout = os.Stdout
	_ = s.Run()
	fmt.Println(wentOn)
}

// D-PROTO-8 names Ctrl-C: a signal that ends this process first runs the stop sequence of every
// command it waits for. Each is in a group of its own, so the signal itself reaches none of them.
func TestSignalStopsRunningCommands(t *testing.T) {
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	for name, script := range map[string]string{
		"a command that stops when asked":           `echo $$; exec sleep 300`,
		"a command and a grandchild that ignore it": `trap '' TERM; (while :; do sleep 1; done) & echo $$; while :; do sleep 1; done`,
	} {
		for _, sig := range []syscall.Signal{syscall.SIGINT, syscall.SIGTERM, syscall.SIGHUP} {
			t.Run(name+", "+sig.String(), func(t *testing.T) {
				temp := filepath.Join(t.TempDir(), "temp")
				if err := os.WriteFile(temp, nil, 0o600); err != nil {
					t.Fatal(err)
				}
				owner := exec.Command(self, "-test.run=^TestSignalStopHelper$")
				owner.Env = append(os.Environ(), signalStopEnv+"="+script, signalStopEnv+"_TEMP="+temp)
				stdout, err := owner.StdoutPipe()
				if err != nil {
					t.Fatal(err)
				}
				if err := owner.Start(); err != nil {
					t.Fatal(err)
				}
				out := bufio.NewReader(stdout)
				line, err := out.ReadString('\n')
				if err != nil {
					t.Fatal(err)
				}
				group, err := strconv.Atoi(strings.TrimSpace(line))
				if err != nil {
					t.Fatal(err)
				}
				defer func() {
					if t.Failed() { // a member is left, so the id is still this group's
						_ = syscall.Kill(-group, syscall.SIGKILL)
						_ = owner.Process.Kill()
					}
				}()

				if err := owner.Process.Signal(sig); err != nil {
					t.Fatal(err)
				}
				state, err := owner.Process.Wait()
				if err != nil {
					t.Fatal(err)
				}
				if ws := state.Sys().(syscall.WaitStatus); !ws.Signaled() || ws.Signal() != sig {
					t.Errorf("the process ended with %v, want signal %v", state, sig)
				}
				// SIGKILL is sent before the process ends; a killed process ends when it is next scheduled.
				boundtest.Until(t, "a process of the command outlived the signal", func() bool {
					return syscall.Kill(-group, 0) != nil
				})
				if rest, _ := out.ReadString('\n'); strings.Contains(rest, wentOn) {
					t.Error("the process went on with its work after the signal")
				}
				if _, err := os.Stat(temp); err == nil {
					t.Error("a registered temporary file is left")
				}
			})
		}
	}
}

// A signal can arrive after a command has started and before its caller waits for it. The command
// is stopped all the same, and the process does not end before it has.
func TestSignalStopsACommandNobodyWaitsForYet(t *testing.T) {
	orig := running
	running = newCommands()
	t.Cleanup(func() { running = orig })

	_, s := boundShell(context.Background(), "exec sleep 300", time.Second)
	if err := s.Start(); err != nil {
		t.Fatal(err)
	}
	pid := s.cmd.Process.Pid
	exited, stopped := make(chan error, 1), make(chan struct{})
	go func() { exited <- waitExitedUnreaped(pid) }()
	go func() { running.stopAll(); close(stopped) }()

	select {
	case <-stopped:
		_ = syscall.Kill(-pid, syscall.SIGKILL)
		t.Fatal("the process would have ended while the command ran")
	case err := <-exited:
		if err != nil {
			t.Fatal(err)
		}
	}
	if err := s.Wait(); err == nil {
		t.Error("the command ended by itself, want it stopped")
	}
	<-stopped
}

// A command that no signal of this process reaches is ended first. Whoever does that starts commands for it, and the ones
// that reach it run until then.
func TestSignalEndsTheCallsFirst(t *testing.T) {
	orig := running
	running = newCommands()
	t.Cleanup(func() { running = orig })

	over, done := UntilSignal(t.Context())
	done()
	done()
	if over.Err() == nil {
		t.Error("a call that is done has a context that goes on")
	}
	call, done := UntilSignal(t.Context())
	if within, ended := UntilSignal(call); within != call {
		t.Error("a call within another one is one of its own")
	} else {
		ended()
	}
	_, reaches := boundShell(context.Background(), "exec sleep 300", time.Hour)
	if err := reaches.Start(); err != nil {
		t.Fatal(err)
	}
	stopped := make(chan struct{})
	go func() { running.stopAll(); close(stopped) }()
	<-call.Done()
	if !errors.Is(context.Cause(call), errSignal) || t.Context().Err() != nil {
		t.Errorf("the call ended with %v", context.Cause(call))
	}
	_, ends := boundShell(context.Background(), "exit 0", time.Hour)
	if err := ends.Run(); err != nil {
		t.Errorf("no command can be started to end the call: %v", err)
	}
	if err := syscall.Kill(reaches.cmd.Process.Pid, 0); err != nil || reaches.timer != nil {
		t.Errorf("the command that reaches the call was stopped before the call was done: %v", err)
	}
	after := make(chan string, 2)
	go func() { done(); after <- "the caller went on after its call" }()
	if err := reaches.Wait(); err == nil {
		t.Error("the command ended by itself, want it stopped")
	}
	<-stopped
	go func() { UntilSignal(t.Context()); after <- "a call began while the process ends" }()
	select {
	case wrong := <-after:
		t.Error(wrong)
	case <-time.After(50 * time.Millisecond):
	}
}
