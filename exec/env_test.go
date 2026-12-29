package exec

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/opencharly/spec/spec"
)

// fakeVenues puts an `ssh`, a `podman` and a `sudo` on PATH that run their command on this machine and write their argv to a log.
func fakeVenues(t *testing.T) (log string) {
	t.Helper()
	dir := t.TempDir()
	log = filepath.Join(dir, "argv")
	// ssh: the words after the alias are one command line of the guest's shell. podman: `exec -i [flags] box words…`.
	for name, body := range map[string]string{
		"ssh":    "echo \"ssh $*\" >> " + log + "\nwhile [ \"$1\" != guest ]; do shift; done; shift\nexec sh -c \"$*\"\n",
		"sudo":   "exec \"$@\"\n",
		"podman": "echo \"podman $*\" >> " + log + "\nwhile [ \"$1\" != box ]; do shift; done; shift\nexec \"$@\"\n",
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("#!/bin/sh\n"+body), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("HOME", dir)
	return log
}

func venuesWithInput() map[string]spec.DeployExecutor {
	container := NestedJump{Kind: JumpContainerExec, Target: "box"}
	return map[string]spec.DeployExecutor{
		"ssh":                &SSHExecutor{Host: "guest"},
		"container":          &NestedExecutor{Parent: ShellExecutor{}, Jump: container},
		"container over ssh": &NestedExecutor{Parent: &SSHExecutor{Host: "guest"}, Jump: container},
	}
}

// The value reaches the command on every way a script runs, no command line has it, and the input stays the input.
func TestWithEnvReachesTheShellAndNoCommandLine(t *testing.T) {
	const value = "s3cr3t 'quoted'\nsecond line"
	log := fakeVenues(t)
	for name, plain := range venuesWithInput() {
		t.Run(name, func(t *testing.T) {
			ex, err := WithEnv(plain, map[string]string{"SECRET": value})
			if err != nil {
				t.Fatal(err)
			}
			ctx := context.Background()
			out, errOut, exit, err := ex.RunCapture(ctx, `printf '<%s>' "$SECRET"`)
			if err != nil || exit != 0 || out != "<"+value+">" {
				t.Fatalf("RunCapture: %q %q %d %v", out, errOut, exit, err)
			}
			out, errOut, exit, err = RunCaptureInputAs(ctx, ex, `printf '<%s>' "$SECRET"; cat`, "", strings.NewReader("the input\n"))
			if err != nil || exit != 0 || out != "<"+value+">the input\n" {
				t.Fatalf("with input: %q %q %d %v", out, errOut, exit, err)
			}
			to := filepath.Join(t.TempDir(), "out")
			if err := ex.RunUser(ctx, `printf '<%s>' "$SECRET" > `+to, spec.EmitOpts{}); err != nil {
				t.Fatalf("RunUser: %v", err)
			}
			if got, _ := os.ReadFile(to); string(got) != "<"+value+">" {
				t.Fatalf("RunUser: %q", got)
			}
			root := filepath.Join(t.TempDir(), "root")
			if err := ex.RunSystem(ctx, `printf '<%s>' "$SECRET" > `+root, spec.EmitOpts{}); err != nil {
				t.Fatalf("RunSystem: %v", err)
			}
			if got, _ := os.ReadFile(root); string(got) != "<"+value+">" {
				t.Fatalf("RunSystem: %q", got)
			}
			if _, err := ex.RunStream(ctx, "true"); !errors.Is(err, errors.ErrUnsupported) {
				t.Fatalf("RunStream: %v", err)
			}
			if _, err := ex.RunInteractive(ctx, "true"); !errors.Is(err, errors.ErrUnsupported) {
				t.Fatalf("RunInteractive: %v", err)
			}
		})
	}
	argv, err := os.ReadFile(log)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(argv), "s3cr3t") {
		t.Fatalf("a command line has the value:\n%s", argv)
	}
}

func TestWithEnvRefuses(t *testing.T) {
	for _, env := range []map[string]string{{"A B": "x"}, {"1A": "x"}, {"A": "x\x00y"}} {
		if _, err := WithEnv(ShellExecutor{}, env); err == nil {
			t.Errorf("%q was accepted", env)
		}
	}
	if _, err := WithEnv(nil, nil); !errors.Is(err, errors.ErrUnsupported) {
		t.Errorf("no executor: %v", err)
	}
	plain := &SSHExecutor{Host: "guest"}
	if _, err := WithEnv(plain, map[string]string{"A": "x"}); err != nil || plain.Env != nil {
		t.Errorf("the executor given was changed: %v %v", plain.Env, err)
	}
}

// sudo resets the environment, so it is told the names to keep.
func TestRunAsKeepsTheNamesOfTheVariables(t *testing.T) {
	for _, plain := range []spec.DeployExecutor{ShellExecutor{}, &SSHExecutor{Host: "guest"},
		&NestedExecutor{Parent: ShellExecutor{}, Jump: NestedJump{Kind: JumpSSH, Target: "guest"}}} {
		ex, err := WithEnv(plain, map[string]string{"B": "2", "A": "1"})
		if err != nil {
			t.Fatal(err)
		}
		if _, script := asUser(ex, "true", "somebody", func(sudo []string, _, _ string) string {
			return strings.Join(sudo, " ")
		}); !strings.Contains(script, "--preserve-env=A,B") {
			t.Errorf("%T: %s", ex, script)
		}
	}
}

func TestADryRunEchoesNoValue(t *testing.T) {
	ex, err := WithEnv(&SSHExecutor{Host: "guest"}, map[string]string{"SECRET": "s3cr3t"})
	if err != nil {
		t.Fatal(err)
	}
	echo := filepath.Join(t.TempDir(), "echo")
	file, err := os.Create(echo)
	if err != nil {
		t.Fatal(err)
	}
	stderr := os.Stderr
	os.Stderr = file
	defer func() { os.Stderr = stderr }()
	if err := ex.RunUser(context.Background(), "true", spec.EmitOpts{DryRun: true}); err != nil {
		t.Fatal(err)
	}
	got, _ := os.ReadFile(echo)
	if !strings.Contains(string(got), "true") || strings.Contains(string(got), "s3cr3t") {
		t.Fatalf("the echo: %s", got)
	}
}

// Without variables a command is the one it was: nothing is put in front of its script or its input.
func TestWithoutVariablesTheScriptIsUnchanged(t *testing.T) {
	input := strings.NewReader("in")
	if script, to := exportsFirst(nil, "true", input); script != "true" || to != io.Reader(input) {
		t.Fatalf("%q %T", script, to)
	}
}
