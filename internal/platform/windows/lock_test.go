//go:build windows

package windows

import (
	"errors"
	"path/filepath"
	"testing"
)

func TestApplyLockIsExclusive(t *testing.T) {
	path := filepath.Join(t.TempDir(), "apply.lock")
	release, err := AcquireApplyLock(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := AcquireApplyLock(path); !errors.Is(err, ErrLocked) {
		t.Fatalf("second acquire: want ErrLocked, got %v", err)
	}
	if err := release(); err != nil {
		t.Fatal(err)
	}
	release2, err := AcquireApplyLock(path)
	if err != nil {
		t.Fatalf("acquire after release: %v", err)
	}
	release2()
}
