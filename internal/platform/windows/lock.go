//go:build windows

package windows

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"golang.org/x/sys/windows"
)

// ErrLocked: another process holds the apply lock.
var ErrLocked = errors.New("apply lock is held by another process")

// AcquireApplyLock takes an exclusive, non-blocking lock on a file
// (LockFileEx with LOCKFILE_EXCLUSIVE_LOCK | LOCKFILE_FAIL_IMMEDIATELY).
// https://learn.microsoft.com/windows/win32/api/fileapi/nf-fileapi-lockfileex
//
// A byte-range file lock is used instead of a named mutex: mutex ownership belongs to an OS thread and goroutines migrate
// between threads, while a file lock belongs to the handle. Windows releases
// it when the process exits, so a crash never leaves a stale lock.
func AcquireApplyLock(path string) (release func() error, err error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, fmt.Errorf("create lock directory: %w", err)
	}
	f, err := os.OpenFile(path, os.O_RDWR|os.O_CREATE, 0o600)
	if err != nil {
		return nil, fmt.Errorf("open lock file: %w", err)
	}
	h := windows.Handle(f.Fd())
	ol := new(windows.Overlapped)
	if err := windows.LockFileEx(h, windows.LOCKFILE_EXCLUSIVE_LOCK|windows.LOCKFILE_FAIL_IMMEDIATELY, 0, 1, 0, ol); err != nil {
		f.Close()
		if errors.Is(err, windows.ERROR_LOCK_VIOLATION) {
			return nil, ErrLocked
		}
		return nil, fmt.Errorf("LockFileEx: %w", err)
	}
	return func() error {
		uerr := windows.UnlockFileEx(h, 0, 1, 0, ol)
		cerr := f.Close()
		return errors.Join(uerr, cerr)
	}, nil
}
