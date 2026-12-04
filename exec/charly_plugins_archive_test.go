package exec

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/opencharly/spec/proc"
)

// TestTarPluginTreeArchiveIsHeldUntilReleased proves the plugin archive is a held charly temp:
// held (so another charly's stale-temp sweep cannot remove it while scp still reads it) until the
// caller releases it.
func TestTarPluginTreeArchiveIsHeldUntilReleased(t *testing.T) {
	t.Setenv("TMPDIR", t.TempDir())
	src := t.TempDir()
	if err := os.WriteFile(filepath.Join(src, "plugin"), []byte("bin"), 0o755); err != nil {
		t.Fatal(err)
	}
	path, release, err := tarPluginTree(src)
	if err != nil {
		t.Fatalf("tarPluginTree: %v", err)
	}
	t.Cleanup(func() { _ = os.Remove(path) })
	if !strings.HasPrefix(filepath.Base(path), "charly-plugins-") {
		t.Fatalf("archive %s is outside the charly- namespace", path)
	}
	if !proc.TempIsHeld(path) {
		t.Fatalf("archive %s is not held while the caller still needs it", path)
	}
	release()
	if proc.TempIsHeld(path) {
		t.Fatalf("archive %s is still held after release", path)
	}
}
