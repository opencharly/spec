package exec

import (
	"bytes"
	"context"
	"crypto/rand"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/opencharly/spec/spec"
)

// sourceFile is a local file with this content.
func sourceFile(t *testing.T, content []byte) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "source")
	if err := os.WriteFile(p, content, 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

// stagingParent is this host as a parent venue. It records the copies that pass through it.
type stagingParent struct {
	ShellExecutor
	t      *testing.T
	stages []string
}

func (p *stagingParent) PutFile(ctx context.Context, localPath, remotePath string, mode uint32, ownerRoot bool, opts spec.EmitOpts) error {
	if mode != 0o600 {
		p.t.Errorf("the copy on the parent has mode %#o; want 0600", mode)
	}
	p.stages = append(p.stages, remotePath)
	return p.ShellExecutor.PutFile(ctx, localPath, remotePath, mode, ownerRoot, opts)
}

func (p *stagingParent) GetFile(ctx context.Context, remotePath string, asRoot bool, opts spec.EmitOpts) ([]byte, error) {
	info, err := os.Stat(remotePath)
	if err != nil || info.Mode().Perm() != 0o600 {
		p.t.Errorf("the copy on the parent is %v, %v; want mode 0600", info, err)
	}
	p.stages = append(p.stages, remotePath)
	return p.ShellExecutor.GetFile(ctx, remotePath, asRoot, opts)
}

// checkGone reports a copy that is still there, and a call that made none.
func (p *stagingParent) checkGone(copies int) {
	p.t.Helper()
	if len(p.stages) != copies {
		p.t.Errorf("the parent held the copies %v; want %d", p.stages, copies)
	}
	for _, stage := range p.stages {
		if _, err := os.Stat(stage); !os.IsNotExist(err) {
			p.t.Errorf("the copy %s is still on the parent: %v", stage, err)
		}
	}
}

// binaryContent holds every byte value, a NUL and a heredoc terminator among them.
func binaryContent() []byte {
	content := []byte("\nCHARLY_NESTED_SCRIPT_EOF\n")
	for i := range 1 << 16 {
		content = append(content, byte(i), byte(i>>8))
	}
	return content
}

// stubTransports puts a podman, an ssh and a sudo on PATH that hand a command over the way the real
// ones do, on this host: podman execs its argv, ssh joins it and a shell parses it again.
func stubTransports(t *testing.T) {
	t.Helper()
	dir := t.TempDir()
	writeTransportStub(t, dir, "podman", `#!/bin/sh
shift
while :; do case "$1" in -i) shift ;; --user|--env) shift 2 ;; *) break ;; esac; done
shift
exec "$@"
`)
	writeTransportStub(t, dir, "ssh", `#!/bin/sh
while :; do case "$1" in -o|-p) shift 2 ;; *) break ;; esac; done
shift
exec sh -c "$*"
`)
	writeTransportStub(t, dir, "sudo", "#!/bin/sh\nexec \"$@\"\n")
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
}

// A file arrives with its content and mode, in a folder the call makes, over each transport and over
// two of them, and comes back the same.
func TestNestedFileRoundTrip(t *testing.T) {
	stubTransports(t)
	container := NestedJump{Kind: JumpContainerExec, Target: "box", User: "1000:1000", Home: "/home/user"}
	guest := NestedJump{Kind: JumpSSH, Target: "user@guest:2222"}
	for name, jumps := range map[string][]NestedJump{
		"container":            {container},
		"ssh":                  {guest},
		"container behind ssh": {guest, container},
	} {
		for _, asRoot := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s root=%v", name, asRoot), func(t *testing.T) {
				parent := &stagingParent{t: t}
				var ex spec.DeployExecutor = parent
				for _, jump := range jumps {
					ex = &NestedExecutor{Parent: ex, Jump: jump}
				}
				target := filepath.Join(t.TempDir(), "new folder", "it's $HOME")
				want := binaryContent()
				if err := ex.PutFile(t.Context(), sourceFile(t, want), target, 0o640, asRoot, spec.EmitOpts{}); err != nil {
					t.Fatalf("PutFile: %v", err)
				}
				info, err := os.Stat(target)
				if err != nil || info.Mode().Perm() != 0o640 {
					t.Fatalf("the file has mode %v, %v; want 0640", info, err)
				}
				got, err := ex.GetFile(t.Context(), target, asRoot, spec.EmitOpts{})
				if err != nil || !bytes.Equal(got, want) {
					t.Errorf("GetFile returned %d bytes, %v; want the %d placed", len(got), err, len(want))
				}
				entries, err := os.ReadDir(filepath.Dir(target))
				if err != nil || len(entries) != 1 {
					t.Errorf("the folder holds %v, %v; want the file alone", entries, err)
				}
				parent.checkGone(2)
			})
		}
	}
}

