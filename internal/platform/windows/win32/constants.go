//go:build windows

// Package win32 contains raw, minimal bindings to the Windows display APIs used
// by ScreenOps. Every declaration mirrors the Windows SDK; the header and the
// Microsoft Learn page are cited next to each group. Nothing here contains
// business logic.
package win32

// QueryDisplayConfig / GetDisplayConfigBufferSizes flags (wingdi.h).
// https://learn.microsoft.com/windows/win32/api/winuser/nf-winuser-querydisplayconfig
const (
	QDC_ALL_PATHS          uint32 = 0x00000001
	QDC_ONLY_ACTIVE_PATHS  uint32 = 0x00000002
	QDC_DATABASE_CURRENT   uint32 = 0x00000004
	QDC_VIRTUAL_MODE_AWARE uint32 = 0x00000010
)

// DISPLAYCONFIG_PATH_INFO.flags (wingdi.h).
const (
	DISPLAYCONFIG_PATH_ACTIVE uint32 = 0x00000001
)

// DISPLAYCONFIG_PATH_SOURCE_INFO.statusFlags (wingdi.h).
const (
	DISPLAYCONFIG_SOURCE_IN_USE uint32 = 0x00000001
)

// DISPLAYCONFIG_PATH_TARGET_INFO.statusFlags (wingdi.h).
const (
	DISPLAYCONFIG_TARGET_IN_USE                     uint32 = 0x00000001
	DISPLAYCONFIG_TARGET_FORCIBLE                   uint32 = 0x00000002
	DISPLAYCONFIG_TARGET_FORCED_AVAILABILITY_BOOT   uint32 = 0x00000004
	DISPLAYCONFIG_TARGET_FORCED_AVAILABILITY_PATH   uint32 = 0x00000008
	DISPLAYCONFIG_TARGET_FORCED_AVAILABILITY_SYSTEM uint32 = 0x00000010
	DISPLAYCONFIG_TARGET_IS_HMD                     uint32 = 0x00000020
)

// DISPLAYCONFIG_PATH_MODE_IDX_INVALID marks a path without a mode entry (wingdi.h).
const DISPLAYCONFIG_PATH_MODE_IDX_INVALID uint32 = 0xffffffff

// DISPLAYCONFIG_MODE_INFO_TYPE (wingdi.h).
const (
	DISPLAYCONFIG_MODE_INFO_TYPE_SOURCE        uint32 = 1
	DISPLAYCONFIG_MODE_INFO_TYPE_TARGET        uint32 = 2
	DISPLAYCONFIG_MODE_INFO_TYPE_DESKTOP_IMAGE uint32 = 3
)

// DISPLAYCONFIG_ROTATION (wingdi.h).
const (
	DISPLAYCONFIG_ROTATION_IDENTITY  uint32 = 1
	DISPLAYCONFIG_ROTATION_ROTATE90  uint32 = 2
	DISPLAYCONFIG_ROTATION_ROTATE180 uint32 = 3
	DISPLAYCONFIG_ROTATION_ROTATE270 uint32 = 4
)

// DISPLAYCONFIG_SCALING (wingdi.h).
const (
	DISPLAYCONFIG_SCALING_IDENTITY               uint32 = 1
	DISPLAYCONFIG_SCALING_CENTERED               uint32 = 2
	DISPLAYCONFIG_SCALING_STRETCHED              uint32 = 3
	DISPLAYCONFIG_SCALING_ASPECTRATIOCENTEREDMAX uint32 = 4
	DISPLAYCONFIG_SCALING_CUSTOM                 uint32 = 5
	DISPLAYCONFIG_SCALING_PREFERRED              uint32 = 128
)

