package exec

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/iotest"

	"github.com/opencharly/spec/spec"
)

// inputVenues are the venues of this package, with stand-ins for `ssh` and `podman` that hand the command to the shell
// of this machine the way each of them does: ssh joins its arguments to a line, podman takes them as they are.
func inputVenues(t *testing.T) map[string]spec.DeployExecutor {
	t.Helper()
	dir := t.TempDir()
	for tool, script := range map[string]string{
		"ssh":    "while [ \"$1\" != guest ] && [ \"$1\" != test@guest ]; do shift; done\nshift\nexec sh -c \"$*\"\n",
		"podman": "while [ \"$1\" != web ]; do shift; done\nshift\nexec \"$@\"\n",
	} {
		if err := os.WriteFile(filepath.Join(dir, tool), []byte("#!/bin/sh\n"+script), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", dir+":"+os.Getenv("PATH"))
	container := NestedJump{Kind: JumpContainerExec, Target: "web"}
	guest := &SSHExecutor{User: "test", Host: "guest"}
	return map[string]spec.DeployExecutor{
		"this machine":           ShellExecutor{},
		"a guest":                guest,
		"a container":            &NestedExecutor{Parent: ShellExecutor{}, Jump: container},
		"a container in a guest": &NestedExecutor{Parent: guest, Jump: container},
		"a guest behind a guest": &NestedExecutor{Parent: guest, Jump: NestedJump{Kind: JumpSSH, Target: "test@guest"}},
	}
}

// TestAVenueGivesACommandItsInput: the command reads all of its input, more than one argument may hold, and what it
// says and its status come back. The script stays as it is through every shell on the way.
func TestAVenueGivesACommandItsInput(t *testing.T) {
	big := strings.Repeat("0123456789abcdef", 200*64)
	for name, venue := range inputVenues(t) {
		stdout, stderr, exit, err := RunCaptureInputAs(t.Context(), venue, `wc -c; echo "it's \$HOME" >&2; exit 3`, "", strings.NewReader(big))
		if err != nil || exit != 3 || strings.TrimSpace(stdout) != "204800" || stderr != "it's $HOME\n" {
			t.Errorf("%s: stdout %q, stderr %q, exit %d, error %v", name, stdout, stderr, exit, err)
		}
	}
}

// TestAnotherUserReadsTheInput: sudo hands the input on.
func TestAnotherUserReadsTheInput(t *testing.T) {
	for _, name := range []string{"root", "nobody"} {
		t.Run(name, func(t *testing.T) {
			needsUser(t, name)
			stdout, stderr, exit, err := RunCaptureInputAs(t.Context(), ShellExecutor{}, "id -un; cat", spec.Account(name), strings.NewReader("a key"))
			if err != nil || exit != 0 || stdout != name+"\na key" {
				t.Errorf("stdout %q, stderr %q, exit %d, error %v", stdout, stderr, exit, err)
			}
		})
	}
}

// TestACommandDoesNotWaitForTheRestOfItsInput: it ends with its own status while the input is still open.
func TestACommandDoesNotWaitForTheRestOfItsInput(t *testing.T) {
	input, open := io.Pipe()
	defer func() { _ = open.Close() }()
	if _, _, exit, err := RunCaptureInputAs(within(t), ShellExecutor{}, "exit 7", "", input); err != nil || exit != 7 {
		t.Errorf("exit %d, error %v; want 7", exit, err)
	}
}

// TestAVenueEndsACommandWhoseInputBreaks: the command does not take a part for the whole.
func TestAVenueEndsACommandWhoseInputBreaks(t *testing.T) {
	broken := errors.New("the call was cancelled")
	done := filepath.Join(t.TempDir(), "done")
	_, _, _, err := RunCaptureInputAs(t.Context(), ShellExecutor{}, "cat >/dev/null && touch "+done, "", io.MultiReader(strings.NewReader("half"), iotest.ErrReader(broken)))
	if !errors.Is(err, broken) {
		t.Errorf("error %v, want the one of the input", err)
	}
	if _, err := os.Stat(done); !os.IsNotExist(err) {
		t.Errorf("the command took half an input for the whole: %v", err)
	}
}

// TestAVenueWithoutInputSaysSo: one that only captures refuses, and does not run the command with an empty input.
func TestAVenueWithoutInputSaysSo(t *testing.T) {
	for name, venue := range map[string]spec.CheckExecutor{
		"a venue":              captureOnly{},
		"a container in a one": &NestedExecutor{Parent: &bootstrapDeployExecutor{}, Jump: NestedJump{Kind: JumpContainerExec, Target: "web"}},
	} {
		if _, _, _, err := RunCaptureInputAs(t.Context(), venue, "cat", "", strings.NewReader("a key")); !errors.Is(err, errors.ErrUnsupported) {
			t.Errorf("%s: %v, want errors.ErrUnsupported", name, err)
		}
	}
}

type captureOnly struct{ spec.CheckExecutor }
