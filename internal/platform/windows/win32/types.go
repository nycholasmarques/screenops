//go:build windows

package win32

import "encoding/binary"

// All structs below mirror wingdi.h / winuser.h for amd64. Sizes and offsets are
// asserted in layout_test.go. Unions are represented by their largest member as
// a byte array with typed accessors, so Go never reinterprets memory with a
// different alignment than C.

// LUID (winnt.h): { DWORD LowPart; LONG HighPart; } — 8 bytes, 4-byte aligned.
type LUID struct {
	LowPart  uint32
	HighPart int32
}

// POINTL (windef.h).
type POINTL struct {
	X, Y int32
}

// RECT / RECTL (windef.h).
type RECT struct {
	Left, Top, Right, Bottom int32
}

// DISPLAYCONFIG_RATIONAL (wingdi.h) — 8 bytes.
type DISPLAYCONFIG_RATIONAL struct {
	Numerator   uint32
	Denominator uint32
}

// DISPLAYCONFIG_2DREGION (wingdi.h) — 8 bytes.
type DISPLAYCONFIG_2DREGION struct {
	Cx, Cy uint32
}

// DISPLAYCONFIG_VIDEO_SIGNAL_INFO (wingdi.h) — 48 bytes.
// The anonymous union { AdditionalSignalInfo bitfield; UINT32 videoStandard; }
// is a single UINT32 (VideoStandard).
type DISPLAYCONFIG_VIDEO_SIGNAL_INFO struct {
	PixelRate        uint64
	HSyncFreq        DISPLAYCONFIG_RATIONAL
	VSyncFreq        DISPLAYCONFIG_RATIONAL
	ActiveSize       DISPLAYCONFIG_2DREGION
	TotalSize        DISPLAYCONFIG_2DREGION
	VideoStandard    uint32
	ScanLineOrdering uint32
}

// DISPLAYCONFIG_TARGET_MODE (wingdi.h) — 48 bytes.
type DISPLAYCONFIG_TARGET_MODE struct {
	TargetVideoSignalInfo DISPLAYCONFIG_VIDEO_SIGNAL_INFO
}

// DISPLAYCONFIG_SOURCE_MODE (wingdi.h) — 20 bytes.
type DISPLAYCONFIG_SOURCE_MODE struct {
	Width       uint32
	Height      uint32
	PixelFormat uint32
	Position    POINTL
}

// DISPLAYCONFIG_DESKTOP_IMAGE_INFO (wingdi.h) — 40 bytes.
type DISPLAYCONFIG_DESKTOP_IMAGE_INFO struct {
	PathSourceSize     POINTL
	DesktopImageRegion RECT
	DesktopImageClip   RECT
}

// DISPLAYCONFIG_MODE_INFO (wingdi.h) — 64 bytes.
//
//	DISPLAYCONFIG_MODE_INFO_TYPE infoType; // 0
//	UINT32 id;                            // 4
//	LUID adapterId;                       // 8
//	union { targetMode; sourceMode; desktopImageInfo; } // 16, 8-byte aligned (UINT64 inside targetMode)
type DISPLAYCONFIG_MODE_INFO struct {
	_         [0]uint64 // force 8-byte struct alignment like the C union (first: a trailing zero-size field would add padding)
	InfoType  uint32
	ID        uint32
	AdapterID LUID
	union     [48]byte
}

// TargetMode returns the union as DISPLAYCONFIG_TARGET_MODE. Only valid when
// InfoType == DISPLAYCONFIG_MODE_INFO_TYPE_TARGET.
func (m *DISPLAYCONFIG_MODE_INFO) TargetMode() DISPLAYCONFIG_TARGET_MODE {
	b := m.union[:]
	le := binary.LittleEndian
	return DISPLAYCONFIG_TARGET_MODE{TargetVideoSignalInfo: DISPLAYCONFIG_VIDEO_SIGNAL_INFO{
		PixelRate:        le.Uint64(b[0:]),
		HSyncFreq:        DISPLAYCONFIG_RATIONAL{le.Uint32(b[8:]), le.Uint32(b[12:])},
		VSyncFreq:        DISPLAYCONFIG_RATIONAL{le.Uint32(b[16:]), le.Uint32(b[20:])},
		ActiveSize:       DISPLAYCONFIG_2DREGION{le.Uint32(b[24:]), le.Uint32(b[28:])},
		TotalSize:        DISPLAYCONFIG_2DREGION{le.Uint32(b[32:]), le.Uint32(b[36:])},
		VideoStandard:    le.Uint32(b[40:]),
		ScanLineOrdering: le.Uint32(b[44:]),
	}}
}

