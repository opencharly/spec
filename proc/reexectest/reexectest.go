// Package reexectest lets a test observe every execution of its own test binary without
// recursing. A `go test` binary started with charly arguments ignores them and re-runs its whole
// suite, so a test that reaches an exec of the running binary (proc.RunCharlySubcommand, a build
// from the running charly) would recurse; with Record at the top of TestMain such a child
// appends its arguments to a log and exits instead.
package reexectest

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// logEnv names the file a re-executed test binary appends its arguments to.
const logEnv = "CHARLY_TEST_REEXEC_LOG"

// ExitCode is the status a recorded re-execution exits with.
const ExitCode = 3

// Record is called first in TestMain. In a re-executed test binary — started with arguments that
// are not -test. flags while the log is set — it appends the arguments to the log and exits with
// ExitCode; otherwise it returns and TestMain runs the suite.
func Record() {
	log := os.Getenv(logEnv)
	if log == "" || len(os.Args) < 2 || strings.HasPrefix(os.Args[1], "-test.") {
		return
	}
	if f, err := os.OpenFile(log, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644); err == nil {
		_, _ = f.WriteString(strings.Join(os.Args[1:], " ") + "\n")
		_ = f.Close()
	}
	os.Exit(ExitCode)
}

// Log points this test's re-executions at a fresh log and returns a reader of the arguments
// recorded so far, one execution per line ("" when the binary was never executed).
func Log(t *testing.T) func() string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "reexec.log")
	t.Setenv(logEnv, path)
	return func() string {
		b, _ := os.ReadFile(path)
		return strings.TrimSpace(string(b))
	}
}
