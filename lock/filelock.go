// Package lock is advisory file locking: a flock over a file on disk, which the kernel releases when its holder
// ends.
package lock

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/opencharly/spec/storeroot"
)

// ErrLockBusy is returned by a NON-blocking AcquireFileLock when another holder already owns the
// lock. Callers detect it with errors.Is to render a precise "already in progress" message.
var ErrLockBusy = errors.New("file lock held by another process")

// lockTimeout bounds the wait of a blocking acquire. It is longer than a cold build of an image, the longest
// legitimate hold, so a second builder of the same image waits for the first and then uses its result. It is a
// variable so that a test can shorten it.
var lockTimeout = 30 * time.Minute

// lockWaitReportInterval is how often a waiting acquire says what it waits for, so that a long wait does not look
// like a hang. It is a variable so that a test can shorten it.
var lockWaitReportInterval = 30 * time.Second

// flockWithin takes an exclusive flock on f and waits for it up to timeout. It takes f over: when it returns an
// error, f is closed or will be. While it waits it reports the holder, and an error after timeout names it.
//
// The kernel wakes the waiter at each release (D-LAW-5). A waiter that looks for itself from time to time misses
// the short gaps that a busy holder leaves, and can wait for ever. flock(2) takes no deadline, so the wait has a
// goroutine of its own, which gives the lock back at once when it comes after the caller gave up.
func flockWithin(f *os.File, path string, timeout time.Duration) error {
	granted, gaveUp := make(chan struct{}), make(chan struct{})
	failed := make(chan error, 1)
	go func() {
		if err := flock(f); err != nil {
			failed <- errors.Join(fmt.Errorf("flock %s: %w", path, err), f.Close())
			return
		}
		select {
		case granted <- struct{}{}:
		case <-gaveUp:
			_ = f.Close()
		}
	}()
	start := time.Now()
	deadline := time.NewTimer(timeout)
	defer deadline.Stop()
	report := time.NewTicker(lockWaitReportInterval)
	defer report.Stop()
	for {
		select {
		case <-granted:
			return nil
		case err := <-failed:
			return err
		case <-report.C:
			fmt.Fprintf(os.Stderr, "charly: waiting %s for file lock %s — held by %s; giving up after %s\n", time.Since(start).Round(time.Second), path, holderDescription(path), timeout)
		case <-deadline.C:
			close(gaveUp)
			return fmt.Errorf("flock %s: still held by %s after %s — that process is still running; wait for it to finish and retry (the kernel releases the lock when it exits, so there is nothing to clean up)", path, holderDescription(path), timeout)
		}
	}
}

// flock waits in the kernel for an exclusive lock on f. A signal to this process ends the call and not the wait.
func flock(f *os.File) error {
	for {
		if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX); err != syscall.EINTR {
			return err
		}
	}
}

// AcquireFileLock takes an advisory flock on path (creating the file + parent dirs on demand) and
// returns a release closure that unlocks + closes.
//
// blocking selects the contention behavior:
//   - true  → LOCK_EX: wait until the lock is free, report from time to time what it waits for, and fail
//     after lockTimeout with the holder named.
//   - false → LOCK_EX|LOCK_NB: return ErrLockBusy immediately when another holder exists.
//
// The lock file is deliberately NOT unlinked on release (unlinking a held lock races a waiter
// that already opened the prior inode). flock is per-open-file-description, so two acquires of the
// same path — even within ONE process — contend, which the duplicate-run guard relies on.
func AcquireFileLock(path string, blocking bool) (release func() error, err error) {
	return AcquireFileLockWithin(path, blocking, lockTimeout)
}

// AcquireFileLockWithin is AcquireFileLock with a wait of its own, which counts only when blocking. It is for a
// short critical section, such as the change of a configuration file: there, a long wait means that something is
// wrong.
func AcquireFileLockWithin(path string, blocking bool, timeout time.Duration) (release func() error, err error) {
	if mkErr := os.MkdirAll(filepath.Dir(path), 0o755); mkErr != nil {
		return nil, fmt.Errorf("create lock dir %s: %w", filepath.Dir(path), mkErr)
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o644)
	if err != nil {
		return nil, fmt.Errorf("open lock %s: %w", path, err)
	}
	if !blocking {
		if flockErr := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); flockErr != nil {
			_ = f.Close()
			return nil, fmt.Errorf("%s: %w", path, ErrLockBusy)
		}
	} else if flockErr := flockWithin(f, path, timeout); flockErr != nil {
		return nil, flockErr
	}
	// The file is empty while the lock is held, unless its holder writes something of its own into it: what an
	// earlier holder wrote would look current. It holds no process id, because the presence of the file says
	// nothing about the lock. A waiter gets the holder from the kernel (holder.go).
	_ = f.Truncate(0)
	return func() error {
		_ = syscall.Flock(int(f.Fd()), syscall.LOCK_UN)
		return f.Close()
	}, nil
}

// ImageBuildLockPath is the lock file of an image reference. The tag is not part of it, so every version of one
// image has one lock, and an intermediate image that several boxes share is built once. A port of the registry
// stays.
func ImageBuildLockPath(fullTag string) (string, error) {
	ref := fullTag
	if i := strings.LastIndex(ref, ":"); i > strings.LastIndex(ref, "/") {
		ref = ref[:i] // strip :<tag>, preserving any registry:port colon
	}
	cache, err := storeroot.CacheDir()
	if err != nil {
		return "", fmt.Errorf("image build lock: %w", err)
	}
	dir := filepath.Join(cache, "locks")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", fmt.Errorf("image build lock dir: %w", err)
	}
	sum := sha256.Sum256([]byte(ref))
	return filepath.Join(dir, "image-"+hex.EncodeToString(sum[:8])+".lock"), nil
}

// AcquireImageBuildLock takes the blocking per-image build lock for fullTag.
func AcquireImageBuildLock(fullTag string) (func() error, error) {
	path, err := ImageBuildLockPath(fullTag)
	if err != nil {
		return nil, err
	}
	return AcquireFileLock(path, true)
}

// AcquireLocalPkgBuildLock serializes concurrent localpkg builds sharing a source dir.
func AcquireLocalPkgBuildLock(srcDir string) (func() error, error) {
	cache, err := storeroot.CacheDir()
	if err != nil {
		return nil, fmt.Errorf("localpkg build lock: %w", err)
	}
	dir := filepath.Join(cache, "locks")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, fmt.Errorf("localpkg build lock dir: %w", err)
	}
	sum := sha256.Sum256([]byte(srcDir))
	return AcquireFileLock(filepath.Join(dir, "localpkg-"+hex.EncodeToString(sum[:8])+".lock"), true)
}
