package exec

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"

	"github.com/opencharly/spec/proc"
	"github.com/opencharly/spec/spec"
)

// inputExecutor is a venue that runs a command with an input, as RunCapture runs one without.
type inputExecutor interface {
	runCaptureInput(ctx context.Context, script string, input io.Reader) (stdout, stderr string, exit int, err error)
}

// RunCaptureInputAs is RunCaptureAs with an input, which the command reads on its stdin up to its end; without one it is
// RunCaptureAs. The input may still be read when the call returns, so the caller ends it then. An input that cannot be
// read ends the command: it must not take a part for the whole.
func RunCaptureInputAs(ctx context.Context, ex spec.CheckExecutor, script string, name spec.Account, input io.Reader) (stdout, stderr string, exit int, err error) {
	if input == nil {
		return RunCaptureAs(ctx, ex, script, name)
	}
	as, script := asUser(ex, script, name, proc.SudoScriptInputLine)
	venue, ok := as.(inputExecutor)
	if !ok {
		return "", "", -1, fmt.Errorf("a venue of the type %T gives a command no input: %w", ex, errors.ErrUnsupported)
	}
	return venue.runCaptureInput(ctx, script, input)
}

func (s ShellExecutor) runCaptureInput(ctx context.Context, script string, input io.Reader) (string, string, int, error) {
	return captureInput(ctx, input, func(ctx context.Context) *exec.Cmd { return s.captureCmd(ctx, script) })
}

// The guest's shell gets the script as an argument, because the input has its stdin.
func (e *SSHExecutor) runCaptureInput(ctx context.Context, script string, input io.Reader) (string, string, int, error) {
	script, input = exportsFirst(e.Env, script, input)
	args := append(e.SSHBaseArgs(), "bash -c "+deployShellQuote(WithMachineVenuePreamble(script)))
	return captureInput(ctx, input, func(ctx context.Context) *exec.Cmd { return exec.CommandContext(ctx, "ssh", args...) })
}

// nestedShellArgument is nestedShellProbe for a script in the argument after it, which leaves stdin to the input.
const nestedShellArgument = `sh -c 'if command -v bash >/dev/null 2>&1; then exec bash -c "$0"; else exec sh -c "$0"; fi' `

func (n *NestedExecutor) runCaptureInput(ctx context.Context, script string, input io.Reader) (string, string, int, error) {
	parent, ok := n.Parent.(inputExecutor)
	if !ok {
		return "", "", -1, fmt.Errorf("a venue of the type %T gives a command no input: %w", n.Parent, errors.ErrUnsupported)
	}
	script, input = exportsFirst(n.Env, script, input)
	line, err := jumpCommand(n.Jump, nestedShellArgument+deployShellQuote(n.withPreamble(script)), false)
	if err != nil {
		return "", "", -1, err
	}
	return n.classified(parent.runCaptureInput(ctx, line, input))
}

// captureInput captures the command that build makes, and copies input to its stdin while it runs. It does not wait for
// input when the command has ended.
func captureInput(ctx context.Context, input io.Reader, build func(context.Context) *exec.Cmd) (string, string, int, error) {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	cmd := build(ctx)
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return "", "", -1, err
	}
	unread := make(chan error, 1)
	go func() {
		read := &readError{Reader: input}
		_, _ = io.Copy(stdin, read) // a command that ends before its input does has said so with its status
		if read.err != nil {
			unread <- fmt.Errorf("read the input of the command: %w", read.err)
			cancel()
			return
		}
		_ = stdin.Close()
	}()
	stdout, stderr, exit, err := runCaptureBound(cmd)
	select {
	case broken := <-unread:
		return stdout, stderr, -1, broken
	default:
		return stdout, stderr, exit, err
	}
}

// readError keeps the error that ended its Reader, the end of the input excepted.
type readError struct {
	io.Reader
	err error
}

func (r *readError) Read(p []byte) (int, error) {
	n, err := r.Reader.Read(p)
	if err != nil && !errors.Is(err, io.EOF) {
		r.err = err
	}
	return n, err
}

// captureCmd is the command that runs script for a capture.
func (s ShellExecutor) captureCmd(ctx context.Context, script string) *exec.Cmd {
	if s.MachineVenue {
		script = s.withPreamble(script)
	}
	cmd := exec.CommandContext(ctx, "bash", "-c", script)
	cmd.Env = append(os.Environ(), proc.EnvMapToPairs(s.Env)...)
	return cmd
}
