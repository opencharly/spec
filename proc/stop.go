package proc

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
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
// A child whose stdin is a terminal keeps the caller's process group, which terminal job
// control needs (a background group reading the terminal is stopped by SIGTTIN), so its
// sequence addresses the child alone.
type Stop struct {
	cmd    *exec.Cmd
	grace  time.Duration
	group  bool
	killed chan struct{} // closed once the SIGKILL is sent

	mu     sync.Mutex
	timer  *time.Timer // the grace, armed by the cancellation
	ended  bool        // no signal is sent once set
	onStop func(pid int)
}

// Bind arms the stop sequence on cmd, which must be built with exec.CommandContext: the
// context's end starts the sequence. Run (or Start and then Wait) the child through the
// returned Stop, never through cmd itself, so the child stays unreaped until the sequence ends.
func Bind(cmd *exec.Cmd, grace time.Duration) *Stop {
	s := &Stop{cmd: cmd, grace: grace, killed: make(chan struct{}), group: !stdinIsTerminal(cmd)}
	if s.group {
		if cmd.SysProcAttr == nil {
			cmd.SysProcAttr = &syscall.SysProcAttr{}
		}
		cmd.SysProcAttr.Setpgid = true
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
	if s.timer != nil && !s.ended && s.group && groupHasOtherMembers(s.cmd.Process.Pid) {
		s.mu.Unlock()
		<-s.killed
		s.mu.Lock()
	} else if s.timer != nil {
		s.timer.Stop()
	}
	s.ended = true
	s.mu.Unlock()
	return s.cmd.Wait()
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

// signal sends sig to the child's group, or to the child alone when it keeps the caller's
// group. Callers hold s.mu, and the child is not yet reaped.
func (s *Stop) signal(sig syscall.Signal) error {
	if s.group {
		return killGroup(s.cmd.Process.Pid, sig)
	}
	return s.cmd.Process.Signal(sig)
}

// stdinIsTerminal reports whether cmd's stdin is a terminal device.
func stdinIsTerminal(cmd *exec.Cmd) bool {
	f, ok := cmd.Stdin.(*os.File)
	if !ok || f == nil {
		return false
	}
	var t syscall.Termios
	_, _, errno := syscall.Syscall(syscall.SYS_IOCTL, f.Fd(), syscall.TCGETS, uintptr(unsafe.Pointer(&t)))
	return errno == 0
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

// groupHasOtherMembers reports whether a process other than the group's leader still belongs
// to process group pgid. The leader is exited and unreaped, so pgid still names this group. A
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
		if len(fields) >= 3 && fields[2] == leader && pid != leader {
			return true
		}
	}
	return false
}

// shutdownSignals is the close-driven entry to the same sequence: after the caller's polite
// stage, the group is asked to stop, gets the grace, and is ended; it returns once done (the
// caller's own reaping) is closed.
func shutdownSignals(cmd *exec.Cmd, grace time.Duration, done <-chan struct{}) {
	s := &Stop{cmd: cmd, grace: grace, group: true, killed: make(chan struct{})}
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
