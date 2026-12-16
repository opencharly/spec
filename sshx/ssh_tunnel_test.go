package sshx

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/opencharly/spec/proc"
)

// TestForwardUnixSocketLivesInAHeldTempDir proves the forward's socket is created inside a held
// charly-tunnel-* directory (so another charly's stale-temp sweep cannot remove a live forward),
// and that the cleanup removes the directory and drops the hold.
func TestForwardUnixSocketLivesInAHeldTempDir(t *testing.T) {
	// The socket path is derived from TMPDIR, and sockaddr_un.sun_path holds about 107 bytes, so
	// the test chooses a short base instead of inherited TMPDIR/t.TempDir (whose path includes the
	// long test name).
	short, err := os.MkdirTemp("/tmp", "spec-sshx-")
	if err != nil {
		t.Fatalf("short TMPDIR: %v", err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(short) })
	t.Setenv("TMPDIR", short)
	tun := &SSHTunnel{}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	path, cleanup, err := tun.ForwardUnix(ctx, "/run/remote.sock")
	if err != nil {
		t.Fatalf("ForwardUnix: %v", err)
	}
	dir := filepath.Dir(path)
	if !strings.HasPrefix(filepath.Base(dir), "charly-tunnel-") || filepath.Dir(dir) != filepath.Clean(os.TempDir()) {
		t.Fatalf("socket %s is not inside $TMPDIR/charly-tunnel-*", path)
	}
	if fi, err := os.Stat(path); err != nil || fi.Mode()&os.ModeSocket == 0 {
		t.Fatalf("socket %s: %v (mode %v)", path, err, fi)
	}
	if !proc.TempIsHeld(dir) {
		t.Fatalf("%s is not held while the forward is live", dir)
	}
	cleanup()
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Fatalf("cleanup left %s behind: %v", dir, err)
	}
}
