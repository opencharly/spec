// Package reexectest lets a test observe every execution of its own test binary without
// recursing. A `go test` binary started with charly arguments ignores them and re-runs its whole
// suite, so a test that reaches an exec of the running binary (proc.RunCharlySubcommand, a build
// from the running charly) would recurse; with Record at the top of TestMain such a child
// appends its arguments to a log and exits instead.
package reexectest

import (
	"errors"
	"fmt"
	"io/fs"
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

// Main is the suite-wide TestMain body for a package whose tests may re-execute the test binary.
// It records every child re-execution at ONE per-run log before m.Run — so a re-execution reached
// from any test is logged and exits with ExitCode instead of re-running the suite — and fails the
// run when that log is non-empty: a test that re-executes the binary must opt in with Log(t), and a
// path that does so without it fails loudly rather than recursing through the whole suite.
func Main(m *testing.M) int {
	Record() // a re-executed child logs its arguments here and exits
	return runSuite(m)
}

// runner is the part of *testing.M runSuite uses, so the suite-log guard is testable without a
// real test run.
type runner interface{ Run() int }

// suiteLogPath is the run's suite log, named for the process so one run never reads another's.
func suiteLogPath() string {
	return filepath.Join(os.TempDir(), fmt.Sprintf("charly-reexec-%d.log", os.Getpid()))
}

// runSuite points one per-run log at the suite before r.Run and fails the run when that log is
// non-empty: a re-execution reached outside Log(t) was recorded, and it must fail the suite.
func runSuite(r runner) int {
	path := suiteLogPath()
	// Start the run's log empty: a file left by a killed run that had this PID must not fail a
	// clean suite.
	if err := os.WriteFile(path, nil, 0o644); err != nil {
		fmt.Fprintf(os.Stderr, "reexectest: %v\n", err)
		return r.Run()
	}
	if err := os.Setenv(logEnv, path); err != nil {
		fmt.Fprintf(os.Stderr, "reexectest: %v\n", err)
		return r.Run()
	}
	defer func() {
		if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
			fmt.Fprintf(os.Stderr, "reexectest: removing the suite log: %v\n", err)
		}
	}()
	code := r.Run()
	if b, err := os.ReadFile(path); err == nil && len(b) > 0 {
		fmt.Fprintf(os.Stderr, "reexectest: the suite re-executed its own test binary; opt in with Log(t):\n%s", b)
		if code == 0 {
			code = 1
		}
	}
	return code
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
