//go:build !windows

package platform

import (
	"context"
	"log/slog"

	"github.com/nycholasmarques/screenops/internal/ddc"
	"github.com/nycholasmarques/screenops/internal/display"
)

// Name identifies the current platform implementation.
const Name = "unsupported"

// Init is a no-op on platforms without an implementation.
func Init(*slog.Logger) {}

// Provider is what the entry points need: reading and changing displays.
type Provider interface {
	display.Provider
	display.Changer
}

// NewProvider returns a provider whose every call fails with ErrUnsupported,
// so the GUI and CLI build and report the limitation explicitly instead of
// showing invented data.
func NewProvider(*slog.Logger) Provider { return unsupported{} }

// AccentColor is not available on this platform.
func AccentColor() (string, error) { return "", ErrUnsupported }

// DisplayLanguage is not available on this platform.
func DisplayLanguage() (string, error) { return "", ErrUnsupported }

// AcquireApplyLock is not available on this platform.
func AcquireApplyLock(string) (func() error, error) { return nil, ErrUnsupported }

// CheckSessionUser is not available on this platform.
func CheckSessionUser() error { return ErrUnsupported }

type unsupported struct{}

func (unsupported) Monitors(context.Context) (display.Snapshot, error) {
	return display.Snapshot{}, ErrUnsupported
}

func (unsupported) Topology(context.Context, bool) (display.RawTopology, error) {
	return display.RawTopology{}, ErrUnsupported
}

func (unsupported) Capture(context.Context) (display.NativeConfig, error) {
	return display.NativeConfig{}, ErrUnsupported
}

func (unsupported) Validate(context.Context, display.Plan) error { return ErrUnsupported }

func (unsupported) Apply(context.Context, display.Plan) error { return ErrUnsupported }

func (unsupported) Restore(context.Context, display.NativeConfig) error { return ErrUnsupported }

func (unsupported) Persist(context.Context) error { return ErrUnsupported }

// IsDisplayChangeMessage is always false: there are no Win32 messages here.
func IsDisplayChangeMessage(uint32) bool { return false }

// SetWindowDarkMode is not available here.
func SetWindowDarkMode(uintptr, bool) error { return ErrUnsupported }

// IsColorSetChangeMessage is always false: there are no Win32 messages here.
func IsColorSetChangeMessage(uint32, uintptr) bool { return false }

// CursorPos is not implemented on this platform.
func CursorPos() (int, int, error) { return 0, 0, ErrUnsupported }

// ReadDDC is not available on this platform.
func ReadDDC(context.Context) ([]ddc.Reading, error) { return nil, ErrUnsupported }

// SetDDCInput is not available on this platform.
func SetDDCInput(context.Context, string, uint8, bool) (ddc.Switch, error) {
	return ddc.Switch{}, ErrUnsupported
}

// ReadDDCDevice is not available on this platform.
func ReadDDCDevice(context.Context, string) (ddc.Reading, error) {
	return ddc.Reading{}, ErrUnsupported
}

// ReadDDCInput is not available on this platform.
func ReadDDCInput(context.Context, string) (uint32, error) { return 0, ErrUnsupported }
