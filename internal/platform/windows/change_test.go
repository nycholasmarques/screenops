//go:build windows

package windows

import (
	"errors"
	"testing"

	"github.com/nycholasmarques/screenops/internal/display"
	"github.com/nycholasmarques/screenops/internal/platform/windows/win32"
)

var testLUID = win32.LUID{LowPart: 0x1430E}

// fakeCCD builds a QDC_ALL_PATHS-like set: target 1 active on source 0,
// target 2 inactive with candidate paths on sources 0 and 1.
func fakeCCD() ([]win32.DISPLAYCONFIG_PATH_INFO, []win32.DISPLAYCONFIG_MODE_INFO) {
	var modes []win32.DISPLAYCONFIG_MODE_INFO
	var src win32.DISPLAYCONFIG_MODE_INFO
	src.ID, src.AdapterID = 0, testLUID
	src.SetSourceMode(win32.DISPLAYCONFIG_SOURCE_MODE{Width: 2560, Height: 1440, PixelFormat: 4})
	tgt := win32.DISPLAYCONFIG_MODE_INFO{InfoType: win32.DISPLAYCONFIG_MODE_INFO_TYPE_TARGET, ID: 1, AdapterID: testLUID}
	modes = append(modes, src, tgt)

	path := func(source, target uint32, active bool, srcIdx, tgtIdx uint32) win32.DISPLAYCONFIG_PATH_INFO {
		var p win32.DISPLAYCONFIG_PATH_INFO
		p.SourceInfo.AdapterID, p.SourceInfo.ID, p.SourceInfo.ModeInfoIdx = testLUID, source, srcIdx
		p.TargetInfo.AdapterID, p.TargetInfo.ID, p.TargetInfo.ModeInfoIdx = testLUID, target, tgtIdx
		p.TargetInfo.TargetAvailable = 1
		p.TargetInfo.Rotation = win32.DISPLAYCONFIG_ROTATION_IDENTITY
		if active {
			p.Flags = win32.DISPLAYCONFIG_PATH_ACTIVE
		}
		return p
	}
	inv := win32.DISPLAYCONFIG_PATH_MODE_IDX_INVALID
	return []win32.DISPLAYCONFIG_PATH_INFO{
		path(0, 1, true, 0, 1),
		path(0, 2, false, inv, inv),
		path(1, 2, false, inv, inv),
	}, modes
}

func vol(target uint32) display.Volatile {
	return display.Volatile{AdapterLUID: luidString(testLUID), TargetID: target}
}

func TestBuildConfigEnableUsesFreeSource(t *testing.T) {
	all, modes := fakeCCD()
	plan := display.Plan{Targets: []display.TargetState{
		{ID: "A", Name: "A", Enabled: true, WasEnabled: true, Primary: true, Resolution: display.Size{Width: 2560, Height: 1440}, Volatile: vol(1)},
		{ID: "B", Name: "B", Enabled: true, Position: display.Point{X: 0, Y: -1080}, Resolution: display.Size{Width: 1920, Height: 1080}, Orientation: 90, Volatile: vol(2)},
	}}
	paths, out, err := buildConfig(plan, all, modes)
	if err != nil {
		t.Fatal(err)
	}
	if len(paths) != 2 || paths[0].TargetInfo.ID != 1 || paths[1].TargetInfo.ID != 2 {
		t.Fatalf("paths: %+v", paths)
	}
	if paths[1].SourceInfo.ID != 1 {
		t.Errorf("enabled monitor must use the free source 1, got %d", paths[1].SourceInfo.ID)
	}
	for _, p := range paths {
		if p.Flags&win32.DISPLAYCONFIG_PATH_ACTIVE == 0 {
			t.Error("all built paths must be active")
		}
	}
	// A keeps its target timing; B lets Windows choose.
	if paths[0].TargetInfo.ModeInfoIdx == win32.DISPLAYCONFIG_PATH_MODE_IDX_INVALID {
		t.Error("unchanged monitor should keep its target mode")
	}
	if paths[1].TargetInfo.ModeInfoIdx != win32.DISPLAYCONFIG_PATH_MODE_IDX_INVALID {
		t.Error("new monitor should not get a target mode")
	}
	if paths[1].TargetInfo.Rotation != win32.DISPLAYCONFIG_ROTATION_ROTATE90 {
		t.Error("rotation not applied")
	}
	sm := out[paths[1].SourceInfo.ModeInfoIdx].SourceMode()
	if sm.Width != 1920 || sm.Height != 1080 || sm.Position.Y != -1080 || out[paths[1].SourceInfo.ModeInfoIdx].ID != 1 {
		t.Errorf("source mode: %+v", sm)
	}
}

