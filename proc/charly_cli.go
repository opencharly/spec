package proc

import (
	"fmt"
	"os"
	"strings"
	"sync"
)

// charlyCLI is the build this process registered as the charly CLI (RegisterCharlyCLI).
var charlyCLI struct {
	sync.Mutex
	registered bool
	version    string
}

// RegisterCharlyCLI records that this process IS the charly CLI of the given build. The charly
// CLI's main calls it once, before any command runs. Every caller that runs the running charly
// as a child — a subcommand (RunCharlySubcommand), the build under test of a check instance — or
// that names its build asks CharlyCLI, which answers only for a registered process: a process
// that never registers (a `go test` binary, a plugin binary, a tool) is not a charly CLI, and
// executing it with charly arguments re-runs that program instead — a test binary re-runs its
// whole suite, which reaches the same call again and recurses without bound. The returned
// function restores the registration that was in place before, so a test registers for its own
// duration only.
func RegisterCharlyCLI(version string) (restore func()) {
	charlyCLI.Lock()
	defer charlyCLI.Unlock()
	prevRegistered, prevVersion := charlyCLI.registered, charlyCLI.version
	charlyCLI.registered = true
	charlyCLI.version = strings.TrimSpace(version)
	return func() {
		charlyCLI.Lock()
		defer charlyCLI.Unlock()
		charlyCLI.registered, charlyCLI.version = prevRegistered, prevVersion
	}
}

// CharlyCLI returns this process's executable and the build it registered with
// RegisterCharlyCLI, and an error when the process is not a registered charly CLI. The executable
// is os.Executable() — absolute and chdir-immune — or os.Args[0] when the OS cannot name it.
func CharlyCLI() (exe, version string, err error) {
	charlyCLI.Lock()
	registered, version := charlyCLI.registered, charlyCLI.version
	charlyCLI.Unlock()
	if !registered {
		return "", "", fmt.Errorf("this process is not a registered charly CLI (proc.RegisterCharlyCLI), so it runs no charly child of itself")
	}
	exe, err = os.Executable()
	if err != nil {
		exe = os.Args[0]
	}
	return exe, version, nil
}
