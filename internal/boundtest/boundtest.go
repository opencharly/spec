// Package boundtest helps the tests of bounded commands judge what happened, and not how long it
// took. The time a command needs contains the time the host needs to schedule it, so a fixed limit
// measures the host.
package boundtest

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// left is half of what is left of the run's own time (`go test -timeout`), so the rest is there to
// clean up. limited is false in a run without a timeout.
func left(t *testing.T) (half time.Duration, limited bool) {
	t.Helper()
	end, limited := t.Deadline()
	return time.Until(end) / 2, limited
}

// Limit is the time a test gives to something that happens within moments, or never. No window
// decides the result: only a test that failed reaches the limit.
func Limit(t *testing.T) <-chan time.Time {
	t.Helper()
	half, limited := left(t)
	if !limited {
		return nil
	}
	return time.After(half)
}

// Until waits for a state that holds within moments, or never, under the same limit.
func Until(t *testing.T, never string, holds func() bool) {
	t.Helper()
	for limit := Limit(t); !holds(); {
		select {
		case <-limit:
			t.Fatal(never)
		case <-time.After(10 * time.Millisecond):
		}
	}
}

// CommandRunning reports whether a process whose command line equals cmdline is running.
func CommandRunning(t *testing.T, cmdline string) bool {
	t.Helper()
	paths, err := filepath.Glob("/proc/[0-9]*/cmdline")
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range paths {
		raw, err := os.ReadFile(p)
		if err != nil {
			continue
		}
		if strings.TrimRight(strings.ReplaceAll(string(raw), "\x00", " "), " ") == cmdline {
			return true
		}
	}
	return false
}

// LongSleep is a command that outlives any wait of a test, so only the stop sequence ends it in time.
// Its command line is that of no other run of these tests on the host. A failed test ends it with
// sudo's words before the kill.
func LongSleep(t *testing.T, seconds int, sudo ...string) string {
	t.Helper()
	command := fmt.Sprintf("sleep %d.%07d", seconds, os.Getpid())
	t.Cleanup(func() {
		if t.Failed() {
			argv := slices.Concat(sudo, []string{"pkill", "-KILL", "-x", "-f", command})
			if err := exec.Command(argv[0], argv[1:]...).Run(); err != nil {
				t.Logf("%s: %v", argv, err)
			}
		}
	})
	return command
}
