// Package platform selects the OS-specific display implementation at build
// time (file suffixes / build tags). Entry points (GUI and CLI) depend only on
// this package, never on internal/platform/<os> directly, so adding a new OS
// means adding one platform_<os>.go file plus its provider package.
package platform

import (
	"errors"

	"github.com/nycholasmarques/screenops/internal/recovery"
)

var (
	// ErrUnsupported is returned on operating systems without a provider yet.
	ErrUnsupported = errors.New("display management is not implemented for this operating system yet")
	// ErrLocked: another process holds the apply lock. It matches
	// recovery.ErrLockHeld so AcquireApplyLock can be used as a recovery.LockFunc.
	ErrLocked = recovery.ErrLockHeld
)
