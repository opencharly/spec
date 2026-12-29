package exec

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
	"sync/atomic"
	"syscall"
	"time"

	"golang.org/x/sys/unix"

	"github.com/opencharly/spec/proc"
	"github.com/opencharly/spec/spec"
)

// RunAs is ex.RunWith as the venue's user name; an empty name is the user the venue runs commands as (D-VERB-3). A
// container's engine runs the command as that user itself, so the image needs no sudo. Everywhere else the session
// changes to it with `sudo -n`, and a venue that does not allow that fails the command. The variables of a ShellExecutor
// go along: sudo is told their names, and has their values from the environment.
func RunAs(ctx context.Context, ex spec.DeployExecutor, script string, name spec.Account, stdio spec.Stdio) (exit int, err error) {
	sudoLine := proc.SudoScriptLine
	if stdio.In != nil {
		sudoLine = proc.SudoScriptInputLine
	}
	ex, script = asUser(ex, script, name, sudoLine)
	return ex.RunWith(ctx, script, stdio)
}

// RunWith runs script in a shell of this machine.
func (s ShellExecutor) RunWith(ctx context.Context, script string, stdio spec.Stdio) (int, error) {
	if s.MachineVenue {
		script = s.withPreamble(script)
	}
	return runBound(ctx, stdio, func(ctx context.Context) *exec.Cmd {
		cmd := exec.CommandContext(ctx, "bash", "-c", script)
		cmd.Env = append(os.Environ(), proc.EnvMapToPairs(s.Env)...)
		return cmd
	})
}

// RunWith runs script on the guest. The guest's shell gets the script as an argument when the input has its stdin, and
// on its stdin otherwise, where it may be longer than an argument.
func (e *SSHExecutor) RunWith(ctx context.Context, script string, stdio spec.Stdio) (int, error) {
	script = WithMachineVenuePreamble(script)
	return runBound(ctx, stdio, func(ctx context.Context) *exec.Cmd {
		if stdio.In != nil {
			return exec.CommandContext(ctx, "ssh", append(e.SSHBaseArgs(), "bash -c "+deployShellQuote(script))...)
		}
		cmd := exec.CommandContext(ctx, "ssh", append(e.SSHBaseArgs(), "bash", "-s")...)
		cmd.Stdin = strings.NewReader(withoutInput(script))
		return cmd
	})
}

// withoutInput is a script for a shell that reads it on its stdin, and whose commands must not: one that did would take
// the lines after it. The shell reads the whole of it as one word, and then runs it line by line, as it does a file.
func withoutInput(script string) string { return "eval " + deployShellQuote(script) + " </dev/null\n" }

// RunWith runs script behind the jump. A failure of the container engine itself is an error.
func (n *NestedExecutor) RunWith(ctx context.Context, script string, stdio spec.Stdio) (int, error) {
	if n.Parent == nil {
		return -1, errors.New("NestedExecutor: nil Parent")
	}
	jump, err := n.jump(ctx, false)
	if err != nil {
		return -1, err
	}
	var line string
	if stdio.In != nil {
		line, err = jumpCommand(jump, nestedShellProbe+deployShellQuote(n.withPreamble(script)), false)
	} else {
		line, err = n.prepareJump(jump, script, false /*root*/)
	}
	if err != nil {
		return -1, err
	}
	said := &beginning{Writer: stdio.Err}
	stdio.Err = said
	exit, err := n.Parent.RunWith(ctx, line, stdio)
	if err != nil {
		return exit, err
	}
	return exit, n.engineFailure(exit, string(said.kept))
}

// beginning hands on what is written to it and keeps the first of it, where a container engine that could not start the
// command says so.
type beginning struct {
	io.Writer
	kept []byte
}

// beginningSize is how much of it that is: an engine says it in a few lines, and a command may say anything for hours.
const beginningSize = 64 << 10

func (b *beginning) Write(p []byte) (int, error) {
	b.kept = append(b.kept, p[:min(len(p), beginningSize-len(b.kept))]...)
	if b.Writer == nil {
		return len(p), nil
	}
	return b.Writer.Write(p)
}

// captured is the output of run as text.
func captured(run func(spec.Stdio) (int, error)) (stdout, stderr string, exit int, err error) {
	var out, errw bytes.Buffer
	exit, err = run(spec.Stdio{Out: &out, Err: &errw})
	return out.String(), errw.String(), exit, err
}

// captureGrace is the D-PROTO-8 grace a ctx-bound command gets: at the deadline the command's
// process group is asked to stop, and whatever is left (or still holds the output pipes) is
// ended once the grace has passed (proc.Bind). A var (not const) only so tests can shrink it
// to exercise the escape path without a 10s wall wait.
var captureGrace = proc.CallGrace

