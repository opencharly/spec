package exec

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/opencharly/spec/internal/boundtest"
	"github.com/opencharly/spec/proc"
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
func TestRunAsRunsAsTheNamedUser(t *testing.T) {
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
			out, errs, exit, err := captureAs(t.Context(), ShellExecutor{}, "id -un; echo problem >&2; exit 7", spec.Account(name), nil)
			if err != nil || strings.TrimSpace(out) != want || strings.TrimSpace(errs) != "problem" || exit != 7 {
				t.Errorf("stdout %q, stderr %q, exit %d, %v; want %s, problem, 7", out, errs, exit, err, want)
			}
			if o, e, x, err := RunCaptureAs(t.Context(), ShellExecutor{}, "id -un; echo problem >&2; exit 7", spec.Account(name)); err != nil || o != out || e != errs || x != exit {
				t.Errorf("RunCaptureAs: stdout %q, stderr %q, exit %d, %v", o, e, x, err)
			}
		})
	}
}

// A command has the variables of its venue, also as another user and beside a file of env.d that sets one of them. Their
// values stand in no command line.
func TestTheVariablesOfAVenueStandInNoCommandLine(t *testing.T) {
	home := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", home)
	dir := filepath.Join(home, "charly", "env.d")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "candy.env"), []byte("export TOKEN=of-the-file\nexport CANDY=yes\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	const token = "it's a \"secret\" $HOME\nof two lines"
	venue := ShellExecutor{MachineVenue: true, Env: map[string]string{"TOKEN": token, "LANE_ITEM": "one"}}
	me := currentUser(t)
	for _, name := range []string{"", me, "root", "nobody"} {
		t.Run("name="+name, func(t *testing.T) {
			if name != "" && name != me {
				needsUser(t, name)
			}
			out, errs, _, err := captureAs(t.Context(), venue, `printf %s "$TOKEN|$LANE_ITEM|$charly_env_TOKEN"; cat /proc/[0-9]*/cmdline 2>/dev/null | tr '\0' ' ' | grep -c 'of two line[s]' >&2`, spec.Account(name), nil)
			if err != nil || out != token+"|one|" || strings.TrimSpace(errs) != "0" {
				t.Errorf("the command has %q, and %s command lines have the value; %v", out, strings.TrimSpace(errs), err)
			}
		})
	}
	if out, _, _, err := venue.RunCapture(t.Context(), `printf %s "$CANDY"`); err != nil || out != "yes" {
		t.Errorf("the file of env.d gives %q, %v", out, err)
	}
}

// A command of another user that outlives its deadline ends with everything it started.
func TestRunAsEndsAnotherUsersProcessesAtTheDeadline(t *testing.T) {
	for _, c := range []struct {
		name  string
		input io.Reader
	}{{"root", nil}, {"nobody", nil}, {"nobody", strings.NewReader("an input")}} {
		t.Run(fmt.Sprintf("%s, input %t", c.name, c.input != nil), func(t *testing.T) {
			needsUser(t, c.name)
			const life = 5 * time.Minute // of the command: a call that returns earlier did not wait for it
			child := boundtest.LongSleep(t, 7202, "sudo", "-n")
			ctx, cancel := context.WithTimeout(t.Context(), time.Second)
			defer cancel()
			start := time.Now()
			_, _ = RunAs(ctx, ShellExecutor{}, fmt.Sprintf("%s & echo started; sleep %.0f", child, life.Seconds()), spec.Account(c.name), spec.Stdio{In: c.input})
			if took := time.Since(start); took >= life {
				t.Errorf("the command returned after %s: it ran to its end", took)
			}
			// SIGKILL is sent before the call returns; a killed process ends when it is next scheduled.
			boundtest.Until(t, "a process it started is still running", func() bool { return !boundtest.CommandRunning(t, child) })
		})
	}
}

// recordingShell is the host below a container: it keeps the command line it is handed.
type recordingShell struct {
	ShellExecutor
	script string
}

func (r *recordingShell) RunWith(_ context.Context, script string, _ spec.Stdio) (int, error) {
	r.script = script
	return 0, nil
}

// TestSudoIsAskedForWhatTheCommandHas: the input when there is one, and the variables of the venue when it has some.
func TestSudoIsAskedForWhatTheCommandHas(t *testing.T) {
	host := &recordingShell{}
	const itsInput = "exec 3<&0"
	for _, input := range []io.Reader{nil, strings.NewReader("")} {
		if _, err := RunAs(t.Context(), host, "true", "someone", spec.Stdio{In: input}); err != nil {
			t.Fatal(err)
		}
		if strings.Contains(host.script, itsInput) != (input != nil) {
			t.Errorf("with input: %t: %s", input != nil, host.script)
		}
	}
	for _, env := range []map[string]string{nil, {"TOKEN": "secret"}} {
		if _, line := asUser(ShellExecutor{Env: env}, "true", "someone", proc.SudoScriptLine); strings.Contains(line, "--preserve-env=TOKEN") != (env != nil) || strings.Contains(line, "--preserve-env") != (env != nil) {
			t.Errorf("with the variables %v: %s", env, line)
		}
	}
}

// In a container the engine changes the user; the image's sudo is not asked.
func TestRunAsInAContainerAsksTheEngine(t *testing.T) {
	host := &recordingShell{}
	venue := &NestedExecutor{Parent: host, Jump: NestedJump{Kind: JumpContainerExec, Target: "web", User: "1000:1000", Home: "/home/user"}}
	if _, _, _, err := captureAs(t.Context(), venue, "id -un", "postgres", nil); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(host.script, "podman exec -i --user 'postgres' ") || strings.Contains(host.script, "sudo") || strings.Contains(host.script, "HOME=") {
		t.Errorf("the host was handed %q", host.script)
	}
	if venue.Jump.User != "1000:1000" || venue.Jump.Home != "/home/user" {
		t.Errorf("the venue itself changed: %+v", venue.Jump)
	}
	if _, _, _, err := captureAs(t.Context(), venue, "id -un", "", nil); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(host.script, "--user '1000:1000'") {
		t.Errorf("without a name the container's own user is lost: %q", host.script)
	}
}
