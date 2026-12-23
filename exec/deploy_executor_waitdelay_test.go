package exec

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// A ctx-bounded command whose child BACKGROUNDS a grandchild that inherits the
// stdout pipe and outlives the parent is the canonical CommandContext
// lingering-grandchild hang: at the deadline the DEFAULT cancel SIGKILLs only the
// direct child (bash), the backgrounded grandchild survives holding the pipe open,
// and Cmd.Wait() blocks until the grandchild exits — the 40-min check-live wedge a
// hung `podman exec` probe produced. runCaptureCmd's process-group kill must take
// the grandchild down with the parent so RunCapture returns at the deadline.
func TestRunCapture_LingeringGrandchildDoesNotHang(t *testing.T) {
	// `sleep 60 &` backgrounds a grandchild in bash's process group that inherits
	// stdout; bash then blocks on the foreground `sleep 60`. Without the group-kill,
	// killing bash orphans the backgrounded sleep, it keeps the stdout pipe open, and
	// Cmd.Wait() blocks until it ends. With it the whole group dies.
	if elapsed := captureHeldOpen(t, 500*time.Millisecond, "sleep 60 & sleep 60"); elapsed >= holderLife {
		t.Fatalf("RunCapture took %v — it waited for the lingering grandchild to end", elapsed)
	}
}

// holderLife is how long the processes of these tests hold the output pipe. A call that returns
// earlier did not wait for them, however busy the host is.
const holderLife = 60 * time.Second

// captureHeldOpen runs script with a deadline and returns how long the call took.
func captureHeldOpen(t *testing.T, deadline time.Duration, script string) time.Duration {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), deadline)
	defer cancel()
	start := time.Now()
	_, _, _, _ = ShellExecutor{}.RunCapture(ctx, script)
	return time.Since(start)
}

// The double-fork-escape safety net: a grandchild that detaches into its OWN
// session (setsid) escapes the process-group kill, so ONLY WaitDelay can bound the
// wait. Shrink the delay so the test doesn't wall-wait the production 10s.
func TestRunCapture_DoubleForkEscapeBoundedByWaitDelay(t *testing.T) {
	orig := captureGrace
	captureGrace = 500 * time.Millisecond
	defer func() { captureGrace = orig }()

	// setsid detaches the grandchild into a new session/group (escaping the group kill)
	// while still inheriting the stdout pipe.
	if elapsed := captureHeldOpen(t, 300*time.Millisecond, "setsid sleep 60 & sleep 60"); elapsed >= holderLife {
		t.Fatalf("RunCapture took %v — WaitDelay did not bound the double-fork-escape wait", elapsed)
	}
}

// D-PROTO-8: RunCapture asks the work to stop before it ends it. The command here is sudo's
// shape: it relays SIGTERM to a command it runs in a session of its own, which the group's
// signals never reach. Only a SIGTERM first lets the relay stop that command; an immediate
// SIGKILL ends the relay before it relays anything.
func TestRunCapture_AsksTheWorkToStopBeforeEndingIt(t *testing.T) {
	orig := captureGrace
	captureGrace = 2 * time.Second
	defer func() { captureGrace = orig }()

	stopped := filepath.Join(t.TempDir(), "command-stopped")
	ctx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
	defer cancel()
	_, _, _, _ = ShellExecutor{}.RunCapture(ctx, fmt.Sprintf(`setsid sh -c 'trap "kill \$s; touch %s; exit 0" TERM; sleep 20 & s=$!; wait' &
kid=$!
trap 'kill -TERM $kid; wait $kid; exit 143' TERM
wait $kid`, stopped))
	if _, err := os.Stat(stopped); err != nil {
		t.Fatalf("the relayed command was never asked to stop: %v", err)
	}
}
