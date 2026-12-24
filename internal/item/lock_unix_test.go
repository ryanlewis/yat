//go:build unix

package item

import (
	"bytes"
	"errors"
	"syscall"
	"testing"
	"time"
)

// A filesystem that cannot lock is used without a lock, with one warning.
func TestLockDir_UnsupportedGoesOnWithoutLock(t *testing.T) {
	for _, errno := range []syscall.Errno{syscall.ENOTSUP, syscall.EOPNOTSUPP, syscall.ENOLCK, syscall.EROFS} {
		t.Run(errno.Error(), func(t *testing.T) {
			dir := t.TempDir()

			old := flock
			flock = func(int, int) error { return errno }
			t.Cleanup(func() { flock = old })

			var buf bytes.Buffer

			oldOut := warnOut
			warnOut = &buf
			t.Cleanup(func() { warnOut = oldOut })

			unlock, err := LockDir(dir)
			if err != nil {
				t.Fatalf("LockDir: %v", err)
			}

			unlock()

			want := "warning: could not lock " + dir + ": " + errno.Error() + "; continuing without a lock\n"
			if buf.String() != want {
				t.Errorf("warning = %q, want %q", buf.String(), want)
			}
		})
	}
}

// An interrupted or busy lock is tried again; any other error is returned at once.
func TestLockDir_FlockErrors(t *testing.T) {
	for errno, want := range map[syscall.Errno]error{
		syscall.EINTR:       nil,
		syscall.EWOULDBLOCK: nil,
		syscall.EIO:         syscall.EIO,
	} {
		t.Run(errno.Error(), func(t *testing.T) {
			calls := 0
			old, oldWait := flock, lockWait
			flock = func(int, int) error {
				calls++
				if calls == 1 {
					return errno
				}

				return nil
			}
			lockWait = time.Minute

			t.Cleanup(func() { flock, lockWait = old, oldWait })

			unlock, err := LockDir(t.TempDir())
			if !errors.Is(err, want) {
				t.Fatalf("err = %v, want %v", err, want)
			}

			if err == nil {
				unlock()
			}
		})
	}
}
