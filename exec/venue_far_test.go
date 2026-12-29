package exec

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"testing/iotest"
	"time"

	"github.com/opencharly/spec/internal/boundtest"
	"github.com/opencharly/spec/proc"
	"github.com/opencharly/spec/spec"
)

// graceOf is the grace of this test.
func graceOf(t *testing.T, grace time.Duration) {
	t.Helper()
	was := captureGrace
	captureGrace = grace
	t.Cleanup(func() { captureGrace = was })
}

// farVenues are the venues that no signal of this process reaches.
func farVenues(t *testing.T) map[string]spec.DeployExecutor {
	t.Helper()
	venues := inputVenues(t)
	delete(venues, "this machine")
	return venues
}

// TestACommandIsEndedWhereItRuns (D-PROTO-8): a cut reaches it on a guest and in a container. It gets the signal, then
// the grace, and what ignores the signal is ended after that. So is one that reads none of the input that waits for it.
func TestACommandIsEndedWhereItRuns(t *testing.T) {
	for _, c := range []struct {
		name, script, shown string // the script starts one %s, and says that it is ready
		grace               time.Duration
		input               io.Reader
	}{
		{"a silent command", "echo; exec %s", "\n", time.Hour, nil},
		{"one that says goodbye", "trap 'echo bye; exit 0' TERM; echo; %s & wait", "\nbye\n", time.Hour, nil},
		{"one that ignores the signal", "trap '' TERM; echo; %s", "\n", time.Second, nil},
		{"what it started ignores the signal", "(trap '' TERM; echo; exec %s >/dev/null 2>&1) & wait", "\n", time.Second, nil},
		{"one that does not read", "echo; exec %s", "\n", time.Hour, neverEnds{}},
	} {
		graceOf(t, c.grace)
		for name, venue := range farVenues(t) {
			t.Run(c.name+", "+name, func(t *testing.T) {
				sleep := boundtest.LongSleep(t, 3600)
				ctx, cancel := context.WithCancel(within(t))
				defer cancel()
				line := &aSignal{marker: "\n", seen: make(chan struct{})}
				go func() {
					<-line.seen
					cancel()
				}()
				exit, err := venue.RunWith(ctx, fmt.Sprintf(c.script, sleep), spec.Stdio{Out: line, In: c.input})
				if exit != -1 || !errors.Is(err, context.Canceled) || line.said != c.shown {
					t.Errorf("exit %d, error %v, output %q", exit, err, line.said)
				}
				if boundtest.CommandRunning(t, sleep) {
					t.Error("the command goes on")
				}
			})
		}
	}
}

// neverEnds is an input that is always there.
type neverEnds struct{}

func (neverEnds) Read(p []byte) (int, error) { return len(p), nil }

// TestAStreamThatBreaksEndsTheFarCommand: it does not take a part of its input for the whole, and it does not go on when
// nobody reads what it writes.
func TestAStreamThatBreaksEndsTheFarCommand(t *testing.T) {
	broken := errors.New("the stream broke")
	for name, venue := range farVenues(t) {
		for stream, stdio := range map[string]spec.Stdio{
			"input":  {In: io.MultiReader(strings.NewReader("half"), iotest.ErrReader(broken))},
			"output": {In: strings.NewReader("all"), Out: brokenWriter{broken}},
			"errors": {In: strings.NewReader("all"), Err: brokenWriter{broken}},
		} {
			sleep, done := boundtest.LongSleep(t, 3600), filepath.Join(t.TempDir(), "done")
			script := "cat >/dev/null && { [ " + stream + " != input ] || touch " + done + "; }; echo out; echo err >&2; exec " + sleep
			if exit, err := venue.RunWith(within(t), script, stdio); exit != -1 || !errors.Is(err, broken) {
				t.Errorf("%s, %s: exit %d, error %v", name, stream, exit, err)
			}
			if _, err := os.Stat(done); !os.IsNotExist(err) || boundtest.CommandRunning(t, sleep) {
				t.Errorf("%s, %s: the command went on", name, stream)
			}
		}
	}
}

type brokenWriter struct{ err error }

func (b brokenWriter) Write([]byte) (int, error) { return 0, b.err }