// runBound runs the command that build makes under the D-PROTO-8 stop sequence. A check `command:` probe execs
// `podman exec`, which forks conmon + the in-container process; ending only the direct child at the deadline would leave
// those holding the output pipes, and Wait would block on them for as long as they live. The sequence addresses the
// whole group, and the grace bounds the wait for output that something it left behind may still write (outputPipe). It
// copies the input to the command while that runs, and does not wait for input when the command has ended. A stream that
// breaks ends the command, and its error is the result. So is the end of the call for a command that it cuts: ssh catches
// the signal, and answers a status of its own.
func runBound(call context.Context, stdio spec.Stdio, build func(context.Context) *exec.Cmd) (int, error) {
	ctx, cancel := context.WithCancel(call)
	defer cancel()
	cmd := build(ctx)
	broken := make(chan error, 3) // one for each stream
	fail := func(err error) {
		broken <- err
		cancel()
	}
	out, err := outputTo(stdio.Out, fail)
	if err != nil {
		return -1, err
	}
	errw, err := outputTo(stdio.Err, fail)
	if err != nil {
		return -1, errors.Join(err, out.end(time.Now()))
	}
	if stdio.Out != nil {
		cmd.Stdout = out.command
	}
	if stdio.Err != nil {
		cmd.Stderr = errw.command
	}
	if stdio.In != nil {
		stdin, err := cmd.StdinPipe()
		if err != nil {
			return -1, errors.Join(err, out.end(time.Now()), errw.end(time.Now()))
		}
		go func() {
			read := &readError{Reader: stdio.In}
			_, _ = io.Copy(stdin, read) // a command that ends before its input does has said so with its status
			if read.err != nil {
				fail(fmt.Errorf("read the input of the command: %w", read.err))
				return
			}
			_ = stdin.Close()
		}()
	}
	stop := proc.Bind(cmd, captureGrace)
	var cut time.Time // when the command was asked to stop
	stop.OnStop(func(int) { cut = time.Now() })
	exit, err := exitOf(stop.Run())
	wasCut := !cut.IsZero()
	if !wasCut {
		cut = time.Now()
	}
	until := cut.Add(captureGrace)
	if held := errors.Join(out.end(until), errw.end(until)); exit == 0 && held != nil {
		exit, err = -1, held
	}
	select {
	case err := <-broken:
		return -1, err
	default:
	}
	if err == nil && exit != 0 && wasCut {
		return -1, fmt.Errorf("the command was cut off: %w", context.Cause(call))
	}
	return exit, err
}

// outputPipe is one output of a command, which goes on to a writer as the command writes it. A writer may be slow, so
// what the command wrote before it ended is handed on however long that takes. Beyond that, the pipe is read until the
// time that end has: a program that the command left behind may hold it for as long as it lives.
type outputPipe struct {
	*os.File              // our end
	command  *os.File     // that of the command
	left     atomic.Int64 // what was in the pipe when the command had ended: more of its output there cannot be
	done     chan error
}

// outputTo is a pipe whose content goes to w. A write that fails is told to fail. A command whose output has no writer
// does not get the pipe.
func outputTo(w io.Writer, fail func(error)) (*outputPipe, error) {
	ours, command, err := os.Pipe()
	if err != nil {
		return nil, err
	}
	o := &outputPipe{File: ours, command: command, done: make(chan error, 1)}
	go func() {
		_, err := io.Copy(&handedOn{Writer: w, fail: fail}, struct{ io.Reader }{o})
		o.done <- errors.Join(err, ours.Close())
	}()
	return o, nil
}

// end is called when the command has ended, and waits for the last of its output. It is an error when something still
// holds the pipe at the time until.
func (o *outputPipe) end(until time.Time) error {
	closed := o.command.Close()
	o.left.Store(int64(o.waiting()))
	_ = o.SetReadDeadline(until) // it fails when the copy has ended, and closed the pipe
	return errors.Join(<-o.done, closed)
}

func (o *outputPipe) Read(p []byte) (int, error) {
	n, err := o.File.Read(p)
	if errors.Is(err, os.ErrDeadlineExceeded) {
		return o.rest(p)
	}
	return n, err
}

// rest reads what is in the pipe, without waiting for more, and no more than the command can have written: that is what
// the pipe held when it ended, or what it holds now, where that is less. A program that this process starts has a copy of
// the pipe until it runs, so rest looks when none is being started.
func (o *outputPipe) rest(p []byte) (int, error) {
	syscall.ForkLock.RLock()
	defer syscall.ForkLock.RUnlock()
	left := min(int(o.left.Load()), o.waiting())
	n := -1                   // so it stays when there is nothing to read
	raw, _ := o.SyscallConn() // only a nil file has none, and Control fails for a closed one
	_ = raw.Control(func(fd uintptr) { n, _ = unix.Read(int(fd), p[:min(len(p), max(1, left))]) })
	switch {
	case n == 0:
		return 0, io.EOF
	case left <= 0: // a program that the command left behind holds the pipe
		return 0, exec.ErrWaitDelay
	}
	o.left.Store(int64(left - n))
	return n, nil
}

// waiting is how much there is to read in the pipe.
func (o *outputPipe) waiting() (n int) {
	raw, _ := o.SyscallConn() // only a nil file has none, and Control fails for a closed one
	_ = raw.Control(func(fd uintptr) { n, _ = unix.IoctlGetInt(int(fd), unix.TIOCINQ) })
	return n
}

// handedOn is an output of a command. The first write that fails is the last one: the copy to it ends there.
type handedOn struct {
	io.Writer
	fail func(error)
}

func (h *handedOn) Write(p []byte) (int, error) {
	n, err := h.Writer.Write(p)
	if err != nil {
		h.fail(fmt.Errorf("write the output of the command: %w", err))
	}
	return n, err
}

// readError keeps the error that ended its Reader, the end of the input excepted.
type readError struct {
	io.Reader
	err error
}

func (r *readError) Read(p []byte) (int, error) {
	n, err := r.Reader.Read(p)
	if !errors.Is(err, io.EOF) {
		r.err = err
	}
	return n, err
}
