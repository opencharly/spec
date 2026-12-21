package exec

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/opencharly/spec/spec"
)

func currentUser(t *testing.T) string {
	t.Helper()
	me, err := user.Current()
	if err != nil {
		t.Fatal(err)
	}
	return me.Username
}

// needsUser skips where this session cannot become name without a password.
func needsUser(t *testing.T, name string) {
	t.Helper()
	if currentUser(t) == name {
		t.Skipf("the session already is %s", name)
	}
	if err := exec.Command("sudo", "-n", "-u", name, "true").Run(); err != nil {
		t.Skipf("sudo -n -u %s is unavailable on this host: %v", name, err)
	}
}

// A command runs as the user it names, and its output, error output and status come back.
func TestRunCaptureAsRunsAsTheNamedUser(t *testing.T) {
	me := currentUser(t)
	for _, name := range []string{"", me, "root", "nobody"} {
		t.Run("name="+name, func(t *testing.T) {
			want := name
			if name == "" {
				want = me
			}
			if want != me {
				needsUser(t, name)
			}
			out, errs, exit, err := RunCaptureAs(t.Context(), ShellExecutor{}, "id -un; echo problem >&2; exit 7", spec.Name(name))
			if err != nil || strings.TrimSpace(out) != want || strings.TrimSpace(errs) != "problem" || exit != 7 {
				t.Errorf("stdout %q, stderr %q, exit %d, %v; want %s, problem, 7", out, errs, exit, err, want)
			}
		})
	}
}

// A command of another user that outlives its deadline ends with everything it started.
func TestRunCaptureAsEndsAnotherUsersProcessesAtTheDeadline(t *testing.T) {
	for _, name := range []string{"root", "nobody"} {
		t.Run(name, func(t *testing.T) {
			needsUser(t, name)
			// The process id makes the command line this run's own.
			child := fmt.Sprintf("sleep 60.%d", os.Getpid())
			ctx, cancel := context.WithTimeout(t.Context(), time.Second)
			defer cancel()
			start := time.Now()
			_, _, _, _ = RunCaptureAs(ctx, ShellExecutor{}, child+" & echo started; sleep 300", spec.Name(name))
			if took := time.Since(start); took > 15*time.Second {
				t.Errorf("the command returned after %s", took)
			}
			if running(t, child) {
				t.Error("a process it started is still running")
			}
		})
	}
}

func running(t *testing.T, cmdline string) bool {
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

// recordingShell is the host below a container: it keeps the command line it is handed.
type recordingShell struct {
	ShellExecutor
	script string
}

func (r *recordingShell) RunCapture(_ context.Context, script string) (string, string, int, error) {
	r.script = script
	return "", "", 0, nil
}

// In a container the engine changes the user; the image's sudo is not asked.
func TestRunCaptureAsInAContainerAsksTheEngine(t *testing.T) {
	host := &recordingShell{}
	venue := &NestedExecutor{Parent: host, Jump: NestedJump{Kind: JumpContainerExec, Target: "web", User: "1000:1000", Home: "/home/user"}}
	if _, _, _, err := RunCaptureAs(t.Context(), venue, "id -un", "postgres"); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(host.script, "podman exec -i --user 'postgres' ") || strings.Contains(host.script, "sudo") || strings.Contains(host.script, "HOME=") {
		t.Errorf("the host was handed %q", host.script)
	}
	if venue.Jump.User != "1000:1000" || venue.Jump.Home != "/home/user" {
		t.Errorf("the venue itself changed: %+v", venue.Jump)
	}
	if _, _, _, err := RunCaptureAs(t.Context(), venue, "id -un", ""); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(host.script, "--user '1000:1000'") {
		t.Errorf("without a name the container's own user is lost: %q", host.script)
	}
}