// TestTheShellSaysTheStatus: the program that reached it may have one of its own, as nerdctl has 1 for each failure. What
// that says after the command is not of the command.
func TestTheShellSaysTheStatus(t *testing.T) {
	anEngine(t, "podman", `while [ "$1" != web ]; do shift; done; shift; "$@" || { echo "level=fatal" >&2; exit 1; }`)
	venue := &NestedExecutor{Parent: ShellExecutor{}, Jump: NestedJump{Kind: JumpContainerExec, Target: "web"}}
	for _, want := range []int{0, 1, 3, 125, 127, 255} {
		stdout, stderr, exit, err := venue.RunCapture(within(t), fmt.Sprintf("echo out; printf 'OCI runtime' >&2; exit %d", want))
		if err != nil || exit != want || stdout != "out\n" || stderr != "OCI runtime" {
			t.Errorf("exit %d is %d, %v; %q, %q", want, exit, err, stdout, stderr)
		}
	}
	// a shell that is killed says none, and that is no status either
	if _, _, exit, err := venue.RunCapture(within(t), "kill -KILL $$"); exit != -1 || err == nil || !strings.Contains(err.Error(), "before the command said its own") {
		t.Errorf("a killed shell: %d, %v", exit, err)
	}
}

// signalledEnv holds the command that the helper process runs in the container web.
const signalledEnv = "SPEC_EXEC_TEST_SIGNALLED"

// TestSignalledHelper is the process that a signal ends while its command runs. The next test starts it.
func TestSignalledHelper(t *testing.T) {
	command := os.Getenv(signalledEnv)
	if command == "" {
		t.Skip("run by TestASignalToThisProcessEndsTheFarCommand")
	}
	proc.InstallSignalHandler()
	venue := &NestedExecutor{Parent: ShellExecutor{}, Jump: NestedJump{Kind: JumpContainerExec, Target: "web"}}
	_, _ = venue.RunWith(t.Context(), "echo runs; exec "+command, spec.Stdio{Out: os.Stdout})
	fmt.Println("went on")
}

// TestASignalToThisProcessEndsTheFarCommand (D-PROTO-8), which the signal does not reach, before the process ends.
func TestASignalToThisProcessEndsTheFarCommand(t *testing.T) {
	inputVenues(t)
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	sleep := boundtest.LongSleep(t, 3600)
	owner := exec.CommandContext(within(t), self, "-test.run=^TestSignalledHelper$")
	owner.Env = append(os.Environ(), signalledEnv+"="+sleep)
	stdout, err := owner.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := owner.Start(); err != nil {
		t.Fatal(err)
	}
	said := bufio.NewReader(stdout)
	if line, err := said.ReadString('\n'); err != nil || line != "runs\n" {
		t.Fatalf("%q, %v", line, err)
	}
	if err := owner.Process.Signal(syscall.SIGINT); err != nil {
		t.Fatal(err)
	}
	rest, err := io.ReadAll(said)
	if err != nil || strings.Contains(string(rest), "went on") {
		t.Errorf("%q, %v", rest, err)
	}
	if err := owner.Wait(); err == nil || err.Error() != "signal: interrupt" {
		t.Errorf("the process ended with %v", err)
	}
	if boundtest.CommandRunning(t, sleep) {
		t.Error("the command goes on")
	}
}

// TestACommandThatDidNotRunHasNoStatus: the error has what the program said that should have reached the shell.
func TestACommandThatDidNotRunHasNoStatus(t *testing.T) {
	anEngine(t, "ssh", "echo 'Connection refused' >&2; exit 255")
	anEngine(t, "podman", "echo 'web is not running' >&2; exit 255")
	guest, container := &SSHExecutor{User: "test", Host: "guest"}, NestedJump{Kind: JumpContainerExec, Target: "web"}
	for name, c := range map[string]struct {
		venue spec.DeployExecutor
		said  string
		infra bool
	}{
		"a guest":                {guest, "Connection refused", false},
		"a guest behind this":    {&NestedExecutor{Parent: ShellExecutor{}, Jump: NestedJump{Kind: JumpSSH, Target: "test@guest"}}, "Connection refused", false},
		"a container":            {&NestedExecutor{Parent: ShellExecutor{}, Jump: container}, "web is not running", true},
		"a container in a guest": {&NestedExecutor{Parent: guest, Jump: container}, "Connection refused", false},
	} {
		var stderr strings.Builder
		exit, err := c.venue.RunWith(within(t), "true", spec.Stdio{Err: &stderr})
		if exit != -1 || err == nil || !strings.Contains(err.Error(), c.said) || IsContainerInfraResult(err.Error()) != c.infra || !strings.Contains(stderr.String(), c.said) {
			t.Errorf("%s: %d, %v; %q", name, exit, err, stderr.String())
		}
	}
	gone := errors.New("the program did not start")
	shell := farShell{carry: func(context.Context, string, spec.Stdio) (int, error) { return -1, gone }}
	if exit, err := shell.run(within(t), "true", spec.Stdio{}); exit != -1 || !errors.Is(err, gone) {
		t.Errorf("%d, %v", exit, err)
	}
}