// A guest's file is read under a name its shell would take apart.
func TestSSHExecutorReadsAnyName(t *testing.T) {
	stubTransports(t)
	source := filepath.Join(t.TempDir(), "it's $HOME")
	if err := os.WriteFile(source, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, asRoot := range []bool{false, true} {
		got, err := (&SSHExecutor{User: "user", Host: "guest", Port: 2222}).GetFile(t.Context(), source, asRoot, spec.EmitOpts{})
		if err != nil || string(got) != "x" {
			t.Errorf("GetFile root=%v returned %q, %v", asRoot, got, err)
		}
	}
}

// Files of one name on their way at the same time stay apart, in both directions.
func TestNestedFilesOfOneNameStayApart(t *testing.T) {
	stubTransports(t)
	ex := &NestedExecutor{Parent: ShellExecutor{}, Jump: NestedJump{Kind: JumpContainerExec, Target: "box"}}
	root := t.TempDir()
	var wg sync.WaitGroup
	for i := range 16 {
		want := fmt.Sprintf("content %d", i)
		source := sourceFile(t, []byte(want))
		wg.Go(func() {
			target := filepath.Join(root, fmt.Sprint(i), "same.conf")
			if err := ex.PutFile(t.Context(), source, target, 0o600, false, spec.EmitOpts{}); err != nil {
				t.Errorf("PutFile %d: %v", i, err)
				return
			}
			got, err := ex.GetFile(t.Context(), target, false, spec.EmitOpts{})
			if err != nil || string(got) != want {
				t.Errorf("GetFile %d returned %q, %v; want %q", i, got, err, want)
			}
		})
	}
	wg.Wait()
}

// A file that cannot be placed or read is an error, and leaves nothing behind.
func TestNestedFileFailureIsAnError(t *testing.T) {
	stubTransports(t)
	parent := &stagingParent{t: t}
	ex := &NestedExecutor{Parent: parent, Jump: NestedJump{Kind: JumpContainerExec, Target: "box"}}
	source := sourceFile(t, []byte("x"))
	for name, target := range map[string]string{"a file as its folder": filepath.Join(source, "f"), "a folder": t.TempDir()} {
		if err := ex.PutFile(t.Context(), source, target, 0o600, false, spec.EmitOpts{}); err == nil {
			t.Errorf("PutFile onto %s reported success", name)
		}
	}
	if got, err := ex.GetFile(t.Context(), filepath.Join(t.TempDir(), "absent"), false, spec.EmitOpts{}); err == nil {
		t.Errorf("GetFile of an absent file returned %q and no error", got)
	}
	console := &NestedExecutor{Parent: parent, Jump: NestedJump{Kind: JumpVirshConsole, Target: "vm"}}
	if err := console.PutFile(t.Context(), source, "/f", 0o600, false, spec.EmitOpts{}); err == nil {
		t.Error("PutFile over a console reported success")
	}
	parent.checkGone(2) // the two writes; an absent file and a console never reach a copy
}

// In a real container a file belongs to the account that placed it, in an image without sudo.
func TestNestedFileInAContainer(t *testing.T) {
	const image = "docker.io/library/alpine:3.22"
	if out, err := exec.Command("podman", "pull", "-q", image).CombinedOutput(); err != nil {
		t.Skipf("podman cannot pull %s on this host: %v %s", image, err, out)
	}
	podman := func(args ...string) string {
		t.Helper()
		// podman may print warnings of the host on its error output beside a good answer.
		var errs strings.Builder
		cmd := exec.Command("podman", args...)
		cmd.Stderr = &errs
		out, err := cmd.Output()
		if err != nil {
			t.Fatalf("podman %v: %v %s", args, err, errs.String())
		}
		return strings.TrimSpace(string(out))
	}
	id := "charly-spec-file-" + rand.Text()
	t.Cleanup(func() { podman("rm", "-f", "-i", "-t0", id) })
	podman("run", "-d", "--rm", "--name", id, "--network=none", image, "sleep", "infinity")
	podman("exec", id, "install", "-d", "-o", "1000", "/home/user")
	ex := &NestedExecutor{Parent: ShellExecutor{}, Jump: NestedJump{Kind: JumpContainerExec, Target: id, User: "1000"}}
	for _, tc := range []struct {
		target, folder, want string
		asRoot               bool
	}{
		{"/home/user/a b/f", "/home/user/a b", "1000 755\n1000 600", false},
		{"/etc/new/f", "/etc/new", "0 755\n0 600", true},
	} {
		if err := ex.PutFile(t.Context(), sourceFile(t, []byte("x")), tc.target, 0o600, tc.asRoot, spec.EmitOpts{}); err != nil {
			t.Errorf("PutFile %s: %v", tc.target, err)
			continue
		}
		if got := podman("exec", id, "stat", "-c", "%u %a", tc.folder, tc.target); got != tc.want {
			t.Errorf("%s has owners and modes %q; want %q", tc.target, got, tc.want)
		}
		if got, err := ex.GetFile(t.Context(), tc.target, tc.asRoot, spec.EmitOpts{}); err != nil || string(got) != "x" {
			t.Errorf("GetFile %s returned %q, %v", tc.target, got, err)
		}
	}
	if err := ex.PutFile(t.Context(), sourceFile(t, []byte("x")), "/etc/refused", 0o600, false, spec.EmitOpts{}); err == nil {
		t.Error("a user's write into /etc reported success")
	}
}

// A connection that breaks ends the input as the end of the file does. The file that was there stays, and no other one.
func TestNestedFileThatBreaksIsNotPlaced(t *testing.T) {
	stubTransports(t)
	dir := t.TempDir()
	writeTransportStub(t, dir, "ssh", "#!/bin/sh\nfor last; do :; done\nhead -c 1000 | sh -c \"$last\"\n")
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	folder := t.TempDir()
	target := filepath.Join(folder, "file")
	if err := os.WriteFile(target, []byte("the former one"), 0o600); err != nil {
		t.Fatal(err)
	}
	ex := &NestedExecutor{Parent: ShellExecutor{}, Jump: NestedJump{Kind: JumpSSH, Target: "user@guest"}}
	content := binaryContent()
	err := ex.PutFile(t.Context(), sourceFile(t, content), target, 0o600, false, spec.EmitOpts{})
	if err == nil {
		t.Error("a part of the file is taken for all of it")
	}
	if got, err := os.ReadFile(target); err != nil || string(got) != "the former one" {
		t.Errorf("the target has %d bytes, %v", len(got), err)
	}
	if entries, err := os.ReadDir(folder); err != nil || len(entries) != 1 {
		t.Errorf("the folder holds %v, %v; want the file alone", entries, err)
	}
	if err := ex.PutFile(t.Context(), sourceFile(t, content[:1000]), target, 0o600, false, spec.EmitOpts{}); err != nil {
		t.Errorf("a file that arrives: %v", err)
	}
	if err := ex.PutFile(t.Context(), filepath.Join(folder, "none"), target, 0o600, false, spec.EmitOpts{}); !os.IsNotExist(err) {
		t.Errorf("a file that is not there: %v", err)
	}
}
