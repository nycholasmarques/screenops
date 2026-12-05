//go:build windows

package platform

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"unsafe"

	xwindows "golang.org/x/sys/windows"

	"github.com/nycholasmarques/screenops/internal/ddc"
	"github.com/nycholasmarques/screenops/internal/display"
	"github.com/nycholasmarques/screenops/internal/platform/windows"
	"github.com/nycholasmarques/screenops/internal/platform/windows/win32"
	"github.com/nycholasmarques/screenops/internal/recovery"
)

// Name identifies the current platform implementation.
const Name = "windows"

// Init prepares the process for display queries. On Windows it makes the
// process Per-Monitor DPI Aware v2 so GDI returns physical pixels; an error
// usually means the awareness was already set (e.g. by the manifest) and is
// only logged.
func Init(log *slog.Logger) {
	if err := win32.SetProcessDpiAwarenessContextPerMonitorV2(); err != nil && log != nil {
		log.Debug("SetProcessDpiAwarenessContext", "err", err)
	}
}

// Provider is what the entry points need: reading and changing displays.
type Provider interface {
	display.Provider
	display.Changer
}

// NewProvider returns the display provider for this OS.
func NewProvider(log *slog.Logger) Provider {
	return windows.New(log)
}

// AccentColor returns the system accent color as "#RRGGBB".
func AccentColor() (string, error) {
	return windows.AccentColor()
}

// DisplayLanguage returns the user's Windows display language as a BCP 47
// name such as "pt-BR".
func DisplayLanguage() (string, error) { return windows.DisplayLanguage() }

// AcquireApplyLock takes the cross-process apply lock. It returns
// ErrLocked when another process holds it.
func AcquireApplyLock(path string) (func() error, error) {
	release, err := windows.AcquireApplyLock(path)
	if errors.Is(err, windows.ErrLocked) {
		return nil, ErrLocked
	}
	return release, err
}

// CheckSessionUser fails with recovery.ErrWrongAccount when this process runs
// under a different Windows account than the user signed in to its session
// (e.g. "Run as administrator" with other credentials). Logs, the recovery
// snapshot and the apply lock are per-user, so such a process would not see
// changes made by ScreenOps in the user's session, nor they its own. A query
// failure is returned as is, never treated as a match.
func CheckSessionUser() error {
	proc, sess, err := windows.SessionUsers()
	if err != nil {
		return fmt.Errorf("could not compare this process's Windows account with the signed-in user: %w", err)
	}
	if !windows.SameAccount(proc, sess) {
		return fmt.Errorf("%w (%s); this process runs as %s. Run it from a normal terminal opened by %s, without \"Run as administrator\" under other credentials",
			recovery.ErrWrongAccount, sess, proc, sess)
	}
	return nil
}

// IsDisplayChangeMessage reports whether a window message means the display
// topology changed (WM_DISPLAYCHANGE). Used with the Wails WndProc hook.
func IsDisplayChangeMessage(msg uint32) bool { return msg == win32.WM_DISPLAYCHANGE }

// SetWindowDarkMode switches a window's frame and Mica backdrop between the
// dark and light variants (DWMWA_USE_IMMERSIVE_DARK_MODE). Call it on the UI
// thread.
func SetWindowDarkMode(hwnd uintptr, dark bool) error {
	if hwnd == 0 {
		return errors.New("SetWindowDarkMode: no window handle")
	}
	return win32.DwmSetWindowAttributeBool(hwnd, win32.DWMWA_USE_IMMERSIVE_DARK_MODE, dark)
}

// CursorPos returns the mouse cursor position in physical desktop pixels.
func CursorPos() (x, y int, err error) { return win32.CursorPos() }

// IsColorSetChangeMessage reports whether a window message announces a
// theme or accent-color change (WM_SETTINGCHANGE with "ImmersiveColorSet").
func IsColorSetChangeMessage(msg uint32, lParam uintptr) bool {
	if msg != win32.WM_SETTINGCHANGE || lParam == 0 {
		return false
	}
	// lParam is a pointer owned by the sender for the duration of the call;
	// reading it through &lParam keeps go vet's unsafe.Pointer rules.
	return xwindows.UTF16PtrToString(*(**uint16)(unsafe.Pointer(&lParam))) == "ImmersiveColorSet"
}

// ReadDDC reads the capabilities and current input source of each active
// monitor over DDC/CI (read-only).
func ReadDDC(ctx context.Context) ([]ddc.Reading, error) { return windows.ReadDDC(ctx) }

// SetDDCInput CHANGES a monitor's input source over DDC/CI (VCP 0x60), only
// to a value the monitor declares (or, with allowUndeclared, any value for a
// monitor that lists 0x60, experimental). Callers must have the user's confirmation.
func SetDDCInput(ctx context.Context, gdiDeviceName string, value uint8, allowUndeclared bool) (ddc.Switch, error) {
	return windows.SetDDCInput(ctx, gdiDeviceName, value, allowUndeclared)
}

// ReadDDCDevice reads one desktop device (\\.\DISPLAYn) over DDC/CI.
func ReadDDCDevice(ctx context.Context, gdiDeviceName string) (ddc.Reading, error) {
	return windows.ReadDDCDevice(ctx, gdiDeviceName)
}

// ReadDDCInput reads only the current input source (VCP 0x60) of one desktop
// device over DDC/CI.
func ReadDDCInput(ctx context.Context, gdiDeviceName string) (uint32, error) {
	return windows.ReadDDCInput(ctx, gdiDeviceName)
}