// TestACutBeforeTheStartLeavesNothing: the shell that comes later is not told to run the command, and the call does not
// wait for it.
func TestACutBeforeTheStartLeavesNothing(t *testing.T) {
	graceOf(t, time.Hour)
	dir := t.TempDir()
	reached, goOn, ran, ended := filepath.Join(dir, "reached"), filepath.Join(dir, "go-on"), filepath.Join(dir, "ran"), filepath.Join(dir, "ended")
	anEngine(t, "podman", `while [ "$1" != web ]; do shift; done; shift
setsid sh -c 'touch `+reached+`; while ! [ -e `+goOn+` ]; do sleep 0.02; done; "$@"; touch `+ended+`' sh "$@" >/dev/null 2>&1 & wait`)
	ctx, cancel := context.WithCancel(within(t))
	defer cancel()
	go func() {
		boundtest.Until(t, "the engine is not asked", func() bool { _, err := os.Stat(reached); return err == nil })
		cancel()
	}()
	venue := &NestedExecutor{Parent: ShellExecutor{}, Jump: NestedJump{Kind: JumpContainerExec, Target: "web"}}
	if exit, err := venue.RunWith(ctx, "touch "+ran, spec.Stdio{}); exit != -1 || !errors.Is(err, context.Canceled) {
		t.Errorf("%d, %v", exit, err)
	}
	if err := os.WriteFile(goOn, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	boundtest.Until(t, "the shell does not end", func() bool { _, err := os.Stat(ended); return err == nil })
	if _, err := os.Stat(ran); !os.IsNotExist(err) {
		t.Errorf("the command ran after the call: %v", err)
	}
}

// aFarShell is a shell whose command starts in the process group, and then goes on as rest says. Each other line that it
// gets is an answer of answers, in their order.
func aFarShell(group string, rest func(ctx context.Context, word string, stdio spec.Stdio) (int, error), answers ...string) farShell {
	return farShell{carry: func(ctx context.Context, line string, stdio spec.Stdio) (int, error) {
		if _, after, is := strings.Cut(line, "charly-"); is {
			word, _, _ := strings.Cut(after, " ")
			_, _ = fmt.Fprintf(stdio.Err, "charly-%s started %s\n", word, group)
			return rest(ctx, "charly-"+word, stdio)
		}
		if len(answers) == 0 {
			return 255, nil // the connection is refused
		}
		answer := answers[0]
		answers = answers[1:]
		_, err := io.WriteString(stdio.Out, answer+"\n")
		return 0, err
	}}
}

// TestACommandThatMayGoOnIsSaid: the call is over, and nobody can end the command.
func TestACommandThatMayGoOnIsSaid(t *testing.T) {
	graceOf(t, 50*time.Millisecond)
	for name, c := range map[string]struct {
		answers []string
		ends    bool // when it is asked to
		goesOn  bool
	}{
		"nothing is reached any more":       {nil, false, true},
		"only the request got there":        {[]string{"asked"}, false, true},
		"it was ended":                      {[]string{"asked", "ended"}, false, false},
		"it stopped and left nothing":       {[]string{"asked", "none"}, true, false},
		"it stopped and left something":     {[]string{"asked", "some", "ended"}, true, false},
		"what it left cannot be ended":      {[]string{"asked", "some"}, true, true},
		"the venue has a word of its own":   {[]string{"welcome"}, false, true},
		"nobody can say what it left there": {[]string{"asked"}, true, true},
	} {
		ctx, cancel := context.WithCancel(within(t))
		asked := make(chan struct{})
		shell := aFarShell("77", func(line context.Context, _ string, stdio spec.Stdio) (int, error) {
			got, err := io.ReadAll(stdio.In)
			if string(got) != "5\ntrue\nrun\n" || err != nil {
				t.Errorf("%s: it got %q, %v", name, got, err)
			}
			cancel()
			if c.ends {
				<-asked
			} else {
				<-line.Done()
			}
			return 143, nil
		}, c.answers...)
		reach := shell.carry
		shell.carry = func(ctx context.Context, line string, stdio spec.Stdio) (int, error) {
			if line == "kill -TERM -77; echo asked" {
				defer close(asked)
			}
			return reach(ctx, line, stdio)
		}
		exit, err := shell.run(ctx, "true", spec.Stdio{})
		if exit != -1 || !errors.Is(err, context.Canceled) || strings.Contains(err.Error(), "the command may go on") != c.goesOn {
			t.Errorf("%s: %d, %v", name, exit, err)
		}
	}
}

// TestWhyACommandMayGoOnIsSaid: the error of the program that should have reached it.
func TestWhyACommandMayGoOnIsSaid(t *testing.T) {
	gone := errors.New("the program did not start")
	shell := farShell{carry: func(context.Context, string, spec.Stdio) (int, error) { return -1, gone }}
	if err := shell.end(t.Context(), 77, nil); !errors.Is(err, gone) || !strings.Contains(err.Error(), "the command may go on") {
		t.Error(err)
	}
}

// TestAShellWithoutAGroupOfItsOwnRunsNothing: a signal to the group 1 or 0 would reach more than the command.
func TestAShellWithoutAGroupOfItsOwnRunsNothing(t *testing.T) {
	for _, group := range []string{"0", "1", "?"} {
		got := make(chan []byte, 1)
		shell := aFarShell(group, func(ctx context.Context, _ string, stdio spec.Stdio) (int, error) {
			go func() { all, _ := io.ReadAll(stdio.In); got <- all }()
			<-ctx.Done()
			return 255, nil
		})
		if exit, err := shell.run(within(t), "true", spec.Stdio{}); exit != -1 || err == nil || !strings.Contains(err.Error(), "not its own") {
			t.Errorf("the group %s: %d, %v", group, exit, err)
		}
		if script := <-got; len(script) != 0 {
			t.Errorf("the group %s: the shell got %q", group, script)
		}
	}
}

// TestACallMayEndAfterItsCommand: what the command left behind holds its output, and the command has its status.
func TestACallMayEndAfterItsCommand(t *testing.T) {
	for status, want := range map[string]error{"0": exec.ErrWaitDelay, "3": nil} {
		ctx, cancel := context.WithCancel(within(t))
		shell := aFarShell("77", func(ctx context.Context, word string, stdio spec.Stdio) (int, error) {
			_, _ = io.WriteString(stdio.Err, word+" ended "+status+"\n")
			cancel()
			<-ctx.Done()
			return 255, nil
		})
		exit, err := shell.run(ctx, "true", spec.Stdio{})
		if !errors.Is(err, want) || (want == nil) != (exit == 3) || (want == nil) != (err == nil) {
			t.Errorf("the status %s is %d, %v", status, exit, err)
		}
	}
}

// notEmpty is a writer to which nobody writes nothing: a stream would send that.
type notEmpty struct {
	io.Writer
	t *testing.T
}

func (w notEmpty) Write(p []byte) (int, error) {
	if len(p) == 0 {
		w.t.Error("nothing is written")
	}
	return w.Writer.Write(p)
}

// TestTheWordsOfTheShellAreNoOutput: whatever the pieces are in which they come, and also when the output ends like one.
func TestTheWordsOfTheShellAreNoOutput(t *testing.T) {
	const word = "charly-W"
	for name, c := range map[string]struct {
		text, want, said string
		over             bool
	}{
		"both words":            {"before\n" + word + " started 12\nof charly\nch" + word + " ended 3\nafter", "before\nof charly\nch", "before\n", true},
		"no word":               {"refused ch", "refused ch", "refused ch", false},
		"the end of one":        {word + " started 12\nout " + word + " en", "out " + word + " en", "", false},
		"a beginning in itself": {word + " started 12\nchchcharly-charly-" + word + " ended 0\n", "chchcharly-charly-", "", true},
	} {
		for size := 1; size <= len(c.text); size++ {
			var out bytes.Buffer
			w := &farWords{word: word, to: notEmpty{&out, t}, started: make(chan int, 1), ended: make(chan int, 1)}
			for text := []byte(c.text); len(text) > 0; text = text[min(size, len(text)):] {
				if n, err := w.Write(text[:min(size, len(text))]); err != nil || n != min(size, len(text)) {
					t.Fatalf("%s: %d, %v", name, n, err)
				}
			}
			w.finish()
			if out.String() != c.want || string(w.said) != c.said || w.over != c.over || len(w.held) != 0 {
				t.Errorf("%s, in pieces of %d: %q, %q, over %t, held %q", name, size, out.String(), w.said, w.over, w.held)
			}
		}
	}
	w := &farWords{word: word}
	for range 3 {
		_, _ = w.Write(bytes.Repeat([]byte("x"), farSaid/2+1))
	}
	if len(w.said) != farSaid {
		t.Errorf("%d bytes are kept", len(w.said))
	}
}