// SourceMode returns the union as DISPLAYCONFIG_SOURCE_MODE. Only valid when
// InfoType == DISPLAYCONFIG_MODE_INFO_TYPE_SOURCE.
func (m *DISPLAYCONFIG_MODE_INFO) SourceMode() DISPLAYCONFIG_SOURCE_MODE {
	b := m.union[:]
	le := binary.LittleEndian
	return DISPLAYCONFIG_SOURCE_MODE{
		Width:       le.Uint32(b[0:]),
		Height:      le.Uint32(b[4:]),
		PixelFormat: le.Uint32(b[8:]),
		Position:    POINTL{int32(le.Uint32(b[12:])), int32(le.Uint32(b[16:]))},
	}
}

// SetSourceMode stores s in the union and sets InfoType to SOURCE. Layout as in
// SourceMode (wingdi.h DISPLAYCONFIG_SOURCE_MODE: width, height, pixelFormat, position).
func (m *DISPLAYCONFIG_MODE_INFO) SetSourceMode(s DISPLAYCONFIG_SOURCE_MODE) {
	m.InfoType = DISPLAYCONFIG_MODE_INFO_TYPE_SOURCE
	m.union = [48]byte{}
	b := m.union[:]
	le := binary.LittleEndian
	le.PutUint32(b[0:], s.Width)
	le.PutUint32(b[4:], s.Height)
	le.PutUint32(b[8:], s.PixelFormat)
	le.PutUint32(b[12:], uint32(s.Position.X))
	le.PutUint32(b[16:], uint32(s.Position.Y))
}

// DesktopImageInfo returns the union as DISPLAYCONFIG_DESKTOP_IMAGE_INFO. Only
// valid when InfoType == DISPLAYCONFIG_MODE_INFO_TYPE_DESKTOP_IMAGE.
func (m *DISPLAYCONFIG_MODE_INFO) DesktopImageInfo() DISPLAYCONFIG_DESKTOP_IMAGE_INFO {
	b := m.union[:]
	le := binary.LittleEndian
	i32 := func(o int) int32 { return int32(le.Uint32(b[o:])) }
	return DISPLAYCONFIG_DESKTOP_IMAGE_INFO{
		PathSourceSize:     POINTL{i32(0), i32(4)},
		DesktopImageRegion: RECT{i32(8), i32(12), i32(16), i32(20)},
		DesktopImageClip:   RECT{i32(24), i32(28), i32(32), i32(36)},
	}
}

// DISPLAYCONFIG_PATH_SOURCE_INFO (wingdi.h) — 20 bytes.
// ModeInfoIdx is the union { UINT32 modeInfoIdx; struct { cloneGroupId:16; sourceModeInfoIdx:16; } };
// the bitfield form is only used with QDC_VIRTUAL_MODE_AWARE, which ScreenOps does not request.
type DISPLAYCONFIG_PATH_SOURCE_INFO struct {
	AdapterID   LUID
	ID          uint32
	ModeInfoIdx uint32
	StatusFlags uint32
}

// DISPLAYCONFIG_PATH_TARGET_INFO (wingdi.h) — 48 bytes.
type DISPLAYCONFIG_PATH_TARGET_INFO struct {
	AdapterID        LUID
	ID               uint32
	ModeInfoIdx      uint32 // union, see DISPLAYCONFIG_PATH_SOURCE_INFO
	OutputTechnology uint32
	Rotation         uint32
	Scaling          uint32
	RefreshRate      DISPLAYCONFIG_RATIONAL
	ScanLineOrdering uint32
	TargetAvailable  int32 // BOOL
	StatusFlags      uint32
}

