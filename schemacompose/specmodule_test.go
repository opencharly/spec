package schemacompose

import (
	"os"
	"path/filepath"
	"testing"

	"cuelang.org/go/mod/module"
)

// TestComposeWritesNothingToTheHostTempDir is the opencharly/spec#496 regression: a
// compose that imports spec materializes no tree in the host-shared temp dir (or anywhere),
// so a tree another uid left there — here an unreadable directory with the old name — can
// no longer fail the compose. Run alone, it fails on the materializing implementation.
func TestComposeWritesNothingToTheHostTempDir(t *testing.T) {
	shared := t.TempDir()
	t.Setenv("TMPDIR", shared)
	foreign := filepath.Join(shared, "opencharly-spec-cue-module-0000000000000000")
	if err := os.Mkdir(foreign, 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(foreign, 0o700) })

	if _, err := ServedSchema(nil, importingPluginFS(), "schema"); err != nil {
		t.Fatalf("a compose importing spec must succeed beside a foreign tree: %v", err)
	}
	entries, err := os.ReadDir(shared)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 {
		t.Fatalf("the compose must write nothing to the temp dir; it holds %v", entries)
	}
}

// TestSpecModuleIsServedAtTheVirtualRoot pins the mechanism: the registry's module FS names
// the fixed virtual root, which does not exist on the host, and every file of the module is
// in memory under it.
func TestSpecModuleIsServedAtTheVirtualRoot(t *testing.T) {
	spec, err := specModuleSource()
	if err != nil {
		t.Fatal(err)
	}
	osfs, ok := spec.loc.FS.(module.OSRootFS)
	if !ok || osfs.OSRoot() != specModuleRoot {
		t.Fatalf("the spec module FS must report the virtual root %q, got %T", specModuleRoot, spec.loc.FS)
	}
	if _, err := os.Stat(specModuleRoot); !os.IsNotExist(err) {
		t.Fatalf("the virtual root must not exist on the host: %v", err)
	}
	if _, ok := spec.files[filepath.Join("cue.mod", "module.cue")]; !ok {
		t.Fatal("the in-memory module carries no cue.mod/module.cue")
	}
}
