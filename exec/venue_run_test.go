package exec

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"testing/iotest"
	"time"

	"golang.org/x/sys/unix"

	"github.com/opencharly/spec/internal/boundtest"
	"github.com/opencharly/spec/spec"
)

// inputVenues are the venues of this package, with stand-ins for `ssh` and `podman` that hand the command to the shell
// of this machine the way each of them does: ssh joins its arguments to a line, and podman takes them as they are. The
// shell is in a session of its own, where no signal to the stand-in reaches it, and a signal ends ssh with a status of
// its own. The command finds in GUEST_PORT the port that ssh got.
func inputVenues(t *testing.T) map[string]spec.DeployExecutor {
	t.Helper()
	dir := t.TempDir()
	for tool, script := range map[string]string{
		"ssh":    "while [ \"$1\" != guest ] && [ \"$1\" != test@guest ]; do [ \"$1\" != -p ] || export GUEST_PORT=\"$2\"; shift; done\nshift\ntrap 'exit 255' TERM\nexec 3<&0\nsetsid -w sh -c \"$*\" <&3 3<&- &\nexec 2>/dev/null\nwait $!\n",
		"podman": "while [ \"$1\" != web ]; do shift; done\nshift\nexec setsid -w \"$@\"\n",
	} {
		if err := os.WriteFile(filepath.Join(dir, tool), []byte("#!/bin/sh\n"+script), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", dir+":"+os.Getenv("PATH"))
	container := NestedJump{Kind: JumpContainerExec, Target: "web"}
	guest := &SSHExecutor{User: "test", Host: "guest"}
	return map[string]spec.DeployExecutor{
		"this machine":              ShellExecutor{},
		"a guest":                   guest,
		"a container":               &NestedExecutor{Parent: ShellExecutor{}, Jump: container},
		"a container in a guest":    &NestedExecutor{Parent: guest, Jump: container},
		"a container in two others": &NestedExecutor{Jump: container, Parent: &NestedExecutor{Jump: container, Parent: &NestedExecutor{Parent: ShellExecutor{}, Jump: container}}},
		"a guest behind a guest":    &NestedExecutor{Parent: guest, Jump: NestedJump{Kind: JumpSSH, Target: "test@guest"}},
	}
}

// captureAs is RunAs, and the output as text.
func captureAs(ctx context.Context, ex spec.DeployExecutor, script string, name spec.Account, input io.Reader) (stdout, stderr string, exit int, err error) {
	return captured(func(stdio spec.Stdio) (int, error) {
		stdio.In = input
		return RunAs(ctx, ex, script, name, stdio)
	})
}

// TestAVenueGivesACommandItsInput: the command reads all of its input, more than one argument may hold, and what it
// says and its status come back. The script stays as it is through every shell on the way.
func TestAVenueGivesACommandItsInput(t *testing.T) {
	big := strings.Repeat("0123456789abcdef", 200*64)
	for name, venue := range inputVenues(t) {
		stdout, stderr, exit, err := captureAs(t.Context(), venue, `wc -c; echo "it's \$HOME" >&2; exit 3`, "", strings.NewReader(big))
		if err != nil || exit != 3 || strings.TrimSpace(stdout) != "204800" || stderr != "it's $HOME\n" {
			t.Errorf("%s: stdout %q, stderr %q, exit %d, error %v", name, stdout, stderr, exit, err)
		}
	}
}

// TestAnotherUserReadsTheInput: sudo hands the input on.
func TestAnotherUserReadsTheInput(t *testing.T) {
	for _, name := range []string{"root", "nobody"} {
		t.Run(name, func(t *testing.T) {
			needsUser(t, name)
			stdout, stderr, exit, err := captureAs(t.Context(), ShellExecutor{}, "id -un; cat", spec.Account(name), strings.NewReader("a key"))
			if err != nil || exit != 0 || stdout != name+"\na key" {
				t.Errorf("stdout %q, stderr %q, exit %d, error %v", stdout, stderr, exit, err)
			}
		})
	}
}

// TestACommandDoesNotWaitForTheRestOfItsInput: it ends with its own status while the input is still open.
func TestACommandDoesNotWaitForTheRestOfItsInput(t *testing.T) {
	input, open := io.Pipe()
	defer func() { _ = open.Close() }()
	if _, _, exit, err := captureAs(within(t), ShellExecutor{}, "exit 7", "", input); err != nil || exit != 7 {
		t.Errorf("exit %d, error %v; want 7", exit, err)
	}
}

// TestAVenueEndsACommandWhoseInputBreaks: the command does not take a part for the whole.
func TestAVenueEndsACommandWhoseInputBreaks(t *testing.T) {
	broken := errors.New("the call was cancelled")
	done := filepath.Join(t.TempDir(), "done")
	_, _, _, err := captureAs(t.Context(), ShellExecutor{}, "cat >/dev/null && touch "+done, "", io.MultiReader(strings.NewReader("half"), iotest.ErrReader(broken)))
	if !errors.Is(err, broken) {
		t.Errorf("error %v, want the one of the input", err)
	}
	if _, err := os.Stat(done); !os.IsNotExist(err) {
		t.Errorf("the command took half an input for the whole: %v", err)
	}
}

// aSignal closes seen when marker has been written to it.
type aSignal struct {
	marker, said string
	seen         chan struct{}
}

func (s *aSignal) Write(p []byte) (int, error) {
	before := strings.Contains(s.said, s.marker)
	s.said += string(p)
	if !before && strings.Contains(s.said, s.marker) {
		close(s.seen)
	}
	return len(p), nil
}

// TestAVenueHandsOnOutputWhenItIsWritten: each command goes on only when the caller has seen its first line, so a venue
// that keeps the output to the end of the command never ends here. With an input and without one, on both streams.
func TestAVenueHandsOnOutputWhenItIsWritten(t *testing.T) {
	for name, venue := range inputVenues(t) {
		for _, stream := range []string{"stdout", "stderr"} {
			for _, input := range []io.Reader{nil, strings.NewReader("an input")} {
				t.Run(fmt.Sprintf("%s, %s, input %t", name, stream, input != nil), func(t *testing.T) {
					goOn := filepath.Join(t.TempDir(), "go-on")
					script := "echo first; while [ ! -e " + goOn + " ]; do sleep 0.05; done; echo last; exit 3"
					line, other := &aSignal{marker: "first\n", seen: make(chan struct{})}, &strings.Builder{}
					stdio := spec.Stdio{In: input, Out: line, Err: other}
					if stream == "stderr" {
						script = "exec >&2; " + script
						stdio.Out, stdio.Err = other, line
					}
					ctx := within(t)
					go func() {
						select {
						case <-line.seen:
							_ = os.WriteFile(goOn, nil, 0o600)
						case <-ctx.Done():
						}
					}()
					exit, err := RunAs(ctx, venue, script, "", stdio)
					if err != nil || exit != 3 || line.said != "first\nlast\n" || other.String() != "" {
						t.Errorf("exit %d, error %v, output %q, on the other stream %q", exit, err, line.said, other)
					}
				})
			}
		}
	}
}

// TestACommandThatIsCutLeavesWhatItWrote, with the reason of its end.
func TestACommandThatIsCutLeavesWhatItWrote(t *testing.T) {
	for name, venue := range inputVenues(t) {
		t.Run(name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(within(t))
			defer cancel()
			line := &aSignal{marker: "first\n", seen: make(chan struct{})}
			go func() {
				<-line.seen
				cancel()
			}()
			if exit, err := RunAs(ctx, venue, "echo first; sleep 300; echo last", "", spec.Stdio{Out: line}); err == nil || exit != -1 || line.said != "first\n" {
				t.Errorf("exit %d, error %v, output %q", exit, err, line.said)
			}
		})
	}
}

// TestACutCommandSaysHowItEnded: with the signal that ended it, and with the end of the call when it has a status of its
// own then. One that was done before the call ended is no command that was cut.
func TestACutCommandSaysHowItEnded(t *testing.T) {
	const cut = "the command was cut off: "
	for script, c := range map[string]struct {
		exit int
		says string
	}{
		"echo first; sleep 300":                            {-1, SignalKillErrMarker},
		"trap 'exit 7' TERM; echo first; sleep 300 & wait": {-1, cut},
		"trap 'exit 0' TERM; echo first; sleep 300 & wait": {-1, context.Canceled.Error()},
	} {
		ctx, cancel := context.WithCancelCause(within(t))
		over := errors.New("the call is over")
		line := &aSignal{marker: "first\n", seen: make(chan struct{})}
		go func() {
			<-line.seen
			cancel(over)
		}()
		exit, err := ShellExecutor{}.RunWith(ctx, script, spec.Stdio{Out: line})
		if exit != c.exit || err == nil || !strings.Contains(err.Error(), c.says) || (c.says == cut) != errors.Is(err, over) {
			t.Errorf("%s: exit %d, error %v, want %q", script, exit, err, c.says)
		}
	}
	for script, want := range map[string]int{"echo $$": 0, "echo $$; exit 3": 3} {
		ctx, cancel := context.WithCancel(within(t))
		if exit, err := (ShellExecutor{}).RunWith(ctx, script, spec.Stdio{Out: &aReaderOfTheEnd{t: t, then: cancel}}); exit != want || err != nil || ctx.Err() == nil {
			t.Errorf("%s, which was done: exit %d, error %v, the call %v", script, exit, err, ctx.Err())
		}
	}
}

// aReaderOfTheEnd gets the number of a process, and does something when that one has ended and was waited for.
type aReaderOfTheEnd struct {
	t    *testing.T
	then func()
}

func (r *aReaderOfTheEnd) Write(p []byte) (int, error) {
	pid, err := strconv.Atoi(strings.TrimSpace(string(p)))
	if err != nil {
		r.t.Error(err)
	}
	for ctx := within(r.t); ctx.Err() == nil && !errors.Is(unix.Kill(pid, 0), unix.ESRCH); {
		time.Sleep(time.Millisecond)
	}
	r.then()
	return len(p), nil
}

// aSlowReader takes its time for the first write, and counts.
type aSlowReader struct {
	takes time.Duration
	got   int
}

func (r *aSlowReader) Write(p []byte) (int, error) {
	time.Sleep(r.takes)
	r.takes, r.got = 0, r.got+len(p)
	return len(p), nil
}

// TestASlowReaderGetsAllOfTheOutput, whatever the status, and however long after the end of the command it takes it. It
// does not wait for what the command left behind to write without an end.
func TestASlowReaderGetsAllOfTheOutput(t *testing.T) {
	defer func(grace time.Duration) { captureGrace = grace }(captureGrace)
	captureGrace = 500 * time.Millisecond
	var runs sync.WaitGroup
	defer runs.Wait()
	for name, venue := range inputVenues(t) {
		for script, want := range map[string]int{"head -c 60000 /dev/zero": 0, "head -c 60000 /dev/zero; exit 3": 3, "yes | head -c 60000; yes & exit 3": 3} {
			for _, stream := range []string{"stdout", "stderr"} {
				runs.Go(func() {
					out := &aSlowReader{takes: 4 * captureGrace}
					script, stdio := script, spec.Stdio{Out: out}
					if stream == "stderr" {
						script, stdio = "exec >&2; "+script, spec.Stdio{Err: out}
					}
					if exit, err := venue.RunWith(within(t), script, stdio); err != nil || exit != want || out.got < 60000 {
						t.Errorf("%s, %s: %s: %d bytes, exit %d, error %v", name, stream, script, out.got, exit, err)
					}
				})
			}
		}
	}
}

// writes is a writer that is a function.
type writes func(p []byte)

func (w writes) Write(p []byte) (int, error) { w(p); return len(p), nil }

// TestAnOutputEndsThoughMoreIsWritten: after the grace a reader gets what the command had written, and then no more of
// a program that the command left behind, which writes as fast as it reads. Without such a program that is no error.
func TestAnOutputEndsThoughMoreIsWritten(t *testing.T) {
	for left, want := range map[bool]error{true: exec.ErrWaitDelay, false: nil} {
		if got, err := readLate(t, left); !errors.Is(err, want) || got != 20 {
			t.Errorf("with a program left behind: %t: %d bytes, %v", left, got, err)
		}
	}
}

// readLate is what a reader gets of 20 bytes, of which it takes the last 10 after the grace.
func readLate(t *testing.T, leftBehind bool) (got int, err error) {
	t.Helper()
	first, ended := make(chan struct{}), make(chan struct{})
	var holder *os.File
	pieces := 0
	o, err := outputTo(writes(func(p []byte) {
		if pieces++; pieces == 1 {
			close(first)
			<-ended
		}
		if got += len(p); leftBehind && pieces < 10 {
			_, _ = holder.Write(p)
		}
	}), func(err error) { t.Error(err) })
	if err != nil {
		t.Fatal(err)
	}
	if leftBehind {
		fd, err := unix.Dup(int(o.command.Fd()))
		if err != nil {
			t.Fatal(err)
		}
		holder = os.NewFile(uintptr(fd), "left behind")
		defer func() { _ = holder.Close() }()
	}
	for range 2 { // the second one stays in the pipe
		if _, err := o.command.WriteString("0123456789"); err != nil {
			t.Fatal(err)
		}
		<-first
	}
	go func() {
		for o.left.Load() == 0 {
			time.Sleep(time.Millisecond)
		}
		close(ended)
	}()
	_ = o.command.Close()
	err = o.end(time.Now().Add(-time.Second))
	return got, err
}

// TestOnlyTheCommandWritesItsOutput: this process has the reading end of each pipe alone while the command runs. Each
// program that it starts then would get a copy of what else it had, and look like one that the command left behind. The
// shell writes both names at once, and readlink might write one after the other.
func TestOnlyTheCommandWritesItsOutput(t *testing.T) {
	ends := func(pipe string) (n int) {
		files, err := os.ReadDir("/proc/self/fd")
		if err != nil {
			t.Fatal(err)
		}
		for _, file := range files {
			if at, err := os.Readlink("/proc/self/fd/" + file.Name()); err == nil && at == pipe {
				n++
			}
		}
		return n
	}
	said, ended := make(chan string, 1), make(chan error, 1)
	goesOn, end := io.Pipe()
	go func() {
		_, err := ShellExecutor{}.RunWith(within(t), "echo $(readlink /proc/$$/fd/1 /proc/$$/fd/2); read -r _", spec.Stdio{Err: io.Discard, In: goesOn, Out: writes(func(p []byte) { said <- string(p) })})
		ended <- err
	}()
	pipes := strings.Fields(<-said)
	if len(pipes) != 2 {
		t.Fatalf("the outputs of the command are %q", pipes)
	}
	for _, pipe := range pipes {
		boundtest.Until(t, "this process lets go of the command's end of "+pipe, func() bool { return ends(pipe) == 1 })
	}
	if _, err := io.WriteString(end, "\n"); err != nil {
		t.Error(err)
	}
	if err := <-ended; err != nil {
		t.Error(err)
	}
}

// TestAnOutputEndsAfterItsCopy: the copy may have closed the pipe before end looks at what is in it.
func TestAnOutputEndsAfterItsCopy(t *testing.T) {
	o, err := outputTo(io.Discard, func(error) {})
	if err != nil {
		t.Fatal(err)
	}
	if err := o.command.Close(); err != nil {
		t.Fatal(err)
	}
	o.done <- <-o.done // the copy has ended
	if err := o.end(time.Now()); err != nil || o.left.Load() != 0 {
		t.Errorf("%v, with %d bytes left", err, o.left.Load())
	}
}

// TestWhatIsLeftBehindIsNoOutputOfTheCommand: a reader that has all of the output when the grace ends gets no more of
// a program that goes on in small pieces, however much the command had written.
func TestWhatIsLeftBehindIsNoOutputOfTheCommand(t *testing.T) {
	const wrote = 4000 // a pipe has room for one page at least
	until := time.Now().Add(time.Second)
	first, ended := make(chan struct{}), make(chan struct{})
	var holder *os.File
	got, after := 0, 0
	o, err := outputTo(writes(func(p []byte) {
		if got == 0 {
			close(first)
			<-ended
		}
		if got += len(p); got < wrote {
			return
		}
		time.Sleep(time.Until(until.Add(100 * time.Millisecond)))
		if after++; after < 50 {
			_, _ = holder.WriteString("a line\n")
		}
	}), func(err error) { t.Error(err) })
	if err != nil {
		t.Fatal(err)
	}
	fd, err := unix.Dup(int(o.command.Fd()))
	if err != nil {
		t.Fatal(err)
	}
	holder = os.NewFile(uintptr(fd), "left behind")
	defer func() { _ = holder.Close() }()
	for _, size := range []int{1000, wrote - 1000} { // the second one stays in the pipe
		if _, err := o.command.Write(make([]byte, size)); err != nil {
			t.Fatal(err)
		}
		<-first
	}
	go func() {
		for o.left.Load() == 0 {
			time.Sleep(time.Millisecond)
		}
		close(ended)
	}()
	_ = o.command.Close()
	if err := o.end(until); !errors.Is(err, exec.ErrWaitDelay) || got < wrote || after > 2 {
		t.Errorf("%d bytes, %d writes after the output, %v", got, after, err)
	}
}

// TestACommandThatASignalEndedHasNoStatus: a check must not take it for one that failed.
func TestACommandThatASignalEndedHasNoStatus(t *testing.T) {
	if out, _, exit, err := (ShellExecutor{}).RunCapture(within(t), "echo a; kill -KILL $$"); out != "a\n" || exit != -1 || err == nil || !strings.Contains(err.Error(), SignalKillErrMarker) {
		t.Errorf("%q, %d, %v", out, exit, err)
	}
}

// TestTheGraceBeginsWithTheCut: a command that ignores the signal, and what it leaves behind, have one grace together. So
// it takes no longer than commands that leave nothing behind, run at the same time on the same host. That holds also
// where each of them takes longer than two graces, because of who reads it.
func TestTheGraceBeginsWithTheCut(t *testing.T) {
	defer func(grace time.Duration) { captureGrace = grace }(captureGrace)
	captureGrace = 4 * time.Second
	behind := boundtest.LongSleep(t, 3700)
	t.Cleanup(func() {
		if out, err := exec.Command("pkill", "-KILL", "-x", "-c", "-f", behind).CombinedOutput(); err != nil {
			t.Errorf("%s of those that were left behind still run: %v", out, err)
		}
	})
	margin := captureGrace / 2 // two graces, one after the other, are a whole one more
	for _, reads := range []time.Duration{0, 5 * captureGrace / 2} {
		t.Run("a reader that takes "+reads.String(), func(t *testing.T) {
			took := func(leaves string) time.Duration {
				ctx, cut := context.WithCancel(within(t))
				defer cut()
				var began time.Time
				_, err := ShellExecutor{}.RunWith(ctx, "trap '' TERM; "+leaves+"echo a; while :; do sleep 0.1; done", spec.Stdio{Out: writes(func([]byte) {
					began = time.Now()
					cut()
					time.Sleep(reads)
				})})
				if err == nil {
					t.Error("a command that was cut has no error")
				}
				return time.Since(began)
			}
			var healthy [4]time.Duration
			var runs sync.WaitGroup
			for i := range healthy {
				runs.Go(func() { healthy[i] = took("") })
			}
			got := took("setsid " + behind + " & ")
			runs.Wait()
			if limit := slices.Max(healthy[:]) + margin; got > limit {
				t.Errorf("it took %s, longer than %s", got, limit)
			}
		})
	}
}

// TestACommandDoesNotWaitForWhatItLeavesBehind longer than the grace. One that succeeded gives an error then, because
// what holds its output may still have something to say.
func TestACommandDoesNotWaitForWhatItLeavesBehind(t *testing.T) {
	defer func(grace time.Duration) { captureGrace = grace }(captureGrace)
	behind := boundtest.LongSleep(t, 3600)
	const short, none = 100 * time.Millisecond, 24 * time.Hour // what is left behind outlives the first, and ends before the second
	for script, want := range map[string]struct {
		grace time.Duration
		exit  int
		err   error
	}{
		behind + " & echo a":             {short, -1, exec.ErrWaitDelay},
		behind + " >/dev/null & echo a":  {short, -1, exec.ErrWaitDelay}, // it holds stderr alone
		behind + " 2>/dev/null & echo a": {short, -1, exec.ErrWaitDelay}, // and stdout alone
		behind + " & echo a; exit 3":     {short, 3, nil},
		"sleep 0.1 & echo a":             {none, 0, nil},
	} {
		captureGrace = want.grace
		if out, _, exit, err := (ShellExecutor{}).RunCapture(within(t), script); out != "a\n" || exit != want.exit || !errors.Is(err, want.err) {
			t.Errorf("%s: %q, %d, %v", script, out, exit, err)
		}
	}
	if out, err := exec.Command("pkill", "-KILL", "-x", "-c", "-f", behind).CombinedOutput(); err != nil || string(out) != "4\n" {
		t.Errorf("%s of the four that were left behind still run: %v", out, err)
	}
}

// TestALongScriptNeedsNoMoreRoomThanItHas: with a container of this machine the script is part of one argument, whatever
// is written in it, and however many jumps there are.
func TestALongScriptNeedsNoMoreRoomThanItHas(t *testing.T) {
	line := "{'k': 'value of it', 'n': 'x'}\n"
	script := "wc -c <<'E'\n" + strings.Repeat(line, 100<<10/len(line)) + "E\n"
	for name, venue := range inputVenues(t) {
		if out, _, exit, err := venue.RunCapture(t.Context(), script); err != nil || exit != 0 || strings.TrimSpace(out) != strconv.Itoa(100<<10/len(line)*len(line)) {
			t.Errorf("%s: %q, %d, %v", name, out, exit, err)
		}
	}
}

// TestACommandThatNobodyReadsEnds, also one that says nothing more, and the result is why its output could not be
// written, not a status.
func TestACommandThatNobodyReadsEnds(t *testing.T) {
	gone := errors.New("the reader is gone")
	for name, venue := range inputVenues(t) {
		for _, stream := range []string{"stdout", "stderr"} {
			t.Run(name+", "+stream, func(t *testing.T) {
				reader, writer := io.Pipe()
				_ = reader.CloseWithError(gone)
				script, stdio := "echo a; sleep 300", spec.Stdio{Out: writer}
				if stream == "stderr" {
					script, stdio = "exec >&2; "+script, spec.Stdio{Err: writer}
				}
				if exit, err := RunAs(within(t), venue, script, "", stdio); !errors.Is(err, gone) || exit != -1 {
					t.Errorf("exit %d, error %v, want the one of the writer", exit, err)
				}
			})
		}
	}
}

// TestACommandWithoutInputReadsNone: a venue that gets its script on stdin does not let a command take the rest of it.
func TestACommandWithoutInputReadsNone(t *testing.T) {
	for name, venue := range inputVenues(t) {
		stdout, stderr, exit, err := captureAs(t.Context(), venue, "cat\n[ -c /dev/stdin ] && echo no pipe\ncat <<'E'\nits own\nE\necho last; exit 3 # the end", "", nil)
		if err != nil || exit != 3 || stdout != "no pipe\nits own\nlast\n" { // a program that searches a pipe would search nothing
			t.Errorf("%s: stdout %q, stderr %q, exit %d, error %v", name, stdout, stderr, exit, err)
		}
		done := filepath.Join(t.TempDir(), "done")
		if err := venue.RunUser(t.Context(), "cat\ntouch "+done, spec.EmitOpts{}); err != nil {
			t.Errorf("%s: %v", name, err)
		}
		if _, err := os.Stat(done); err != nil {
			t.Errorf("%s: a step ended before its last line: %v", name, err)
		}
	}
}

// TestAScriptThatCannotBeReadIsNoSuccess: a container gets its script on stdin, and may have no program that reads it.
func TestAScriptThatCannotBeReadIsNoSuccess(t *testing.T) {
	has := t.TempDir()
	for _, shell := range []string{"sh", "bash"} {
		at, err := exec.LookPath(shell)
		if err != nil {
			t.Skip(err)
		}
		if err := os.Symlink(at, filepath.Join(has, shell)); err != nil {
			t.Fatal(err)
		}
		anEngine(t, "podman", "while [ \"$1\" != web ]; do shift; done; shift; PATH="+has+" exec \"$@\"")
		venue := &NestedExecutor{Parent: ShellExecutor{}, Jump: NestedJump{Kind: JumpContainerExec, Target: "web"}}
		out, said, exit, err := venue.RunCapture(within(t), "echo ran; exit 3")
		if out != "" || exit != -1 || err == nil || !strings.Contains(said, "dd") {
			t.Errorf("%s: %q, %q, exit %d, %v", shell, out, said, exit, err)
		}
		if err := venue.RunUser(within(t), "echo ran", spec.EmitOpts{}); err == nil {
			t.Errorf("%s: a step that did not run is done", shell)
		}
	}
}

// TestAScriptWithoutInputRunsLineByLine, as one with an input does: a line is read when the ones before it have run.
func TestAScriptWithoutInputRunsLineByLine(t *testing.T) {
	for script, want := range map[string]string{
		"alias say='echo said'\nsay it":     "said it\n",
		"cat <<E\nto the end of the script": "to the end of the script\n",
		"echo one\nexit 0\n) no shell":      "one\n",
		"echo $LINENO":                      "1\n",
		"if [ -n \"$BASH_VERSION\" ]; then shopt -s extglob; fi\ncase aab in *(a)b) echo match;; esac": "match\n",
	} {
		if strings.HasPrefix(script, "alias") {
			script = "[ -z \"$BASH_VERSION\" ] || shopt -s expand_aliases\n" + script
		}
		for name, venue := range inputVenues(t) {
			for _, input := range []io.Reader{nil, strings.NewReader("")} {
				if stdout, stderr, exit, err := captureAs(t.Context(), venue, script, "", input); err != nil || exit != 0 || stdout != want {
					t.Errorf("%s, input %t: %q gives stdout %q, stderr %q, exit %d, error %v", name, input != nil, script, stdout, stderr, exit, err)
				}
			}
		}
		if out, err := BuilderRun(t.Context(), spec.BuilderRunOpts{Engine: "podman", BuilderImage: "web", ScriptBody: script}); err != nil || !strings.HasSuffix(string(out), want) { // its stderr stands before that
			t.Errorf("a builder: %q gives %q, error %v", script, out, err)
		}
	}
}

// TestAStepOfRootReadsNoInput either.
func TestAStepOfRootReadsNoInput(t *testing.T) {
	needsUser(t, "root")
	for name, venue := range inputVenues(t) {
		if err := venue.RunSystem(t.Context(), "cat\nexit 3", spec.EmitOpts{}); err == nil || !strings.Contains(err.Error(), "exit status 3") {
			t.Errorf("%s: error %v, want the status of the last line", name, err)
		}
	}
}

// TestTheOutputOfABuilderKeepsItsOrder, what it says on its stderr included, and no line is lost.
func TestTheOutputOfABuilderKeepsItsOrder(t *testing.T) {
	inputVenues(t)
	script, want := "", ""
	for n := range 200 {
		script += fmt.Sprintf("echo out %d\necho problem %d >&2\n", n, n)
		want += fmt.Sprintf("out %d\nproblem %d\n", n, n)
	}
	if out, err := BuilderRun(t.Context(), spec.BuilderRunOpts{Engine: "podman", BuilderImage: "web", ScriptBody: script}); err != nil || string(out) != want {
		t.Errorf("output %q, error %v", out, err)
	}
}

// TestABuilderReadsNoInput: its script runs to the last line.
func TestABuilderReadsNoInput(t *testing.T) {
	inputVenues(t)
	if out, err := BuilderRun(t.Context(), spec.BuilderRunOpts{Engine: "podman", BuilderImage: "web", ScriptBody: "cat\necho last"}); err != nil || string(out) != "last\n" {
		t.Errorf("output %q, error %v", out, err)
	}
}

// TestOutputWithoutAWriterIsDropped, and the status stays.
func TestOutputWithoutAWriterIsDropped(t *testing.T) {
	for name, venue := range inputVenues(t) {
		if exit, err := venue.RunWith(t.Context(), "echo out; echo problem >&2; exit 3", spec.Stdio{}); err != nil || exit != 3 {
			t.Errorf("%s: exit %d, error %v", name, exit, err)
		}
	}
}

// TestAProgramBehindAGuestIsReachedAtItsPort: ssh takes the port apart from the host.
func TestAProgramBehindAGuestIsReachedAtItsPort(t *testing.T) {
	inputVenues(t)
	venue := &NestedExecutor{Parent: ShellExecutor{}, Jump: NestedJump{Kind: JumpSSH, Target: "test@guest:2222"}}
	process, err := venue.StartProcess(within(t), spec.ProcessLaunch{Argv: []string{"sh", "-c", "echo $GUEST_PORT"}})
	if err != nil {
		t.Fatal(err)
	}
	said, _ := io.ReadAll(process.Stdout())
	if err := process.Wait(); err != nil || string(said) != "2222\n" {
		t.Errorf("%q, %v", said, err)
	}
	if _, err := (&NestedExecutor{Parent: ShellExecutor{}, Jump: NestedJump{Kind: JumpSSH}}).StartProcess(within(t), spec.ProcessLaunch{Argv: []string{"true"}}); err == nil || !strings.Contains(err.Error(), "missing host") {
		t.Errorf("without a host: %v", err)
	}
}

// TestACommandWithoutAPipeDoesNotRun: the process may open no more files, at each of the three pipes of a command. What it
// had opened is closed again.
func TestACommandWithoutAPipeDoesNotRun(t *testing.T) {
	const files = "/proc/self/fd"
	open := func() int {
		entries, err := os.ReadDir(files)
		if err != nil {
			t.Fatal(err)
		}
		return len(entries)
	}
	var free [6]int // the numbers that the next files get
	var held [6]*os.File
	for i := range held {
		f, err := os.Open(os.DevNull)
		if err != nil {
			t.Fatal(err)
		}
		free[i], held[i] = int(f.Fd()), f
	}
	for _, f := range held {
		_ = f.Close()
	}
	var limit unix.Rlimit
	if err := unix.Getrlimit(unix.RLIMIT_NOFILE, &limit); err != nil {
		t.Fatal(err)
	}
	restore := func() {
		if err := unix.Setrlimit(unix.RLIMIT_NOFILE, &limit); err != nil {
			t.Fatal(err)
		}
	}
	defer restore()
	before := open()
	for pipe, stdio := range []spec.Stdio{{}, {}, {In: strings.NewReader("")}} {
		few := limit
		few.Cur = uint64(free[2*pipe])
		if err := unix.Setrlimit(unix.RLIMIT_NOFILE, &few); err != nil {
			t.Fatal(err)
		}
		stdio.Out, stdio.Err = io.Discard, io.Discard
		exit, err := ShellExecutor{}.RunWith(t.Context(), "true", stdio)
		restore()
		if exit != -1 || !errors.Is(err, unix.EMFILE) {
			t.Errorf("without the pipe %d: exit %d, %v", pipe, exit, err)
		}
		if after := open(); after != before {
			t.Errorf("without the pipe %d: %d files are open, %d were", pipe, after, before)
		}
	}
}

// TestANestedVenueNeedsItsParent to reach it.
func TestANestedVenueNeedsItsParent(t *testing.T) {
	if exit, err := (&NestedExecutor{Jump: NestedJump{Kind: JumpContainerExec, Target: "web"}}).RunWith(t.Context(), "true", spec.Stdio{}); err == nil || exit != -1 {
		t.Errorf("exit %d, error %v", exit, err)
	}
}

// TestAFailureOfTheEngineIsAnError, also when the output is handed on: the command did not run, so it has no status.
func TestAFailureOfTheEngineIsAnError(t *testing.T) {
	venue := &NestedExecutor{Parent: sayingShell{says: "Error: creating temporary passwd file for container web"}, Jump: NestedJump{Kind: JumpContainerExec, Target: "web"}}
	var said strings.Builder
	if exit, err := RunAs(t.Context(), venue, "true", "", spec.Stdio{Err: &said}); err == nil || !IsContainerInfraResult(err.Error()) || !strings.Contains(said.String(), "passwd file") {
		t.Errorf("exit %d, error %v, said %q", exit, err, said.String())
	}
}

// sayingShell is a host whose container engine says this and fails.
type sayingShell struct {
	ShellExecutor
	says string
}

func (s sayingShell) RunWith(_ context.Context, _ string, stdio spec.Stdio) (int, error) {
	_, err := io.WriteString(stdio.Err, s.says)
	return 127, err
}