// DISPLAYCONFIG_PATH_INFO (wingdi.h) — 72 bytes.
type DISPLAYCONFIG_PATH_INFO struct {
	SourceInfo DISPLAYCONFIG_PATH_SOURCE_INFO
	TargetInfo DISPLAYCONFIG_PATH_TARGET_INFO
	Flags      uint32
}

// DISPLAYCONFIG_DEVICE_INFO_HEADER (wingdi.h) — 20 bytes.
type DISPLAYCONFIG_DEVICE_INFO_HEADER struct {
	Type      uint32
	Size      uint32
	AdapterID LUID
	ID        uint32
}

// DISPLAYCONFIG_TARGET_DEVICE_NAME (wingdi.h) — 420 bytes.
// https://learn.microsoft.com/windows/win32/api/wingdi/ns-wingdi-displayconfig_target_device_name
type DISPLAYCONFIG_TARGET_DEVICE_NAME struct {
	Header                    DISPLAYCONFIG_DEVICE_INFO_HEADER
	Flags                     uint32 // DISPLAYCONFIG_TARGET_DEVICE_NAME_FLAGS (bitfield union)
	OutputTechnology          uint32
	EdidManufactureID         uint16
	EdidProductCodeID         uint16
	ConnectorInstance         uint32
	MonitorFriendlyDeviceName [64]uint16
	MonitorDevicePath         [128]uint16
}

// DISPLAYCONFIG_SOURCE_DEVICE_NAME (wingdi.h) — 84 bytes.
type DISPLAYCONFIG_SOURCE_DEVICE_NAME struct {
	Header            DISPLAYCONFIG_DEVICE_INFO_HEADER
	ViewGdiDeviceName [32]uint16
}

// DISPLAYCONFIG_ADAPTER_NAME (wingdi.h) — 276 bytes.
type DISPLAYCONFIG_ADAPTER_NAME struct {
	Header            DISPLAYCONFIG_DEVICE_INFO_HEADER
	AdapterDevicePath [128]uint16
}

// DISPLAYCONFIG_TARGET_PREFERRED_MODE (wingdi.h) — 80 bytes.
// targetMode contains a UINT64 so it is 8-byte aligned (offset 32, not 28).
type DISPLAYCONFIG_TARGET_PREFERRED_MODE struct {
	Header     DISPLAYCONFIG_DEVICE_INFO_HEADER
	Width      uint32
	Height     uint32
	TargetMode DISPLAYCONFIG_TARGET_MODE
}

// DEVMODEW (wingdi.h), display variant of the unions — 220 bytes.
// https://learn.microsoft.com/windows/win32/api/wingdi/ns-wingdi-devmodew
type DEVMODEW struct {
	DeviceName    [32]uint16
	SpecVersion   uint16
	DriverVersion uint16
	Size          uint16
	DriverExtra   uint16
	Fields        uint32
	// union { printer fields; struct { POINTL dmPosition; DWORD dmDisplayOrientation; DWORD dmDisplayFixedOutput; } }
	Position           POINTL
	DisplayOrientation uint32
	DisplayFixedOutput uint32
	Color              int16
	Duplex             int16
	YResolution        int16
	TTOption           int16
	Collate            int16
	FormName           [32]uint16
	LogPixels          uint16
	BitsPerPel         uint32
	PelsWidth          uint32
	PelsHeight         uint32
	DisplayFlags       uint32 // union { dmDisplayFlags; dmNup; }
	DisplayFrequency   uint32
	ICMMethod          uint32
	ICMIntent          uint32
	MediaType          uint32
	DitherType         uint32
	Reserved1          uint32
	Reserved2          uint32
	PanningWidth       uint32
	PanningHeight      uint32
}

// MONITORINFOEXW (winuser.h) — 104 bytes.
type MONITORINFOEXW struct {
	CbSize    uint32
	RcMonitor RECT
	RcWork    RECT
	DwFlags   uint32
	SzDevice  [32]uint16
}
