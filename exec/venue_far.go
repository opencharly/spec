package exec

import (
	"bytes"
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"strconv"
	"strings"

	"github.com/opencharly/spec/proc"
	"github.com/opencharly/spec/spec"
)

// farShell runs commands in a shell that a program of this machine reaches, `ssh` or a container engine. That program is
// not the command: its end is not the end of the command, a signal does not get past it, and its status may be its own.
// So the shell itself says when a command starts and how it ended, and a command that is cut is ended where it runs.
type farShell struct {
	// carry runs line in the shell, with the streams of stdio, and ends with ctx.
	carry func(ctx context.Context, line string, stdio spec.Stdio) (int, error)
	// failure is the error of the program when it did not get as far as the shell.
	failure func(exit int, said string) error
}

// farScript is what the shell runs. It says its process group first. It reads the script then, which is in no command
// line, and runs it when it is told to: a caller that is gone by then leaves nothing behind. Last it says the status.
// %[1]s is a word that nothing else says, and %[2]s is what gives the script its stdin. It is one line, so the lines of
// the script have their own numbers.
const farScript = `read -r charly_shell </proc/$$/stat; set -- ${charly_shell##*) }; ` +
	`printf '%[1]s started %%s\n' "$3" >&2 && read -r charly_size && ` +
	`charly_script=$(dd bs="$charly_size" count=1 iflag=fullblock status=none) && read -r charly_shell || exit; ` +
	`set --; trap : TERM; (eval "$charly_script"%[2]s); charly_shell=$?; ` +
	`printf '%[1]s ended %%s\n' "$charly_shell" >&2; exit "$charly_shell"`

// farLeft says whether a process of a group can still run. One that has ended, and that nobody has asked about, cannot.
const farLeft = `for f in /proc/[0-9]*/stat; do
	read -r s <"$f" || continue
	set -- ${s##*) }
	case "$3 $1" in "%[1]d Z" | "%[1]d X") ;; "%[1]d "*) echo some; exit ;; esac
done; echo none`

// farSaid is how much is kept of what the program says before the shell does.
const farSaid = 64 << 10

// farEnd is how the program that reaches the shell ended.
type farEnd struct {
	exit int
	err  error
}

// run is RunWith in the shell.
func (f farShell) run(call context.Context, script string, stdio spec.Stdio) (int, error) {
	call, ended := proc.UntilSignal(call)
	defer ended()
	ctx, hangUp := context.WithCancel(context.WithoutCancel(call)) // it reaches the command until that has ended
	defer hangUp()
	broken := make(chan error, 3) // one for each stream
	fail := func(err error) { broken <- err }
	words := &farWords{word: "charly-" + rand.Text(), to: untilBroken(stdio.Err, fail), started: make(chan int, 1), ended: make(chan int, 1)}
	input, send := io.Pipe()
	noInput := " </dev/null"
	if stdio.In != nil {
		noInput = ""
	}
	streams := spec.Stdio{In: input, Out: untilBroken(stdio.Out, fail), Err: words}
	var end farEnd
	gone := make(chan struct{})
	go func() {
		end.exit, end.err = f.carry(ctx, fmt.Sprintf(farScript, words.word, noInput), streams)
		_ = input.Close()
		words.finish()
		close(gone)
	}()
	group := 0
	select {
	case group = <-words.started:
	case <-gone:
		return f.neverRan(end, words)
	case <-call.Done():
		hangUp()
		<-gone
		return -1, cutOff(call)
	}
	if group <= 1 { // a signal to it would reach more than the command
		hangUp()
		<-gone
		return -1, fmt.Errorf("the shell of the command is in the process group %d, which is not its own", group)
	}
	go giveScript(send, script, stdio.In, fail)

	var why error
	select {
	case <-gone:
		return words.status(end)
	case why = <-broken:
	case <-call.Done():
		if exit, ended := words.hasEnded(); ended { // something that it left behind holds its output
			hangUp()
			<-gone
			if exit == 0 {
				return -1, exec.ErrWaitDelay
			}
			return exit, nil
		}
		why = cutOff(call)
	}
	left := f.end(ctx, group, gone)
	hangUp()
	<-gone
	return -1, errors.Join(why, left)
}

// giveScript sends the script, the word to run it, and then the input of the command. An input that breaks has no end
// here: the command would take what it has for the whole.
func giveScript(to io.WriteCloser, script string, input io.Reader, fail func(error)) {
	script += "\n"                                             // so there is a byte of it
	_, _ = fmt.Fprintf(to, "%d\n%srun\n", len(script), script) // a shell that ends before its input does has said so
	if input != nil {
		read := &readError{Reader: input}
		_, _ = io.Copy(to, read)
		if read.err != nil {
			fail(fmt.Errorf("read the input of the command: %w", read.err))
			return
		}
	}
	_ = to.Close()
}

