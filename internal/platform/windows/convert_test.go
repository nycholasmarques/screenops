//go:build windows

package windows

import (
	"testing"

	"github.com/nycholasmarques/screenops/internal/edid"
	"github.com/nycholasmarques/screenops/internal/platform/windows/win32"
)

func TestDeviceInstanceFromPath(t *testing.T) {
	got, err := deviceInstanceFromPath(`\\?\DISPLAY#ALP1A27#5&2b3c4d&0&UID4352#{e6f07b5f-ee97-4a90-b076-33f57bf4eaa7}`)
	if err != nil {
		t.Fatal(err)
	}
	if want := `DISPLAY\ALP1A27\5&2b3c4d&0&UID4352`; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
	for _, bad := range []string{"", `\\?\USB#VID_1234#x#{guid}`, `\\?\DISPLAY#ALP1A27`} {
		if _, err := deviceInstanceFromPath(bad); err == nil {
			t.Errorf("expected error for %q", bad)
		}
	}
}

func TestSwap16PNP(t *testing.T) {
	// EDID bytes 8-9 for "ALP" are 0x05 0x90; read as little-endian UINT16 that is 0x9005.
	if got := edid.DecodePNPID(swap16(0x9005)); got != "ALP" {
		t.Errorf("got %q", got)
	}
}

func TestRotationDegrees(t *testing.T) {
	want := map[uint32]int{
		win32.DISPLAYCONFIG_ROTATION_IDENTITY:  0,
		win32.DISPLAYCONFIG_ROTATION_ROTATE90:  90,
		win32.DISPLAYCONFIG_ROTATION_ROTATE180: 180,
		win32.DISPLAYCONFIG_ROTATION_ROTATE270: 270,
	}
	for in, w := range want {
		if got, ok := rotationDegrees(in); !ok || got != w {
			t.Errorf("rotationDegrees(%d) = %d,%v", in, got, ok)
		}
	}
	if _, ok := rotationDegrees(0); ok {
		t.Error("0 is not a valid DISPLAYCONFIG_ROTATION")
	}
}

func TestABGRToHex(t *testing.T) {
	if got := abgrToHex(0xFFD77800); got != "#0078D7" {
		t.Errorf("got %q", got)
	}
}

func TestLUIDString(t *testing.T) {
	if got := luidString(win32.LUID{LowPart: 0x1234, HighPart: -1}); got != "FFFFFFFF:00001234" {
		t.Errorf("got %q", got)
	}
}
