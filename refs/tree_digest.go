package refs

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
)

// TreeDigest is the sha256 of a release's fetched tree (D-REF-3), written `sha256:<hex>`.
//
// It hashes one record per file and symlink, sorted by slash path: the mode (100644, 100755 or
// 120000), the content's sha256 (the link target for a symlink) and the path, each NUL-terminated.
// The files are the ones a fetch leaves on disk, so a submodule's files are covered. Entries named
// `.git` are skipped, at any depth.
func TreeDigest(dir string) (string, error) {
	records := map[string]string{} // slash path -> "mode\x00content\x00"
	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.Name() == ".git" && path != dir {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if d.IsDir() {
			return nil
		}
		rel, err := filepath.Rel(dir, path)
		if err != nil {
			return err
		}
		mode, content, err := treeEntry(path, d)
		if err != nil {
			return err
		}
		records[filepath.ToSlash(rel)] = mode + "\x00" + content + "\x00"
		return nil
	})
	if err != nil {
		return "", fmt.Errorf("digesting %s: %w", dir, err)
	}
	paths := make([]string, 0, len(records))
	for p := range records {
		paths = append(paths, p)
	}
	slices.Sort(paths)
	sum := sha256.New()
	for _, p := range paths {
		_, _ = io.WriteString(sum, records[p]+p+"\x00") // a hash.Hash write never fails
	}
	return "sha256:" + hex.EncodeToString(sum.Sum(nil)), nil
}

// treeEntry is one file's mode and content identity.
func treeEntry(path string, d fs.DirEntry) (mode, content string, err error) {
	info, err := d.Info()
	if err != nil {
		return "", "", err
	}
	switch {
	case info.Mode()&fs.ModeSymlink != 0:
		target, err := os.Readlink(path)
		return "120000", target, err
	case info.Mode().IsRegular():
		f, err := os.Open(path)
		if err != nil {
			return "", "", err
		}
		sum := sha256.New()
		_, err = io.Copy(sum, f)
		if cerr := f.Close(); err == nil {
			err = cerr
		}
		mode = "100644"
		if info.Mode()&0o111 != 0 {
			mode = "100755"
		}
		return mode, hex.EncodeToString(sum.Sum(nil)), err
	default:
		return "", "", fmt.Errorf("%s: neither a file nor a symlink", path)
	}
}

// VerifyTree fails unless dir's TreeDigest is want.
func VerifyTree(dir, want string) error {
	got, err := TreeDigest(dir)
	if err != nil {
		return err
	}
	if got != want {
		return fmt.Errorf("digest mismatch for %s: declared %s, fetched %s", dir, want, got)
	}
	return nil
}
