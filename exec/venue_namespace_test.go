package exec

import (
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"github.com/opencharly/spec/climodel"
	"github.com/opencharly/spec/internal/boundtest"
	"github.com/opencharly/spec/spec"
)

// anEngine puts a program of this name first on the PATH, and gives the file where it writes the first arguments of each call.
func anEngine(t *testing.T, name, does string) string {
	t.Helper()
	dir := t.TempDir()
	asked := filepath.Join(dir, "asked")
	if err := os.WriteFile(filepath.Join(dir, name), []byte("#!/bin/sh\necho \"$1 $2 $3\" >> "+asked+"\n"+does+"\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+":"+os.Getenv("PATH"))
	return asked
}

// runsInWeb is what a stand-in for an engine does with a command for the container web: it runs it here.
const runsInWeb = `while [ "$1" != web ] && [ "$1" != charly-web ]; do shift; done; shift; exec "$@"`

// TestAContainerIsTheOneOfItsNamespace (D-VENUE-5): every call of the engine names it, on this machine and behind another
// venue. Another container of the same name may be in another namespace.
func TestAContainerIsTheOneOfItsNamespace(t *testing.T) {
	asked := anEngine(t, "nerdctl", `case "$3" in inspect) echo "1000|HOME=/home/web";; *) `+runsInWeb+`;; esac`)
	for name, c := range map[string]struct{ namespace, via, want string }{
		"on this machine": {`,"namespace":"k8s"`, ``, "k8s"},
		"behind another":  {`,"namespace":"k8s"`, `,"via":{"shell":{},"access":["exec"]}`, "k8s"},
		"none is written": {``, ``, "default"}, // the environment of nerdctl could name another
	} {
		wire := `{"container":{"driver":"containerd","name":"web"` + c.namespace + `},"access":["exec"]` + c.via + `}`
		_ = os.Remove(asked)
		ex := venueFromWire(t, wire)
		if _, _, _, err := ex.RunCapture(t.Context(), "true"); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		process, err := ex.(spec.ProcessExecutor).StartProcess(t.Context(), spec.ProcessLaunch{Argv: []string{"true"}})
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if err := process.Wait(); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		said, err := os.ReadFile(asked)
		if err != nil {
			t.Fatal(err)
		}
		calls := strings.Split(strings.TrimSpace(string(said)), "\n")
		if len(calls) < 2 {
			t.Errorf("%s: the engine was called %d times", name, len(calls))
		}
		for _, call := range calls {
			if !strings.HasPrefix(call, "--namespace "+c.want+" ") {
				t.Errorf("%s: the engine was called without the namespace: %s", name, call)
			}
		}
		if !strings.Contains(ex.Venue(), c.want) {
			t.Errorf("%s: the venue is called %s", name, ex.Venue())
		}
	}
}

// TestAnEngineWithoutNamespacesTakesTheDefault, which is what the definition gives a driver that writes none.
func TestAnEngineWithoutNamespacesTakesTheDefault(t *testing.T) {
	anEngine(t, "podman", "")
	ex := venueFromWire(t, `{"container":{"driver":"podman","name":"web","namespace":"default"},"access":["exec"]}`)
	if ns := ex.(*NestedExecutor).Jump.Namespace; ns != "" {
		t.Errorf("podman is called with the namespace %s", ns)
	}
}

// TestAFieldThatCannotBeUsedIsRefused (D-LAW-5) by its name, and never dropped.
func TestAFieldThatCannotBeUsedIsRefused(t *testing.T) {
	for wire, says := range map[string]string{
		`{"container":{"driver":"podman","name":"web","namespace":"k8s"},"access":["exec"]}`:                          "namespace k8s: the engine podman has none",
		`{"ssh":{"host":"fixture.invalid","secret":"vm-key"},"access":["exec"]}`:                                      "secret vm-key",
		`{"shell":{},"access":["exec"],"via":{"ssh":{"host":"fixture.invalid","secret":"vm-key"},"access":["exec"]}}`: "secret vm-key",
	} {
		v, err := climodel.DecodeVenueOutputJSON([]byte(wire))
		if err != nil {
			t.Fatal(err)
		}
		if ex, err := VenueFromOutput(v); err == nil || !strings.Contains(err.Error(), says) {
			t.Errorf("%s: %v, %v; want an error with %q", wire, ex, err, says)
		}
	}
}

// TestNothingOfAVenueIsShell for the shell of its parent.
func TestNothingOfAVenueIsShell(t *testing.T) {
	made := filepath.Join(t.TempDir(), "made")
	for _, jump := range []NestedJump{
		{Kind: JumpContainerExec, Engine: "containerd", Target: "web", Namespace: "x; touch " + made + ";"},
		{Kind: JumpSSH, Target: "a;touch${IFS}" + made + ";b@guest"},
	} {
		_, _, _, _ = (&NestedExecutor{Parent: ShellExecutor{}, Jump: jump}).RunCapture(within(t), "true")
		if _, err := os.Stat(made); !os.IsNotExist(err) {
			t.Errorf("%v ran as a command: %v", jump, err)
		}
	}
}

// TestNothingRunsInAContainerThatIsNotThere (D-LAW-5), and the error has what the engine says.
func TestNothingRunsInAContainerThatIsNotThere(t *testing.T) {
	for engine, c := range map[string]struct{ status, called string }{"podman": {"125", "exit-125"}, "docker": {"1", "the engine does not answer for it"}} {
		anEngine(t, engine, "echo no such object: web >&2; exit "+c.status)
		v, err := climodel.DecodeVenueOutputJSON([]byte(`{"container":{"driver":"` + engine + `","name":"web"},"access":["exec"]}`))
		if err != nil {
			t.Fatal(err)
		}
		ex, err := VenueFromOutput(v)
		if err != nil {
			t.Fatal(err)
		}
		ctx, script, dry := within(t), "true", spec.EmitOpts{DryRun: true}
		for name, run := range map[string]func() error{
			"RunCapture": func() error { _, _, _, err := ex.RunCapture(ctx, script); return err },
			"RunUser":    func() error { return ex.RunUser(ctx, script, spec.EmitOpts{}) },
			"StartProcess": func() error {
				_, err := ex.(spec.ProcessExecutor).StartProcess(ctx, spec.ProcessLaunch{Argv: []string{"true"}})
				return err
			},
			"PutFile": func() error { return ex.PutFile(ctx, os.DevNull, "/x", 0o600, false, spec.EmitOpts{}) },
			"GetFile": func() error { _, err := ex.GetFile(ctx, "/x", false, spec.EmitOpts{}); return err },
		} {
			if err := run(); err == nil || !IsContainerInfraResult(err.Error()) || !strings.Contains(err.Error(), "ask "+engine+" for the container web: ") || !strings.Contains(err.Error(), "["+c.called) || !strings.Contains(err.Error(), "exit="+c.status+" (stderr: no such object: web)") {
				t.Errorf("%s, %s: %v", engine, name, err)
			}
		}
		if err := errors.Join(ex.RunUser(ctx, script, dry), ex.PutFile(ctx, os.DevNull, "/x", 0o600, false, dry)); err != nil {
			t.Errorf("a dry run asks %s: %v", engine, err)
		}
		if _, err := ex.GetFile(ctx, "/x", false, dry); err != nil {
			t.Errorf("a dry run asks %s: %v", engine, err)
		}
	}
}

// TestAnEngineThatIsKilledHasNotAnswered: that is said, and not that the container has a failure.
func TestAnEngineThatIsKilledHasNotAnswered(t *testing.T) {
	anEngine(t, "podman", "kill -9 $$")
	ex := newContainerVenue(ShellExecutor{}, NestedJump{Kind: JumpContainerExec, Engine: "podman", Target: "web"})
	if _, _, exit, err := ex.RunCapture(within(t), "true"); exit != -1 || err == nil || !strings.Contains(err.Error(), "ask podman for the container web: ") || !strings.Contains(err.Error(), SignalKillErrMarker) || IsContainerInfraResult(err.Error()) {
		t.Errorf("exit %d, error %v", exit, err)
	}
}

// TestAProgramThatDoesNotStartHasNoStatus: the error names it, so that a check does not take it for one that failed.
func TestAProgramThatDoesNotStartHasNoStatus(t *testing.T) {
	if _, _, exit, err := RunCaptureCmd(exec.CommandContext(within(t), "/no/such/program")); exit != -1 || !errors.Is(err, os.ErrNotExist) {
		t.Errorf("exit %d, error %v", exit, err)
	}
	nowhere := &NestedExecutor{Parent: ShellExecutor{}, Jump: NestedJump{Kind: JumpSSH, Target: "test@"}}
	if _, _, exit, err := nowhere.RunCapture(within(t), "true"); exit != -1 || err == nil || !strings.Contains(err.Error(), "test@") {
		t.Errorf("a guest without a name: exit %d, error %v", exit, err)
	}
	if err := nowhere.RunUser(within(t), "true", spec.EmitOpts{}); err == nil || !strings.Contains(err.Error(), "test@") {
		t.Errorf("a step on a guest without a name: %v", err)
	}
}

// TestAStatusOfAGuestIsNoFailureOfAnEngine: 125 is podman's own for a container that it cannot run, and a status like any
// other of a command on a guest.
func TestAStatusOfAGuestIsNoFailureOfAnEngine(t *testing.T) {
	inputVenues(t)
	guest := &NestedExecutor{Parent: ShellExecutor{}, Jump: NestedJump{Kind: JumpSSH, Target: "guest"}}
	if _, _, exit, err := guest.RunCapture(within(t), "echo 'Error: no such container' >&2; exit 125"); err != nil || exit != 125 {
		t.Errorf("exit %d, error %v", exit, err)
	}
}

// TestAVenueWithoutAParentRunsNothing, and it does not panic.
func TestAVenueWithoutAParentRunsNothing(t *testing.T) {
	alone := &NestedExecutor{Jump: NestedJump{Kind: JumpContainerExec, Engine: "podman", Target: "web"}}
	for name, err := range map[string]error{
		"RunUser":   alone.RunUser(within(t), "true", spec.EmitOpts{}),
		"RunSystem": alone.RunSystem(within(t), "true", spec.EmitOpts{}),
	} {
		if err == nil || !strings.Contains(err.Error(), "nil Parent") {
			t.Errorf("%s: %v", name, err)
		}
	}
}

// TestAContainerIsAskedForItsUserWhereItIs: behind the guest it runs on, once, and as a container, for an image may have
// its name.
func TestAContainerIsAskedForItsUserWhereItIs(t *testing.T) {
	calls := filepath.Join(t.TempDir(), "calls")
	anEngine(t, "podman", `printf '%s\n' "$GUEST $*" >> `+calls+`
case "$*" in
"inspect --type container "*web) echo '1000:1000|HOME=/home/user' ;;
*) `+runsInWeb+` ;;
esac`)
	guest := t.TempDir()
	if err := os.WriteFile(filepath.Join(guest, "ssh"), []byte("#!/bin/sh\nwhile [ \"$1\" != test@guest ]; do shift; done\nshift\nexport GUEST=guest\nexec sh -c \"$*\"\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", guest+":"+os.Getenv("PATH"))
	behind, err := AppendHopForFlatPath(&SSHExecutor{User: "test", Host: "guest"}, &spec.DeployNode{Descent: &spec.DescentDescriptor{Transport: "container-exec"}}, "web", "web")
	if err != nil {
		t.Fatal(err)
	}
	for name, ex := range map[string]spec.DeployExecutor{
		"":      ContainerChainFromDescriptor("podman", "charly-web"),
		"guest": behind,
	} {
		if err := os.WriteFile(calls, nil, 0o600); err != nil {
			t.Fatal(err)
		}
		for range 2 {
			if out, says, exit, err := ex.RunCapture(within(t), "echo ran"); out != "ran\n" || exit != 0 || err != nil {
				t.Fatalf("%q: %q, %q, %d, %v", name, out, says, exit, err)
			}
		}
		raw, err := os.ReadFile(calls)
		if err != nil {
			t.Fatal(err)
		}
		called := strings.Split(strings.TrimSuffix(strings.ReplaceAll(string(raw), "\n{{end}}", ""), "\n"), "\n") // the format has two lines
		if len(called) != 3 || !strings.HasPrefix(called[0], name+" inspect ") {
			t.Fatalf("%q: %q", name, called)
		}
		for _, call := range called[1:] {
			if !strings.HasPrefix(call, name+" exec -i --user 1000:1000 --env HOME=/home/user ") {
				t.Errorf("%q: %q", name, call)
			}
		}
	}
}

// TestACommandAsAnotherAccountAsksForNoUser (D-VERB-3): in a container that would be asked for its own user, the named
// account runs the command.
func TestACommandAsAnotherAccountAsksForNoUser(t *testing.T) {
	calls := filepath.Join(t.TempDir(), "calls")
	anEngine(t, "podman", `printf '%s\n' "$*" >> `+calls+`
case "$1" in inspect) echo '1000:1000|HOME=/home/user' ;; *) `+runsInWeb+` ;; esac`)
	for name, run := range map[string]func(spec.DeployExecutor) (int, error){
		"a run": func(ex spec.DeployExecutor) (int, error) {
			return RunAs(within(t), ex, "true", "nobody", spec.Stdio{})
		},
		"its output": func(ex spec.DeployExecutor) (int, error) {
			_, _, exit, err := RunCaptureAs(within(t), ex, "true", "nobody")
			return exit, err
		},
	} {
		if err := os.WriteFile(calls, nil, 0o600); err != nil {
			t.Fatal(err)
		}
		if exit, err := run(ContainerChainFromDescriptor("podman", "charly-web")); exit != 0 || err != nil {
			t.Errorf("%s: %d, %v", name, exit, err)
		}
		if called, err := os.ReadFile(calls); err != nil || !strings.HasPrefix(string(called), "exec -i --user nobody ") || strings.Contains(string(called), "HOME=") {
			t.Errorf("%s: %q, %v", name, called, err)
		}
	}
}

// TestAProgramInAContainerRunsAsItsUser, with the HOME of that user, as a script does.
func TestAProgramInAContainerRunsAsItsUser(t *testing.T) {
	anEngine(t, "podman", `case "$1" in inspect) echo '1000:1000|HOME=/home/user' ;; *) echo "$*" ;; esac`)
	process, err := ContainerChainFromDescriptor("podman", "charly-web").(spec.ProcessExecutor).StartProcess(within(t), spec.ProcessLaunch{Argv: []string{"true"}})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = process.Close() }()
	if ran, err := io.ReadAll(process.Stdout()); err != nil || !strings.HasPrefix(string(ran), "exec -i --user 1000:1000 --env HOME=/home/user ") {
		t.Errorf("%q, %v", ran, err)
	}
}

// TestAnotherAccountBehindAGuestIsOneOfTheMachine (D-VERB-3): ssh keeps its own, and sudo changes to it there.
func TestAnotherAccountBehindAGuestIsOneOfTheMachine(t *testing.T) {
	anEngine(t, "sudo", `echo "$*"`)
	anEngine(t, "ssh", `while [ "$1" != test@guest ]; do shift; done; shift; echo "a guest"; exec sh -c "$*"`)
	venue := &NestedExecutor{Parent: ShellExecutor{}, Jump: NestedJump{Kind: JumpSSH, Target: "test@guest"}}
	if ran, _, exit, err := RunCaptureAs(within(t), venue, "true", "nobody"); exit != 0 || err != nil || !strings.HasPrefix(ran, "a guest\n-n -u nobody ") {
		t.Errorf("%q, %d, %v", ran, exit, err)
	}
}

// TestAnEngineThatHangsEndsWithTheCall (D-PROTO-8), and so does what it has started. It is asked for the user of the
// container first.
func TestAnEngineThatHangsEndsWithTheCall(t *testing.T) {
	started := filepath.Join(t.TempDir(), "started")
	if err := syscall.Mkfifo(started, 0o600); err != nil {
		t.Fatal(err)
	}
	behind := boundtest.LongSleep(t, 3600)
	anEngine(t, "podman", behind+" & echo > "+started+"; wait")
	ctx, end := context.WithCancel(t.Context())
	go func() {
		_, _ = os.ReadFile(started) // it waits for the engine
		end()
	}()
	v, err := climodel.DecodeVenueOutputJSON([]byte(`{"container":{"driver":"podman","name":"web"},"access":["exec"]}`))
	if err != nil {
		t.Fatal(err)
	}
	ex, err := VenueFromOutput(v)
	if err != nil {
		t.Fatal(err)
	}
	if out, _, exit, err := ex.RunCapture(ctx, "true"); err == nil || exit != -1 {
		t.Errorf("%q, %d, %v, though the engine did not answer", out, exit, err)
	}
	boundtest.Until(t, "what the engine started goes on", func() bool { return !boundtest.CommandRunning(t, behind) })
}
