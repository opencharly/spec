package proc

import (
	"bufio"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"github.com/opencharly/spec/internal/boundtest"
)

// A signal that was ignored when the process started, as nohup and a shell's background job set it,
// ends neither the process nor the command it waits for.
func TestSignalIgnoredAtTheStartStaysIgnored(t *testing.T) {
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	for sig, name := range map[syscall.Signal]string{syscall.SIGHUP: "HUP", syscall.SIGINT: "INT"} {
		t.Run(name, func(t *testing.T) {
			// sh sets the signal to ignored and then becomes the helper, which inherits that.
			owner := exec.Command("sh", "-c", `trap '' `+name+`; exec "$0" "$@"`, self, "-test.run=^TestSignalStopHelper$")
			temp := filepath.Join(t.TempDir(), "temp")
			owner.Env = append(os.Environ(), signalStopEnv+"=echo ready; sleep 2", signalStopEnv+"_TEMP="+temp)
			stdout, err := owner.StdoutPipe()
			if err != nil {
				t.Fatal(err)
			}
			if err := owner.Start(); err != nil {
				t.Fatal(err)
			}
			out := bufio.NewReader(stdout)
			if line, err := out.ReadString('\n'); err != nil || strings.TrimSpace(line) != "ready" {
				t.Fatalf("the helper is not ready: %q, %v", line, err)
			}
			if err := owner.Process.Signal(sig); err != nil {
				t.Fatal(err)
			}
			// The helper ends by itself once its command has; only one that the signal left hanging
			// reaches the limit.
			var rest []byte
			done := make(chan error, 1)
			go func() {
				var readErr error
				rest, readErr = io.ReadAll(out)
				done <- errors.Join(readErr, owner.Wait())
			}()
			select {
			case err := <-done:
				if err != nil {
					t.Fatalf("the helper did not go on: %v", err)
				}
			case <-boundtest.Limit(t):
				_ = owner.Process.Kill()
				t.Logf("after the kill: %v", <-done)
				t.Fatal("the helper did not go on: it hangs after the signal")
			}
			if !strings.Contains(string(rest), wentOn) {
				t.Fatalf("the command was not waited for to its end: %q", rest)
			}
		})
	}
}
