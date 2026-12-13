package proc

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"
)

// CallGrace is the cancellation grace D-PROTO-8 declares for a call (`#CallHeader.grace`,
// default `10s`: the stop timeout podman gives a container).
const CallGrace = 10 * time.Second

// killGroup signals a process group; a test substitutes it to observe the signals a stop
// sequence sends.
var killGroup = func(pgid int, sig syscall.Signal) error { return syscall.Kill(-pgid, sig) }

// Stop is the D-PROTO-8 cancellation sequence for one child process: when the child's context
// ends, the child is asked to stop (SIGTERM), gets the grace, and whatever is left is then ended
// (SIGKILL). WaitDelay is the same grace, so a descendant that escaped the kill — a sudo'd
// command runs in a session of its own — and still holds the child's output pipes cannot keep
// the caller waiting: os/exec closes the pipes once the grace has passed, and the call returns
// by its deadline plus its grace.
//
// The child runs in its own process group and the sequence addresses that whole group, so a
// shell and every command it started are asked to stop together. The group's id is the child's
// pid. The child is not reaped until the sequence is over (Wait waits with WNOWAIT first): an
// exited, unreaped child keeps its pid, so no signal of the sequence can reach a process that
// later receives that id. When the child exits and members of its group are left, Wait waits
// out the grace for the SIGKILL; when none is left, the sequence ends without one.
//
// Every child leads its own process group, so D-PROTO-8's ending reaches everything the work
// started on any cancellation, deadline or not. A child whose stdin is the caller's controlling
// terminal, while the caller is that terminal's foreground group, becomes the terminal's
// foreground group (SysProcAttr.Foreground), the way a shell runs a job: it reads the terminal
// and receives the terminal's signals (Ctrl-C) itself. When it is done, Wait hands the terminal
// back to the caller's group.
type Stop struct {
	cmd    *exec.Cmd
	grace  time.Duration
	killed chan struct{} // closed once the SIGKILL is sent
	tty    *os.File      // the controlling terminal handed to the child, given back by Wait

	mu     sync.Mutex
	timer  *time.Timer // the grace, armed by the cancellation
	ended  bool        // no signal is sent once set
	onStop func(pid int)
}

// Bind arms the stop sequence on cmd, which must be built with exec.CommandContext: the
// context's end starts the sequence. Run (or Start and then Wait) the child through the
// returned Stop, never through cmd itself, so the child stays unreaped until the sequence ends.
func Bind(cmd *exec.Cmd, grace time.Duration) *Stop {
	s := &Stop{cmd: cmd, grace: grace, killed: make(chan struct{})}
	if cmd.SysProcAttr == nil {
		cmd.SysProcAttr = &syscall.SysProcAttr{}
	}
	cmd.SysProcAttr.Setpgid = true
	if tty, ok := cmd.Stdin.(*os.File); ok && isForegroundTerminal(tty) {
		cmd.SysProcAttr.Foreground = true
		cmd.SysProcAttr.Ctty = 0 // the child's stdin
		s.tty = tty
	}
	cmd.Cancel = func() error {
		s.mu.Lock()
		defer s.mu.Unlock()
		return s.begin()
	}
	cmd.WaitDelay = grace
	return s
}

// OnStop registers fn to run when the context ends, before the first signal: the instant a
// caller can still observe the child as the bound found it (for kill evidence).
func (s *Stop) OnStop(fn func(pid int)) { s.onStop = fn }

// Run starts the child and waits for it under the stop sequence.
func (s *Stop) Run() error {
	if err := s.cmd.Start(); err != nil {
		return err
	}
	return s.Wait()
}

// Output runs the child and returns its standard output, as exec.Cmd.Output does.
func (s *Stop) Output() ([]byte, error) {
	if s.cmd.Stdout != nil {
		return nil, errors.New("exec: Stdout already set")
	}
	var stdout bytes.Buffer
	s.cmd.Stdout = &stdout
	captureErr := s.cmd.Stderr == nil
	var stderr bytes.Buffer
	if captureErr {
		s.cmd.Stderr = &stderr
	}
	err := s.Run()
	if err != nil && captureErr {
		var ee *exec.ExitError
		if errors.As(err, &ee) {
			ee.Stderr = stderr.Bytes()
		}
	}
	return stdout.Bytes(), err
}

// Wait waits for a started child to exit without reaping it, so its pid — the group's id —
// stays its own. A cancelled child whose group still has members waits out the grace for the
// SIGKILL; otherwise the pending grace is dropped. The sequence then ends, and cmd.Wait reaps
// the child and collects its output.
func (s *Stop) Wait() error {
	if err := waitExitedUnreaped(s.cmd.Process.Pid); err != nil {
		return errors.Join(fmt.Errorf("wait for child %d: %w", s.cmd.Process.Pid, err), s.cmd.Wait())
	}
	s.mu.Lock()
	if s.timer != nil && !s.ended && groupHasOtherMembers(s.cmd.Process.Pid) {
		s.mu.Unlock()
		<-s.killed
		s.mu.Lock()
	} else if s.timer != nil {
		s.timer.Stop()
	}
	s.ended = true
	s.mu.Unlock()
	err := s.cmd.Wait()
	if s.tty != nil {
		err = errors.Join(err, takeForeground(s.tty))
	}
	return err
}