// DISPLAYCONFIG_SCANLINE_ORDERING (wingdi.h).
const (
	DISPLAYCONFIG_SCANLINE_ORDERING_UNSPECIFIED                uint32 = 0
	DISPLAYCONFIG_SCANLINE_ORDERING_PROGRESSIVE                uint32 = 1
	DISPLAYCONFIG_SCANLINE_ORDERING_INTERLACED                 uint32 = 2
	DISPLAYCONFIG_SCANLINE_ORDERING_INTERLACED_LOWERFIELDFIRST uint32 = 3
)

// DISPLAYCONFIG_PIXELFORMAT (wingdi.h).
const (
	DISPLAYCONFIG_PIXELFORMAT_8BPP   uint32 = 1
	DISPLAYCONFIG_PIXELFORMAT_16BPP  uint32 = 2
	DISPLAYCONFIG_PIXELFORMAT_24BPP  uint32 = 3
	DISPLAYCONFIG_PIXELFORMAT_32BPP  uint32 = 4
	DISPLAYCONFIG_PIXELFORMAT_NONGDI uint32 = 5
)

// DISPLAYCONFIG_VIDEO_OUTPUT_TECHNOLOGY (wingdi.h).
// https://learn.microsoft.com/windows/win32/api/wingdi/ne-wingdi-displayconfig_video_output_technology
const (
	DISPLAYCONFIG_OUTPUT_TECHNOLOGY_OTHER                  uint32 = 0xFFFFFFFF // -1
	DISPLAYCONFIG_OUTPUT_TECHNOLOGY_HD15                   uint32 = 0
	DISPLAYCONFIG_OUTPUT_TECHNOLOGY_SVIDEO                 uint32 = 1
	DISPLAYCONFIG_OUTPUT_TECHNOLOGY_COMPOSITE_VIDEO        uint32 = 2
	DISPLAYCONFIG_OUTPUT_TECHNOLOGY_COMPONENT_VIDEO        uint32 = 3
	DISPLAYCONFIG_OUTPUT_TECHNOLOGY_DVI                    uint32 = 4
	DISPLAYCONFIG_OUTPUT_TECHNOLOGY_HDMI                   uint32 = 5
	DISPLAYCONFIG_OUTPUT_TECHNOLOGY_LVDS                   uint32 = 6
	DISPLAYCONFIG_OUTPUT_TECHNOLOGY_D_JPN                  uint32 = 8
	DISPLAYCONFIG_OUTPUT_TECHNOLOGY_SDI                    uint32 = 9
	DISPLAYCONFIG_OUTPUT_TECHNOLOGY_DISPLAYPORT_EXTERNAL   uint32 = 10
	DISPLAYCONFIG_OUTPUT_TECHNOLOGY_DISPLAYPORT_EMBEDDED   uint32 = 11
	DISPLAYCONFIG_OUTPUT_TECHNOLOGY_UDI_EXTERNAL           uint32 = 12
	DISPLAYCONFIG_OUTPUT_TECHNOLOGY_UDI_EMBEDDED           uint32 = 13
	DISPLAYCONFIG_OUTPUT_TECHNOLOGY_SDTVDONGLE             uint32 = 14
	DISPLAYCONFIG_OUTPUT_TECHNOLOGY_MIRACAST               uint32 = 15
	DISPLAYCONFIG_OUTPUT_TECHNOLOGY_INDIRECT_WIRED         uint32 = 16
	DISPLAYCONFIG_OUTPUT_TECHNOLOGY_INDIRECT_VIRTUAL       uint32 = 17
	DISPLAYCONFIG_OUTPUT_TECHNOLOGY_DISPLAYPORT_USB_TUNNEL uint32 = 18
	DISPLAYCONFIG_OUTPUT_TECHNOLOGY_INTERNAL               uint32 = 0x80000000
)

// DISPLAYCONFIG_DEVICE_INFO_TYPE (wingdi.h) — only the read-only getters used.
// https://learn.microsoft.com/windows/win32/api/wingdi/ne-wingdi-displayconfig_device_info_type
const (
	DISPLAYCONFIG_DEVICE_INFO_GET_SOURCE_NAME           uint32 = 1
	DISPLAYCONFIG_DEVICE_INFO_GET_TARGET_NAME           uint32 = 2
	DISPLAYCONFIG_DEVICE_INFO_GET_TARGET_PREFERRED_MODE uint32 = 3
	DISPLAYCONFIG_DEVICE_INFO_GET_ADAPTER_NAME          uint32 = 4
)