// An inactive path reports UNSPECIFIED scan-line ordering; with a refresh rate
// Windows rejects that (ERROR_INVALID_PARAMETER), without one it requires it.
func TestBuildConfigTimingWithoutTargetMode(t *testing.T) {
	all, modes := fakeCCD()
	all[0].TargetInfo.ScanLineOrdering = win32.DISPLAYCONFIG_SCANLINE_ORDERING_INTERLACED
	refresh := &display.Rational{Numerator: 239999, Denominator: 1000}
	plan := display.Plan{Targets: []display.TargetState{
		{ID: "A", Name: "A", Enabled: true, WasEnabled: true, ModeChanged: true, Resolution: display.Size{Width: 2560, Height: 1440}, Volatile: vol(1)},
		{ID: "B", Name: "B", Enabled: true, Primary: true, Refresh: refresh, Resolution: display.Size{Width: 2560, Height: 1440}, Position: display.Point{X: 2560}, Volatile: vol(2)},
	}}
	paths, _, err := buildConfig(plan, all, modes)
	if err != nil {
		t.Fatal(err)
	}
	b, a := paths[0].TargetInfo, paths[1].TargetInfo
	if b.RefreshRate != (win32.DISPLAYCONFIG_RATIONAL{Numerator: 239999, Denominator: 1000}) || b.ScanLineOrdering != win32.DISPLAYCONFIG_SCANLINE_ORDERING_PROGRESSIVE {
		t.Errorf("enabled monitor with a refresh rate: %+v ordering %d", b.RefreshRate, b.ScanLineOrdering)
	}
	if a.RefreshRate != (win32.DISPLAYCONFIG_RATIONAL{}) || a.ScanLineOrdering != win32.DISPLAYCONFIG_SCANLINE_ORDERING_UNSPECIFIED {
		t.Errorf("no refresh rate: %+v ordering %d", a.RefreshRate, a.ScanLineOrdering)
	}

	// A refresh rate on a path that already has an ordering keeps it.
	plan.Targets[0].Refresh = refresh
	paths, _, err = buildConfig(plan, all, modes)
	if err != nil {
		t.Fatal(err)
	}
	if got := paths[1].TargetInfo.ScanLineOrdering; got != win32.DISPLAYCONFIG_SCANLINE_ORDERING_INTERLACED {
		t.Errorf("ordering %d, want the path's own", got)
	}
}

func TestBuildConfigDisableDropsPath(t *testing.T) {
	all, modes := fakeCCD()
	plan := display.Plan{Targets: []display.TargetState{
		{ID: "A", Enabled: true, WasEnabled: true, Primary: true, Resolution: display.Size{Width: 2560, Height: 1440}, Volatile: vol(1)},
		{ID: "B", Enabled: false, Volatile: vol(2)},
	}}
	paths, _, err := buildConfig(plan, all, modes)
	if err != nil || len(paths) != 1 {
		t.Fatalf("paths=%d err=%v", len(paths), err)
	}
}

func TestBuildConfigDetectsTopologyChange(t *testing.T) {
	all, modes := fakeCCD()
	plan := display.Plan{Targets: []display.TargetState{
		{ID: "A", Enabled: true, WasEnabled: true, Primary: true, Volatile: vol(9)},
	}}
	if _, _, err := buildConfig(plan, all, modes); !errors.Is(err, display.ErrTopologyChanged) {
		t.Fatalf("want ErrTopologyChanged, got %v", err)
	}
}

func TestNativeRoundTrip(t *testing.T) {
	paths, modes := fakeCCD()
	p2, m2, err := decodeConfig(encodeConfig(paths, modes))
	if err != nil || len(p2) != len(paths) || len(m2) != len(modes) || p2[0] != paths[0] || m2[0] != modes[0] {
		t.Fatalf("round trip failed: %v", err)
	}
	if _, _, err := decodeConfig([]byte("garbage")); err == nil {
		t.Fatal("garbage must be rejected")
	}
}
