package main

import (
	"testing"

	"github.com/wailsapp/wails/v3/pkg/application"
)

func TestWailsAccelerator(t *testing.T) {
	for in, want := range map[string]string{
		"Ctrl+Alt+M":    "Ctrl+Alt+M",
		"Shift+Win+F12": "Shift+super+F12",
		"Ctrl+W":        "Ctrl+W",
	} {
		if got := wailsAccelerator(in); got != want {
			t.Errorf("%q → %q, want %q", in, got, want)
		}
	}
}

func TestTrayPanelBounds(t *testing.T) {
	// 2560×1440 primary at 100 %, taskbar at the bottom (work area 1392 high).
	sc := &application.Screen{ScaleFactor: 1, PhysicalWorkArea: application.Rect{Width: 2560, Height: 1392}}
	// Icon near the right end of the taskbar: the panel stays inside, above it.
	got := trayPanelBounds(sc, 2500, 1420, 340, 420)
	if got.X+got.Width > 2560-8 || got.Y+got.Height > 1392-8 || got.Width != 340 || got.Height != 420 {
		t.Fatalf("bottom-right: %+v", got)
	}
	// 150 % scaling multiplies the size.
	sc.ScaleFactor = 1.5
	if got := trayPanelBounds(sc, 1200, 1420, 340, 420); got.Width != 510 || got.Height != 630 || got.X != 1200-255 {
		t.Fatalf("scaled: %+v", got)
	}
	// Taskbar at the top: work area starts at y=48; the panel goes below it.
	sc = &application.Screen{ScaleFactor: 1, PhysicalWorkArea: application.Rect{Y: 48, Width: 1920, Height: 1032}}
	if got := trayPanelBounds(sc, 1900, 20, 340, 420); got.Y != 56 || got.X != 1920-340-8 {
		t.Fatalf("top taskbar: %+v", got)
	}
}
