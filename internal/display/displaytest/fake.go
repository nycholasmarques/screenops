// Package displaytest provides an in-memory display.Provider for unit tests.
// Besides tests, only the demo build (build tag demo, never released) uses it.
package displaytest

import (
	"context"
	"time"

	"github.com/nycholasmarques/screenops/internal/display"
)

// Provider returns canned data.
type Provider struct {
	Snap display.Snapshot
	Raw  display.RawTopology
	Err  error
}

// Monitors implements display.Provider. It returns a deep-enough copy so
// callers mutating the result do not affect later calls.
func (p *Provider) Monitors(context.Context) (display.Snapshot, error) {
	if p.Err != nil {
		return display.Snapshot{}, p.Err
	}
	s := p.Snap
	s.Monitors = append([]display.Monitor(nil), p.Snap.Monitors...)
	if s.CapturedAt.IsZero() {
		s.CapturedAt = time.Unix(0, 0).UTC()
	}
	return s, nil
}

// Topology implements display.Provider.
func (p *Provider) Topology(context.Context, bool) (display.RawTopology, error) {
	return p.Raw, p.Err
}

// ReferenceSetup returns a three-monitor layout with fictional monitors (a
// primary, a portrait ultrawide on its left, a third monitor that is off).
func ReferenceSetup() []display.Monitor {
	o0, o90 := display.Orientation(0), display.Orientation(90)
	r165 := display.Rational{Numerator: 165000, Denominator: 1000}
	return []display.Monitor{
		{
			Name: "ALPHA 27Q", Connection: "DisplayPort", State: display.StateActive, Primary: true,
			Bounds: &display.Rect{X: 0, Y: 0, Width: 2560, Height: 1440}, Resolution: &display.Size{Width: 2560, Height: 1440},
			Refresh: &r165, RefreshHz: r165.Hz(), Orientation: &o0,
			Identity: display.Identity{ManufacturerID: "ALP", ProductCode: "1A27", SerialNumber: 0x0001ABCD, DevicePath: `\\?\DISPLAY#ALP1A27#1`},
		},
		{
			Name: "BETA 34W", Connection: "DisplayPort", State: display.StateActive,
			Bounds: &display.Rect{X: -1440, Y: -1165, Width: 1440, Height: 3440}, Resolution: &display.Size{Width: 3440, Height: 1440},
			Refresh: &r165, RefreshHz: r165.Hz(), Orientation: &o90, NativeResolution: &display.Size{Width: 3440, Height: 1440},
			AvailableModes: []display.Mode{{Width: 3440, Height: 1440, RefreshHz: 165, BitsPerPixel: 32}, {Width: 3440, Height: 1440, RefreshHz: 60, BitsPerPixel: 32}, {Width: 2560, Height: 1080, RefreshHz: 60, BitsPerPixel: 32}},
			Identity:       display.Identity{ManufacturerID: "BTA", ProductCode: "2B34", SerialString: "BTA123", DevicePath: `\\?\DISPLAY#BTA2B34#2`},
		},
		{
			Name: "GAMMA 24G", Connection: "HDMI", State: display.StateDetectedDisabled, NativeResolution: &display.Size{Width: 1920, Height: 1080},
			Identity: display.Identity{ManufacturerID: "GMA", ProductCode: "3C24", DevicePath: `\\?\DISPLAY#GMA3C24#3`, DeviceInstance: `DISPLAY\GMA3C24\3`},
		},
	}
}
