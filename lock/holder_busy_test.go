package lock

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"
)

// The holder is named also while other locks come and go, when the kernel's list of the locks can miss it.
func TestTheHolderIsNamedWhileOtherLocksComeAndGo(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "held.lock")
	release, err := AcquireFileLock(path, false)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = release() }()
	if !slices.Contains(flockHolderPIDs(path), os.Getpid()) {
		t.Skip("the kernel names no holder here")
	}
	stop, stopped := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(stopped)
		for {
			select {
			case <-stop:
				return
			default:
			}
			var others []func() error
			for n := range 200 {
				release, err := AcquireFileLock(filepath.Join(dir, fmt.Sprintf("%d.lock", n)), false)
				if err != nil {
					t.Error(err)
					return
				}
				others = append(others, release)
			}
			for _, release := range others {
				_ = release()
			}
		}
	}()
	missed := 0
	for range 1000 {
		if !slices.Contains(flockHolderPIDs(path), os.Getpid()) {
			missed++
		}
	}
	close(stop)
	<-stopped
	if missed > 0 {
		t.Errorf("the holder was not named %d times of 1000", missed)
	}
}

// A caller that does not wait learns the holder without becoming a waiter: nothing of its try is left to take the lock.
func TestACallerThatDoesNotWaitLearnsTheHolder(t *testing.T) {
	path := filepath.Join(t.TempDir(), "held.lock")
	release, err := AcquireFileLock(path, false)
	if err != nil {
		t.Fatal(err)
	}
	if len(flockHolderPIDs(path)) == 0 {
		t.Skip("the kernel names no holder here")
	}
	for range 100 {
		if _, err := AcquireFileLock(path, false); !errors.Is(err, ErrLockBusy) {
			t.Fatalf("a second lock: %v", err)
		}
		if got, want := Holder(path), fmt.Sprintf("pid %d (", os.Getpid()); !strings.HasPrefix(got, want) {
			t.Fatalf("the holder is %q, want %q", got, want)
		}
		_ = release()
		if release, err = AcquireFileLock(path, false); err != nil {
			t.Fatalf("the released lock: %v", err)
		}
	}
	_ = release()
}

func TestAnOpenFileNamesItsHolder(t *testing.T) {
	path := filepath.Join(t.TempDir(), "held.lock")
	release, err := AcquireFileLock(path, false)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = release() }()
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	inode := info.Sys().(*syscall.Stat_t).Ino
	if len(listedHolderPIDs(inode)) == 0 {
		t.Skip("the kernel names no holder here")
	}
	if got := openHolderPIDs(inode); !slices.Equal(got, []int{os.Getpid()}) {
		t.Errorf("the holders of the open file: %v, want this process, %d", got, os.Getpid())
	}
}