// end is the stop sequence of D-PROTO-8 for a process group on the far side. gone is closed when the program that
// reached the command has ended.
func (f farShell) end(ctx context.Context, group int, gone <-chan struct{}) error {
	grace, cancel := context.WithTimeout(ctx, captureGrace)
	defer cancel()
	err := f.tell(grace, fmt.Sprintf("kill -TERM -%d; echo asked", group), "asked")
	if err != nil {
		return fmt.Errorf("the command may go on: %w", err)
	}
	select {
	case <-gone:
		if err := f.tell(grace, fmt.Sprintf(farLeft, group), "none"); err == nil {
			return nil
		}
		<-grace.Done()
	case <-grace.Done():
	}
	last, cancel := context.WithTimeout(ctx, captureGrace)
	defer cancel()
	if err := f.tell(last, fmt.Sprintf("kill -KILL -%d; echo ended", group), "ended"); err != nil {
		return fmt.Errorf("the command may go on: %w", err)
	}
	return nil
}

// tell runs a script that answers with a word. The status alone would not say that the shell was reached.
func (f farShell) tell(ctx context.Context, script, want string) error {
	var out, says bytes.Buffer
	exit, err := f.carry(ctx, script, spec.Stdio{Out: &out, Err: &says})
	if got := strings.TrimSpace(out.String()); err == nil && got != want {
		err = fmt.Errorf("its venue answers %q with the status %d: %s", got, exit, spec.TrimPreview(says.String()))
	}
	return err
}

// neverRan is the error of a command whose shell did not say that it was there.
func (f farShell) neverRan(end farEnd, words *farWords) (int, error) {
	if end.err != nil {
		return -1, end.err
	}
	return -1, f.failure(end.exit, spec.TrimPreview(string(words.said)))
}

func cutOff(call context.Context) error {
	return fmt.Errorf("the command was cut off: %w", context.Cause(call))
}

// farWords takes the words of the shell out of its stderr, and hands on the rest to the writer to.
type farWords struct {
	word    string
	to      io.Writer
	started chan int // the process group
	ended   chan int // the status
	ran     bool     // the first word was there
	over    bool     // and the last one
	held    []byte   // the end of what was written, which may be the beginning of a word
	said    []byte   // what stood before the first word
}

func (w *farWords) Write(p []byte) (int, error) {
	if w.over {
		return len(p), nil
	}
	w.held = append(w.held, p...)
	for !w.over {
		at := bytes.Index(w.held, []byte(w.word))
		if at < 0 {
			w.handOn(len(w.held) - beginningOf(w.word, w.held))
			return len(p), nil
		}
		w.handOn(at)
		line, _, whole := bytes.Cut(w.held, []byte("\n"))
		if !whole {
			return len(p), nil
		}
		w.held = w.held[len(line)+1:]
		_, number, _ := strings.Cut(strings.TrimPrefix(string(line), w.word+" "), " ")
		n, _ := strconv.Atoi(number)
		if w.over = w.ran; w.over {
			w.held = nil // what follows is not of the command
			w.ended <- n
		} else {
			w.ran = true
			w.started <- n
		}
	}
	return len(p), nil
}

// finish hands on what is held when nothing more comes.
func (w *farWords) finish() {
	if !w.over {
		w.handOn(len(w.held))
	}
}

// handOn hands on the first n bytes that are held.
func (w *farWords) handOn(n int) {
	if !w.ran {
		w.said = append(w.said, w.held[:min(n, farSaid-len(w.said))]...)
	}
	if w.to != nil && n > 0 {
		_, _ = w.to.Write(w.held[:n])
	}
	w.held = w.held[n:]
}

// beginningOf is how much of word stands at the end of text.
func beginningOf(word string, text []byte) int {
	n := min(len(word)-1, len(text))
	for !strings.HasPrefix(word, string(text[len(text)-n:])) {
		n--
	}
	return n
}

func (w *farWords) hasEnded() (exit int, ended bool) {
	select {
	case exit = <-w.ended:
		return exit, true
	default:
		return 0, false
	}
}

// status is the one that the shell said, whatever that of the program is that reached it: `nerdctl` has 1 for each
// command that fails.
func (w *farWords) status(end farEnd) (int, error) {
	exit, ended := w.hasEnded()
	switch {
	case end.err != nil:
		return -1, end.err
	case !ended:
		return -1, fmt.Errorf("the connection to the command ended with the status %d before the command said its own", end.exit)
	}
	return exit, nil
}
