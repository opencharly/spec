package exec

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// TestSSHInstallScript_PrivilegeByOwnerRoot locks the SSHExecutor.PutFile privilege contract
// (R3 parity with ShellExecutor.PutFile): a USER-scoped placement (ownerRoot=false) runs AS
// THE GUEST USER (asRoot=false, NO sudo) so the file + the dirs `install -D` creates are
// user-owned; a SYSTEM-scoped placement (ownerRoot=true) runs as root (sudo + -o root -g
// root). The regression this guards: env.d / shell-rc / ledger writes (ownerRoot=false) were
// run under sudo, creating root-owned ~/.config/charly in the guest and blocking the
// user-scoped ledger write ("mkdir … Permission denied"), failing the 3 guest-ledger probes.
func TestSSHInstallScript_PrivilegeByOwnerRoot(t *testing.T) {
	// User-scoped (env.d, shell rc, the guest ledger): NO sudo, runs as the user.
	userScript, userAsRoot := sshInstallScript("/tmp/stage", "/home/arch/.config/charly/env.d/nodejs.env", "0644", false)
	if userAsRoot {
		t.Error("ownerRoot=false MUST NOT run as root (sudo) — that creates root-owned ~/.config in the guest")
	}
	if strings.Contains(userScript, "sudo") {
		t.Errorf("user-scoped install script must not invoke sudo:\n%s", userScript)
	}
	if strings.Contains(userScript, "-o root") {
		t.Errorf("user-scoped install must not force root ownership:\n%s", userScript)
	}
	if !strings.Contains(userScript, "install -D -m 0644") {
		t.Errorf("user-scoped script missing the install:\n%s", userScript)
	}

	// System-scoped (a /etc file, a packaged unit): sudo + explicit root ownership.
	sysScript, sysAsRoot := sshInstallScript("/tmp/stage", "/etc/yum.repos.d/x.repo", "0644", true)
	if !sysAsRoot {
		t.Error("ownerRoot=true MUST run as root (sudo)")
	}
	if !strings.Contains(sysScript, "sudo install") || !strings.Contains(sysScript, "-o root -g root") {
		t.Errorf("system-scoped script must sudo-install root-owned:\n%s", sysScript)
	}
}

// The staged copy is gone when the install worked, and when it failed.
func TestSSHInstallScript_RemovesTheStagedCopy(t *testing.T) {
	for name, target := range map[string]string{"placed": "new/file", "refused": "stage/file"} {
		dir := t.TempDir()
		stage := filepath.Join(dir, "stage")
		if err := os.WriteFile(stage, []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
		script, _ := sshInstallScript(stage, filepath.Join(dir, target), "0600", false)
		out, err := exec.Command("bash", "-c", script).CombinedOutput()
		if (err == nil) != (name == "placed") {
			t.Errorf("%s: the script ended with %v: %s", name, err, out)
		}
		if _, err := os.Stat(stage); !os.IsNotExist(err) {
			t.Errorf("%s: the staged copy is still there: %v", name, err)
		}
	}
}
