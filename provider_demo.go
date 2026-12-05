//go:build demo

package main

// The demo build (wails3 task build:demo) shows three fictional monitors from
// memory instead of the real ones, for screenshots and recordings. Changes
// only rewrite that in-memory layout. It is never released. Run it with
// APPDATA and LOCALAPPDATA pointing to an empty folder so it does not read or
// write the real profiles, settings and logs.

import (
	"context"
	"log/slog"
	"time"

	"github.com/nycholasmarques/screenops/internal/display"
	"github.com/nycholasmarques/screenops/internal/display/displaytest"
	"github.com/nycholasmarques/screenops/internal/platform"
)

const singleInstanceID = "io.github.nycholasmarques.screenops.demo"

type demoProvider struct {
	*displaytest.Provider
	*displaytest.Changer
}

// Monitors stamps each read with the current time, as a real read would be.
func (d demoProvider) Monitors(ctx context.Context) (display.Snapshot, error) {
	s, err := d.Provider.Monitors(ctx)
	s.CapturedAt = time.Now()
	return s, err
}

func newProvider(log *slog.Logger) platform.Provider {
	log.Warn("demo build: fictional monitors, the real display configuration is never read or changed")
	p := &displaytest.Provider{Snap: display.Snapshot{SchemaVersion: 1, Monitors: demoSetup()}}
	return demoProvider{Provider: p, Changer: &displaytest.Changer{P: p}}
}

// demoSetup: a primary 27" monitor, a 24" above it and a 34" ultrawide in
// portrait on the left.
func demoSetup() []display.Monitor {
	o0, o90 := display.Orientation(0), display.Orientation(90)
	r165 := display.Rational{Numerator: 165000, Denominator: 1000}
	r144 := display.Rational{Numerator: 144000, Denominator: 1000}
	modes := func(w, h int, hz ...int) []display.Mode {
		var out []display.Mode
		for _, f := range hz {
			out = append(out, display.Mode{Width: w, Height: h, RefreshHz: f, BitsPerPixel: 32})
		}
		return append(out, display.Mode{Width: 1920, Height: 1080, RefreshHz: 60, BitsPerPixel: 32})
	}
	return []display.Monitor{
		{
			Name: "ALPHA 27Q", Connection: "DisplayPort", State: display.StateActive, Primary: true,
			Bounds: &display.Rect{X: 0, Y: 0, Width: 2560, Height: 1440}, Resolution: &display.Size{Width: 2560, Height: 1440},
			Refresh: &r165, RefreshHz: r165.Hz(), Orientation: &o0, NativeResolution: &display.Size{Width: 2560, Height: 1440},
			DiagonalInches: 27, AvailableModes: modes(2560, 1440, 165, 144, 60),
			Identity: display.Identity{ManufacturerID: "ALP", ProductCode: "1A27", SerialNumber: 0x0001ABCD, DevicePath: `\?\DISPLAY#ALP1A27#1`},
		},
		{
			Name: "BETA 34W", Connection: "DisplayPort", State: display.StateActive,
			Bounds: &display.Rect{X: -1440, Y: -1100, Width: 1440, Height: 3440}, Resolution: &display.Size{Width: 3440, Height: 1440},
			Refresh: &r144, RefreshHz: r144.Hz(), Orientation: &o90, NativeResolution: &display.Size{Width: 3440, Height: 1440},
			DiagonalInches: 34, AvailableModes: modes(3440, 1440, 144, 100, 60),
			Identity: display.Identity{ManufacturerID: "BTA", ProductCode: "2B34", SerialString: "BTA123", DevicePath: `\?\DISPLAY#BTA2B34#2`},
		},
		{
			Name: "GAMMA 24G", Connection: "HDMI", State: display.StateActive,
			Bounds: &display.Rect{X: 320, Y: -1080, Width: 1920, Height: 1080}, Resolution: &display.Size{Width: 1920, Height: 1080},
			Refresh: &r144, RefreshHz: r144.Hz(), Orientation: &o0, NativeResolution: &display.Size{Width: 1920, Height: 1080},
			DiagonalInches: 24, AvailableModes: modes(1920, 1080, 144, 60),
			Identity: display.Identity{ManufacturerID: "GMA", ProductCode: "3C24", SerialNumber: 0x00C0FFEE, DevicePath: `\?\DISPLAY#GMA3C24#3`},
		},
	}
}
