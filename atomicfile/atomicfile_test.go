package atomicfile

import (
	"bytes"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"sync"
	"testing"
)

func alone(t *testing.T, dir string, want ...string) {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	names := make([]string, 0, len(entries))
	for _, e := range entries {
		names = append(names, e.Name())
	}
	if len(names) != len(want) || len(want) == 1 && names[0] != want[0] {
		t.Errorf("the directory holds %q, want %q", names, want)
	}
}

func TestWriteReplacesTheFileAndItsMode(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "state.json")
	for _, c := range []struct {
		data string
		mode fs.FileMode
	}{{"first, and longer", 0o600}, {"second", 0o644}, {"", 0o755}} {
		if err := Write(path, []byte(c.data), c.mode); err != nil {
			t.Fatal(err)
		}
		data, err := os.ReadFile(path)
		info, serr := os.Stat(path)
		if err := errors.Join(err, serr); err != nil || string(data) != c.data || info.Mode().Perm() != c.mode {
			t.Errorf("%q with the mode %v, %v; want %q with %v", data, info.Mode(), err, c.data, c.mode)
		}
	}
	alone(t, dir, "state.json")
}

// TestAFailedWriteLeavesNothing: the target is a directory, so the last step fails.
func TestAFailedWriteLeavesNothing(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "taken")
	if err := os.MkdirAll(filepath.Join(path, "inside"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := Write(path, []byte("x"), 0o600); err == nil {
		t.Error("a file took the place of a directory")
	}
	alone(t, dir, "taken")
	if err := Write(filepath.Join(dir, "none", "file"), nil, 0o600); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("a directory that is not there: %v", err)
	}
}

// TestWritersAtOnceDoNotMix: no writer fails, and a reader never finds a mixture of two files.
func TestWritersAtOnceDoNotMix(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "index.json")
	whole := func(letter byte) []byte { return bytes.Repeat([]byte{letter}, 4096*int(letter-'a'+1)) }
	if err := Write(path, whole('a'), 0o600); err != nil {
		t.Fatal(err)
	}
	var writers sync.WaitGroup
	for letter := byte('a'); letter < 'i'; letter++ {
		writers.Go(func() {
			for range 50 {
				if err := Write(path, whole(letter), 0o600); err != nil {
					t.Errorf("writer %c: %v", letter, err)
					return
				}
				data, err := os.ReadFile(path)
				if err != nil || len(data) == 0 || !bytes.Equal(data, whole(data[0])) {
					t.Errorf("a reader finds %d bytes that no writer wrote, %v", len(data), err)
					return
				}
			}
		})
	}
	writers.Wait()
	alone(t, dir, "index.json")
}
