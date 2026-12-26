package refs

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestGitCloneChecksMaterializedSubmodules(t *testing.T) {
	git, err := exec.LookPath("git")
	if err != nil {
		t.Skip("git unavailable")
	}
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("GIT_CONFIG_COUNT", "1")
	t.Setenv("GIT_CONFIG_KEY_0", "protocol.file.allow")
	t.Setenv("GIT_CONFIG_VALUE_0", "always")
	run := func(dir string, args ...string) string {
		t.Helper()
		cmd := exec.Command(git, args...)
		cmd.Dir = dir
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v: %s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	initRepo := func(dir string) {
		t.Helper()
		run(dir, "init", "-q", "-b", "main")
		run(dir, "config", "user.name", "test")
		run(dir, "config", "user.email", "test@example.invalid")
	}
	nested, child, parent := t.TempDir(), t.TempDir(), t.TempDir()
	initRepo(nested)
	if err := os.WriteFile(filepath.Join(nested, "nested.txt"), []byte("nested\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	run(nested, "add", ".")
	run(nested, "commit", "-qm", "seed")
	initRepo(child)
	file := filepath.Join(child, "charly.yml")
	if err := os.WriteFile(file, []byte("first\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("charly.yml", filepath.Join(child, "link")); err != nil {
		t.Fatal(err)
	}
	run(child, "submodule", "add", "-q", nested, "nested")
	run(child, "add", ".")
	run(child, "commit", "-qm", "first")
	if err := os.WriteFile(file, []byte("second\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	run(child, "commit", "-qam", "second")
	initRepo(parent)
	run(parent, "submodule", "add", "-q", child, "box/debian distro")
	run(parent, "submodule", "add", "-q", child, "box/another")
	run(parent, "commit", "-qm", "pin both modules")

	// Delegate to the real Git, then model the exact failed-checkout
	// postcondition at the subprocess boundary without a wall-clock stall.
	bin := t.TempDir()
	shim := `#!/bin/sh
if [ "$3" = "-c" ] && [ "$7" = "submodule" ] && [ "$8" = "update" ]; then
  echo update >> "$TEST_UPDATE_LOG"
  "$TEST_GIT" "$@" || exit $?
  for path; do :; done
  [ "$path" = ':(literal)box/debian distro' ] || exit 0
  case "$TEST_CHECKOUT_FAULT" in
    unwanted-update) exit 99 ;;
    missing) rm -- 'box/debian distro/charly.yml' ;;
    missing-index)
      index=$("$TEST_GIT" -C 'box/debian distro' rev-parse --path-format=absolute --git-path index) || exit $?
      rm -- "$index" 'box/debian distro/charly.yml'
      ;;
    stopped-checkout)
      [ "$(wc -l < "$TEST_UPDATE_LOG")" -gt 2 ] && exit 0
      index=$("$TEST_GIT" -C 'box/debian distro' rev-parse --path-format=absolute --git-path index) || exit $?
      rm -- "$index" 'box/debian distro/charly.yml'
      echo 'Empty reply from server' >&2
      exit 1
      ;;
    stopped-lock)
      [ "$(wc -l < "$TEST_UPDATE_LOG")" -gt 2 ] && exit 0
      touch "$(pwd)/.git/modules/box/debian distro/index.lock"
      echo 'Empty reply from server' >&2
      exit 1
      ;;
    always-fail)
      echo 'connection reset by peer' >&2
      exit 1
      ;;
    wrong-head) "$TEST_GIT" -C 'box/debian distro' --git-dir="$(pwd)/.git/modules/box/debian distro" update-ref --no-deref HEAD "$TEST_WRONG_HEAD" ;;
  esac
  exit $?
fi
exec "$TEST_GIT" "$@"
`
	if err := os.WriteFile(filepath.Join(bin, "git"), []byte(shim), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("TEST_GIT", git)
	t.Setenv("TEST_WRONG_HEAD", run(child, "rev-parse", "HEAD^"))
	log := filepath.Join(t.TempDir(), "updates")
	t.Setenv("TEST_UPDATE_LOG", log)
	for _, tc := range []struct {
		fault, want string
		updates     int // one for each of the two submodules, and one for each retry
	}{
		{"", "", 2},
		{"stopped-checkout", "", 3},                 // the retry repairs what the attempt before it left
		{"stopped-lock", "", 4},                     // the cleanup of the residue lets the next update clone again
		{"always-fail", "populating submodules", 4}, // no residue: the failure is returned, not retried
		{"missing", "verifying submodule \"box/debian distro\" checkout", 2},
		{"wrong-head", "submodule \"box/debian distro\" HEAD does not match pinned commit", 2},
		{"missing-index", "verifying submodule \"box/debian distro\" index", 2},
	} {
		t.Run(tc.fault, func(t *testing.T) {
			t.Setenv("TEST_CHECKOUT_FAULT", tc.fault)
			dest := filepath.Join(t.TempDir(), "project")
			if err := os.WriteFile(log, nil, 0o644); err != nil {
				t.Fatal(err)
			}
			err := GitClone(parent, "main", "", dest)
			if text, _ := os.ReadFile(log); strings.Count(string(text), "\n") != tc.updates {
				t.Errorf("%d submodule updates, want %d", strings.Count(string(text), "\n"), tc.updates)
			}
			if tc.want == "" {
				if err != nil {
					t.Fatal(err)
				}
				for _, path := range []string{"box/debian distro", "box/another"} {
					if target, err := os.Readlink(filepath.Join(dest, path, "link")); err != nil || target != "charly.yml" {
						t.Fatalf("valid symlink in %s: got %q, %v", path, target, err)
					}
					if text, err := os.ReadFile(filepath.Join(dest, path, "charly.yml")); err != nil || string(text) != "second\n" {
						t.Fatalf("charly.yml in %s: got %q, %v", path, text, err)
					}
				}
				if _, err := os.Lstat(filepath.Join(dest, "box", "another", "nested", "nested.txt")); !os.IsNotExist(err) {
					t.Fatalf("nested submodule must stay unpopulated, got %v", err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("GitClone returned %v, want %q", err, tc.want)
			}
		})
	}

	t.Run("files-only", func(t *testing.T) {
		t.Setenv("TEST_CHECKOUT_FAULT", "unwanted-update")
		dest := filepath.Join(t.TempDir(), "files-only")
		if err := gitCloneMode(parent, "main", "", dest, fetchFiles); err != nil {
			t.Fatal(err)
		}
		if _, err := os.Lstat(filepath.Join(dest, "box", "another", "charly.yml")); !os.IsNotExist(err) {
			t.Fatalf("files-only must not populate submodules, got %v", err)
		}
	})
}
