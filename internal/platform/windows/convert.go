//go:build windows

package windows

import (
	"fmt"

	"github.com/nycholasmarques/screenops/internal/platform/windows/win32"
)

// swap16 converts the CCD edidManufactureId to the big-endian order used by
// EDID bytes 8-9. The CCD field holds the raw EDID bytes read as a little-endian
// UINT16, so the bytes must be swapped before decoding the PNP letters.
// Verified against the registry EDID by the hwread test.
func swap16(v uint16) uint16 { return v<<8 | v>>8 }

func luidString(l win32.LUID) string {
	return fmt.Sprintf("%08X:%08X", uint32(l.HighPart), l.LowPart)
}

func rotationDegrees(r uint32) (int, bool) {
	switch r {
	case win32.DISPLAYCONFIG_ROTATION_IDENTITY:
		return 0, true
	case win32.DISPLAYCONFIG_ROTATION_ROTATE90:
		return 90, true
	case win32.DISPLAYCONFIG_ROTATION_ROTATE180:
		return 180, true
	case win32.DISPLAYCONFIG_ROTATION_ROTATE270:
		return 270, true
	}
	return 0, false
}

func outputTechnologyName(t uint32) string {
	switch t {
	case win32.DISPLAYCONFIG_OUTPUT_TECHNOLOGY_OTHER:
		return "Other"
	case win32.DISPLAYCONFIG_OUTPUT_TECHNOLOGY_HD15:
		return "VGA"
	case win32.DISPLAYCONFIG_OUTPUT_TECHNOLOGY_SVIDEO:
		return "S-Video"
	case win32.DISPLAYCONFIG_OUTPUT_TECHNOLOGY_COMPOSITE_VIDEO:
		return "Composite"
	case win32.DISPLAYCONFIG_OUTPUT_TECHNOLOGY_COMPONENT_VIDEO:
		return "Component"
	case win32.DISPLAYCONFIG_OUTPUT_TECHNOLOGY_DVI:
		return "DVI"
	case win32.DISPLAYCONFIG_OUTPUT_TECHNOLOGY_HDMI:
		return "HDMI"
	case win32.DISPLAYCONFIG_OUTPUT_TECHNOLOGY_LVDS:
		return "LVDS"
	case win32.DISPLAYCONFIG_OUTPUT_TECHNOLOGY_D_JPN:
		return "D-JPN"
	case win32.DISPLAYCONFIG_OUTPUT_TECHNOLOGY_SDI:
		return "SDI"
	case win32.DISPLAYCONFIG_OUTPUT_TECHNOLOGY_DISPLAYPORT_EXTERNAL:
		return "DisplayPort"
	case win32.DISPLAYCONFIG_OUTPUT_TECHNOLOGY_DISPLAYPORT_EMBEDDED:
		return "DisplayPort (embedded)"
	case win32.DISPLAYCONFIG_OUTPUT_TECHNOLOGY_UDI_EXTERNAL:
		return "UDI"
	case win32.DISPLAYCONFIG_OUTPUT_TECHNOLOGY_UDI_EMBEDDED:
		return "UDI (embedded)"
	case win32.DISPLAYCONFIG_OUTPUT_TECHNOLOGY_SDTVDONGLE:
		return "SDTV dongle"
	case win32.DISPLAYCONFIG_OUTPUT_TECHNOLOGY_MIRACAST:
		return "Miracast"
	case win32.DISPLAYCONFIG_OUTPUT_TECHNOLOGY_INDIRECT_WIRED:
		return "Indirect (wired)"
	case win32.DISPLAYCONFIG_OUTPUT_TECHNOLOGY_INDIRECT_VIRTUAL:
		return "Indirect (virtual)"
	case win32.DISPLAYCONFIG_OUTPUT_TECHNOLOGY_DISPLAYPORT_USB_TUNNEL:
		return "DisplayPort over USB-C"
	case win32.DISPLAYCONFIG_OUTPUT_TECHNOLOGY_INTERNAL:
		return "Internal"
	}
	return fmt.Sprintf("Unknown (%d)", int32(t))
}

func scalingName(s uint32) string {
	switch s {
	case win32.DISPLAYCONFIG_SCALING_IDENTITY:
		return "identity"
	case win32.DISPLAYCONFIG_SCALING_CENTERED:
		return "centered"
	case win32.DISPLAYCONFIG_SCALING_STRETCHED:
		return "stretched"
	case win32.DISPLAYCONFIG_SCALING_ASPECTRATIOCENTEREDMAX:
		return "aspectRatioCenteredMax"
	case win32.DISPLAYCONFIG_SCALING_CUSTOM:
		return "custom"
	case win32.DISPLAYCONFIG_SCALING_PREFERRED:
		return "preferred"
	}
	return fmt.Sprintf("unknown(%d)", s)
}

func modeTypeName(t uint32) string {
	switch t {
	case win32.DISPLAYCONFIG_MODE_INFO_TYPE_SOURCE:
		return "source"
	case win32.DISPLAYCONFIG_MODE_INFO_TYPE_TARGET:
		return "target"
	case win32.DISPLAYCONFIG_MODE_INFO_TYPE_DESKTOP_IMAGE:
		return "desktopImage"
	}
	return fmt.Sprintf("unknown(%d)", t)
}
