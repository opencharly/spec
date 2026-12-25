package exec

import (
	"bufio"
	"context"
	"io"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"syscall"
	"testing"

	"github.com/opencharly/spec/internal/boundtest"
	"github.com/opencharly/spec/proc"
	"github.com/opencharly/spec/spec"
)

const processSignalEnv = "SPEC_EXEC_TEST_PROCESS_SIGNAL"

// TestStartProcessSignalHelper is the process the signal ends: it starts one long-lived process
// through the executor. With "hook" it also closes that process in a shutdown hook, as charly does
// with its plugins. TestSignalStopsAStartedProcess runs it.
func TestStartProcessSignalHelper(t *testing.T) {
	if os.Getenv(processSignalEnv) == "" {
		t.Skip("run by TestSignalStopsAStartedProcess")
	}
	proc.InstallSignalHandler()
	p, err := ShellExecutor{}.StartProcess(context.Background(), spec.ProcessLaunch{Argv: []string{"sh", "-c", "echo $$; exec sleep 300"}})
	if err != nil {
		t.Fatal(err)
	}
	if os.Getenv(processSignalEnv) == "hook" {
		proc.RegisterShutdownHook(func() { _ = p.Close() })
	}
	_, _ = io.Copy(os.Stdout, p.Stdout())
	select {} // only the signal ends this process
}

// D-PROTO-8: a signal that ends charly stops a process an executor started. A hook that closes the
// same process does not keep charly from ending.
func TestSignalStopsAStartedProcess(t *testing.T) {
	for _, mode := range []string{"no hook", "hook"} {
		t.Run(mode, func(t *testing.T) { signalOwnerOfStartedProcess(t, mode) })
	}
}

func signalOwnerOfStartedProcess(t *testing.T, mode string) {
	t.Helper()
	owner := exec.Command(os.Args[0], "-test.run=^TestStartProcessSignalHelper$")
	owner.Env = append(os.Environ(), processSignalEnv+"="+mode)
	stdout, err := owner.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := owner.Start(); err != nil {
		t.Fatal(err)
	}
	line, err := bufio.NewReader(stdout).ReadString('\n')
	if err != nil {
		t.Fatal(err)
	}
	pid, err := strconv.Atoi(strings.TrimSpace(line))
	if err != nil {
		t.Fatal(err)
	}
	if err := owner.Process.Signal(syscall.SIGTERM); err != nil {
		t.Fatal(err)
	}

	ended := make(chan *os.ProcessState, 1)
	go func() { state, _ := owner.Process.Wait(); ended <- state }()
	select {
	case state := <-ended:
		if ws := state.Sys().(syscall.WaitStatus); !ws.Signaled() || ws.Signal() != syscall.SIGTERM {
			t.Errorf("the owner ended with %v, want signal %v", state, syscall.SIGTERM)
		}
	case <-boundtest.Limit(t):
		_ = owner.Process.Kill()
		_ = syscall.Kill(-pid, syscall.SIGKILL)
		t.Fatal("the signal did not end the owner")
	}
	if syscall.Kill(-pid, 0) == nil {
		_ = syscall.Kill(-pid, syscall.SIGKILL)
		t.Fatal("the started process outlived the signal")
	}
}