// DISPLAYCONFIG_TARGET_DEVICE_NAME_FLAGS bits (wingdi.h).
const (
	TargetNameFlagFriendlyNameFromEdid uint32 = 1 << 0
	TargetNameFlagFriendlyNameForced   uint32 = 1 << 1
	TargetNameFlagEdidIdsValid         uint32 = 1 << 2
)

// Win32 error codes returned directly by the CCD functions (winerror.h).
const (
	ERROR_SUCCESS             int32 = 0
	ERROR_ACCESS_DENIED       int32 = 5
	ERROR_GEN_FAILURE         int32 = 31
	ERROR_NOT_SUPPORTED       int32 = 50
	ERROR_INVALID_PARAMETER   int32 = 87
	ERROR_INSUFFICIENT_BUFFER int32 = 122
	ERROR_BAD_CONFIGURATION   int32 = 1610
)

// SetDisplayConfig flags (wingdi.h). Values and combination rules from
// https://learn.microsoft.com/windows/win32/api/winuser/nf-winuser-setdisplayconfig
// Only the flags ScreenOps uses are declared.
const (
	SDC_USE_SUPPLIED_DISPLAY_CONFIG uint32 = 0x00000020
	SDC_VALIDATE                    uint32 = 0x00000040
	SDC_APPLY                       uint32 = 0x00000080
	SDC_SAVE_TO_DATABASE            uint32 = 0x00000200
	SDC_ALLOW_CHANGES               uint32 = 0x00000400
)

// EnumDisplaySettingsExW (winuser.h).
// https://learn.microsoft.com/windows/win32/api/winuser/nf-winuser-enumdisplaysettingsexw
const (
	ENUM_CURRENT_SETTINGS  uint32 = 0xFFFFFFFF // ((DWORD)-1)
	ENUM_REGISTRY_SETTINGS uint32 = 0xFFFFFFFE // ((DWORD)-2)
	EDS_RAWMODE            uint32 = 0x00000002
	EDS_ROTATEDMODE        uint32 = 0x00000004
)

// DEVMODEW.dmDisplayOrientation (wingdi.h).
const (
	DMDO_DEFAULT uint32 = 0
	DMDO_90      uint32 = 1
	DMDO_180     uint32 = 2
	DMDO_270     uint32 = 3
)

// MONITORINFO.dwFlags (winuser.h).
const MONITORINFOF_PRIMARY uint32 = 0x00000001

// DPI_AWARENESS_CONTEXT_PER_MONITOR_AWARE_V2 is ((DPI_AWARENESS_CONTEXT)-4) (windef.h).
// https://learn.microsoft.com/windows/win32/hidpi/dpi-awareness-context
const DPI_AWARENESS_CONTEXT_PER_MONITOR_AWARE_V2 = ^uintptr(3) // -4

// WM_DISPLAYCHANGE is sent to all top-level windows when the display
// resolution or topology changes (WinUser.h: #define WM_DISPLAYCHANGE 0x007E).
// https://learn.microsoft.com/windows/win32/gdi/wm-displaychange
const WM_DISPLAYCHANGE = 0x007E

// WM_SETTINGCHANGE is broadcast after a system-wide setting changes
// (WinUser.h: #define WM_SETTINGCHANGE 0x001A); lParam may point to a string
// naming the area. "ImmersiveColorSet" is sent when the app theme or the
// accent color changes (this string is not formally documented; Wails v3.1.0
// and other Win32 apps rely on it).
// https://learn.microsoft.com/windows/win32/winmsg/wm-settingchange
const WM_SETTINGCHANGE = 0x001A
