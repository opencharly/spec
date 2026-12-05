package reexectest

import (
	"os"
	"testing"
)

// emptyRunner models a suite that never re-executes its own binary.
type emptyRunner struct{}

func (emptyRunner) Run() int { return 0 }

// reexecRunner models a test that re-executes the binary WITHOUT Log(t): it appends to the suite
// log the guard set before Run, exactly as a recorded child would.
type reexecRunner struct{ t *testing.T }

func (r reexecRunner) Run() int {
	path := os.Getenv(logEnv)
	if path == "" {
		r.t.Fatal("runSuite must set the log before Run")
	}
	if err := os.WriteFile(path, []byte("--version\n"), 0o644); err != nil {
		r.t.Fatal(err)
	}
	return 0
}

func TestRunSuitePassesWithNoReexecution(t *testing.T) {
	restoreLogEnv(t)
	if code := runSuite(emptyRunner{}); code != 0 {
		t.Fatalf("runSuite = %d, want 0 with no re-execution", code)
	}
}

func TestRunSuiteFailsOnAnUnloggedReexecution(t *testing.T) {
	restoreLogEnv(t)
	if code := runSuite(reexecRunner{t}); code == 0 {
		t.Fatal("runSuite = 0, want a failure when the suite log is non-empty")
	}
}

// restoreLogEnv keeps the suite log variable out of the other tests of this process.
func restoreLogEnv(t *testing.T) {
	t.Helper()
	old, had := os.LookupEnv(logEnv)
	t.Cleanup(func() {
		if had {
			_ = os.Setenv(logEnv, old)
			return
		}
		_ = os.Unsetenv(logEnv)
	})
}

// TestRunSuiteIgnoresAStaleSuiteLog covers a file left by a killed run whose PID this process now
// has: the run's log is truncated before Run, so a clean suite does not fail on old content.
func TestRunSuiteIgnoresAStaleSuiteLog(t *testing.T) {
	restoreLogEnv(t)
	if err := os.WriteFile(suiteLogPath(), []byte("stale\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if code := runSuite(emptyRunner{}); code != 0 {
		t.Fatalf("runSuite = %d, want 0: a stale log must not fail a clean run", code)
	}
}