// begin asks the child to stop and arms the grace, at whose end kill ends what is left.
// Callers hold s.mu.
func (s *Stop) begin() error {
	if s.ended || s.cmd.Process == nil {
		return nil
	}
	if s.onStop != nil {
		s.onStop(s.cmd.Process.Pid)
	}
	s.timer = time.AfterFunc(s.grace, s.kill)
	return s.signal(syscall.SIGTERM)
}

// kill is the end of the grace: it sends SIGKILL to whatever is left and ends the sequence.
func (s *Stop) kill() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.ended {
		return
	}
	if err := s.signal(syscall.SIGKILL); err != nil && !errors.Is(err, syscall.ESRCH) {
		fmt.Fprintf(os.Stderr, "end the process group of child %d: %v\n", s.cmd.Process.Pid, err)
	}
	s.ended = true
	close(s.killed)
}

// signal sends sig to the child's process group. Callers hold s.mu, and the child is not yet
// reaped.
func (s *Stop) signal(sig syscall.Signal) error {
	return killGroup(s.cmd.Process.Pid, sig)
}

// isForegroundTerminal reports whether f is this process's controlling terminal and this
// process's group is its foreground group: only then may a child be handed the terminal.
func isForegroundTerminal(f *os.File) bool {
	var pgrp int32
	_, _, errno := syscall.Syscall(syscall.SYS_IOCTL, f.Fd(), syscall.TIOCGPGRP, uintptr(unsafe.Pointer(&pgrp)))
	return errno == 0 && int(pgrp) == syscall.Getpgrp()
}

// takeForeground makes this process's group the foreground group of terminal f again. A
// background group that sets the foreground group is sent SIGTTOU, so it is ignored for the call.
func takeForeground(f *os.File) error {
	signal.Ignore(syscall.SIGTTOU)
	defer signal.Reset(syscall.SIGTTOU)
	pgrp := int32(syscall.Getpgrp())
	if _, _, errno := syscall.Syscall(syscall.SYS_IOCTL, f.Fd(), syscall.TIOCSPGRP, uintptr(unsafe.Pointer(&pgrp))); errno != 0 {
		return fmt.Errorf("give the terminal back to process group %d: %w", pgrp, errno)
	}
	return nil
}

// waitExitedUnreaped blocks until process pid exits and leaves it unreaped (waitid with
// WNOWAIT), so its pid stays allocated until cmd.Wait reaps it.
func waitExitedUnreaped(pid int) error {
	const pPID = 1     // idtype P_PID
	var info [128]byte // siginfo_t
	for {
		_, _, errno := syscall.Syscall6(syscall.SYS_WAITID, pPID, uintptr(pid), uintptr(unsafe.Pointer(&info[0])), syscall.WEXITED|syscall.WNOWAIT, 0, 0)
		if errno == 0 {
			return nil
		}
		if errno != syscall.EINTR {
			return errno
		}
	}
}

// groupHasOtherMembers reports whether a process other than the group's leader, one that can
// still run, belongs to process group pgid. A dead process its parent has not collected yet
// (state Z or X) does not count. The leader is exited and unreaped, so pgid still names this group. A
// process table that cannot be listed counts as members left, so the sequence keeps its
// SIGKILL.
func groupHasOtherMembers(pgid int) bool {
	stats, err := filepath.Glob("/proc/[0-9]*/stat")
	if err != nil {
		return true
	}
	leader := strconv.Itoa(pgid)
	for _, path := range stats {
		data, err := os.ReadFile(path)
		if err != nil {
			continue // the process ended while the table was read
		}
		// stat is "pid (comm) state ppid pgrp …"; comm may hold spaces and parentheses.
		end := bytes.LastIndexByte(data, ')')
		pid, _, found := strings.Cut(string(data), " ")
		if end < 0 || !found {
			continue
		}
		fields := strings.Fields(string(data[end+1:]))
		if len(fields) >= 3 && fields[0] != "Z" && fields[0] != "X" && fields[2] == leader && pid != leader {
			return true
		}
	}
	return false
}

// shutdownSignals is the close-driven entry to the same sequence: after the caller's polite
// stage, the group is asked to stop, gets the grace, and is ended; it returns once done (the
// caller's own reaping) is closed.
func shutdownSignals(cmd *exec.Cmd, grace time.Duration, done <-chan struct{}) {
	s := &Stop{cmd: cmd, grace: grace, killed: make(chan struct{})}
	s.mu.Lock()
	_ = s.begin()
	s.mu.Unlock()
	<-done
	s.mu.Lock()
	if s.timer != nil {
		s.timer.Stop()
	}
	s.ended = true
	s.mu.Unlock()
}
