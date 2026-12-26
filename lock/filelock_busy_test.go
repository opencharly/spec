package lock

import (
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"
)

// A holder that takes the lock again as soon as it has released it does not keep a waiter out.
func TestAWaiterGetsTheLockOfABusyHolder(t *testing.T) {
	path := filepath.Join(t.TempDir(), "busy.lock")
	held, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := flock(held); err != nil {
		t.Fatal(err)
	}
	stop, stopped := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(stopped)
		defer func() { _ = held.Close() }()
		for {
			time.Sleep(20 * time.Millisecond) // the work under the lock
			if err := syscall.Flock(int(held.Fd()), syscall.LOCK_UN); err != nil {
				t.Error(err)
			}
			select {
			case <-stop:
				return
			default:
			}
			if err := flock(held); err != nil {
				t.Error(err)
			}
		}
	}()
	for range 20 {
		release, err := AcquireFileLockWithin(path, true, 5*time.Second)
		if err != nil {
			t.Error(err)
			break
		}
		if err := release(); err != nil {
			t.Error(err)
		}
	}
	close(stop)
	<-stopped
}

// A waiter that gave up gets the lock later, and gives it back.
func TestAWaiterThatGaveUpKeepsNoLock(t *testing.T) {
	path := filepath.Join(t.TempDir(), "given-up.lock")
	release, err := AcquireFileLock(path, true)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := AcquireFileLockWithin(path, true, 10*time.Millisecond); err == nil {
		t.Fatal("two holders of one lock")
	}
	if err := release(); err != nil {
		t.Fatal(err)
	}
	if release, err = AcquireFileLockWithin(path, true, 5*time.Second); err != nil {
		t.Fatal(err)
	}
	if err := release(); err != nil {
		t.Error(err)
	}
}
