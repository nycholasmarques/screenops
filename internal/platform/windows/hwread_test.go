//go:build windows && hwread

// Read-only tests against the real display hardware. Run with:
//
//	go test -tags hwread -count=1 -v ./internal/platform/...
//
// They never change display settings.
package windows

import (
	"context"
	"encoding/json"
	"reflect"
	"testing"

	"github.com/nycholasmarques/screenops/internal/display"
	"github.com/nycholasmarques/screenops/internal/edid"
	"github.com/nycholasmarques/screenops/internal/platform/windows/win32"
)

func TestHWSnapshot(t *testing.T) {
	_ = win32.SetProcessDpiAwarenessContextPerMonitorV2()
	mgr := display.NewManager(New(nil))
	ctx := context.Background()

	before, err := mgr.Topology(ctx, true)
	if err != nil {
		t.Fatal(err)
	}

	s1, err := mgr.Snapshot(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(s1.Monitors) == 0 {
		t.Fatal("no monitors reported")
	}
	out, _ := json.MarshalIndent(s1, "", "  ")
	t.Logf("snapshot:\n%s", out)

	primaries := 0
	for _, m := range s1.Monitors {
		if m.Primary {
			primaries++
			if m.Bounds == nil || m.Bounds.X != 0 || m.Bounds.Y != 0 {
				t.Errorf("primary %s is not at (0,0): %+v", m.ID, m.Bounds)
			}
		}
		if m.State == display.StateActive && (m.Bounds == nil || m.Refresh == nil || m.Orientation == nil) {
			t.Errorf("active monitor %s is missing bounds/refresh/orientation: %+v", m.ID, m.Unavailable)
		}
		if m.Orientation != nil && m.Bounds != nil && m.NativeResolution != nil && m.Orientation.Portrait() {
			if m.Bounds.Height < m.Bounds.Width {
				t.Errorf("portrait monitor %s has landscape bounds %+v", m.ID, m.Bounds)
			}
		}
		if m.Resolution != nil && len(m.AvailableModes) > 0 {
			found := false
			for _, md := range m.AvailableModes {
				if md.Width == m.Resolution.Width && md.Height == m.Resolution.Height {
					found = true
					break
				}
			}
			if !found {
				t.Errorf("%s: current resolution %+v not in available modes (orientation convention mismatch?)", m.ID, *m.Resolution)
			}
		}
		if m.Ambiguous {
			t.Logf("WARNING: %s is ambiguous", m.ID)
		}
	}
	if len(s1.Warnings) > 0 {
		t.Errorf("snapshot warnings (CCD/GDI disagreement): %v", s1.Warnings)
	}
	if primaries != 1 {
		t.Errorf("expected exactly 1 primary, got %d", primaries)
	}

	// IDs must be stable across consecutive reads.
	s2, err := mgr.Snapshot(ctx)
	if err != nil {
		t.Fatal(err)
	}
	ids := func(s display.Snapshot) []string {
		var out []string
		for _, m := range s.Monitors {
			out = append(out, m.ID)
		}
		return out
	}
	if !reflect.DeepEqual(ids(s1), ids(s2)) {
		t.Errorf("ids changed between reads: %v vs %v", ids(s1), ids(s2))
	}

	after, err := mgr.Topology(ctx, true)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(before, after) {
		t.Error("topology changed during a read-only test")
	}
}

// The CCD EDID ids (after swap16) must agree with the registry EDID.
func TestHWManufacturerIDsAgree(t *testing.T) {
	paths, _, err := queryConfig(win32.QDC_ONLY_ACTIVE_PATHS)
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range paths {
		tn, err := win32.GetTargetName(path.TargetInfo.AdapterID, path.TargetInfo.ID)
		if err != nil {
			t.Fatal(err)
		}
		if tn.Flags&win32.TargetNameFlagEdidIdsValid == 0 {
			t.Logf("target %d: CCD EDID ids not valid, skipping", path.TargetInfo.ID)
			continue
		}
		_, raw, err := readEDID(win32.UTF16ToString(tn.MonitorDevicePath[:]))
		if err != nil {
			t.Logf("target %d: registry EDID unavailable: %v", path.TargetInfo.ID, err)
			continue
		}
		info, err := edid.Parse(raw)
		if err != nil {
			t.Errorf("target %d: %v", path.TargetInfo.ID, err)
			continue
		}
		ccdMfg := edid.DecodePNPID(swap16(tn.EdidManufactureID))
		if ccdMfg != info.ManufacturerID {
			t.Errorf("target %d: CCD manufacturer %q (raw %#04x) != EDID %q", path.TargetInfo.ID, ccdMfg, tn.EdidManufactureID, info.ManufacturerID)
		}
		if tn.EdidProductCodeID != info.ProductCode {
			t.Errorf("target %d: CCD product %04X != EDID %04X", path.TargetInfo.ID, tn.EdidProductCodeID, info.ProductCode)
		}
		t.Logf("target %d: %s-%04X name=%q serialNum=%#x serialStr=%q", path.TargetInfo.ID, info.ManufacturerID, info.ProductCode, info.Name, info.SerialNumber, info.SerialString)
	}
}

// TestSessionUsersMatchInNormalTerminal expects the test to run from a normal
// terminal of the signed-in user (the supported way to use ScreenOps).
func TestSessionUsersMatchInNormalTerminal(t *testing.T) {
	proc, sess, err := SessionUsers()
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("process account %q, session user %q", proc, sess)
	if !SameAccount(proc, sess) {
		t.Fatalf("process account %q differs from session user %q", proc, sess)
	}
}
