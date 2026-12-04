//go:build windows && amd64

package win32

import (
	"testing"
	"unsafe"
)

func TestSourceModeRoundTrip(t *testing.T) {
	var m DISPLAYCONFIG_MODE_INFO
	want := DISPLAYCONFIG_SOURCE_MODE{Width: 3440, Height: 1440, PixelFormat: DISPLAYCONFIG_PIXELFORMAT_32BPP, Position: POINTL{-1440, -1165}}
	m.SetSourceMode(want)
	if m.InfoType != DISPLAYCONFIG_MODE_INFO_TYPE_SOURCE || m.SourceMode() != want {
		t.Fatalf("round trip: %+v", m.SourceMode())
	}
}

// Expected values are derived from the Windows SDK headers (wingdi.h, winuser.h,
// winnt.h, windef.h) for x64 with default packing (/Zp8): natural alignment,
// unions aligned to their most-aligned member.
func TestStructSizes(t *testing.T) {
	cases := []struct {
		name string
		got  uintptr
		want uintptr
	}{
		{"LUID", unsafe.Sizeof(LUID{}), 8},
		{"DISPLAYCONFIG_RATIONAL", unsafe.Sizeof(DISPLAYCONFIG_RATIONAL{}), 8},
		{"DISPLAYCONFIG_VIDEO_SIGNAL_INFO", unsafe.Sizeof(DISPLAYCONFIG_VIDEO_SIGNAL_INFO{}), 48},
		{"DISPLAYCONFIG_TARGET_MODE", unsafe.Sizeof(DISPLAYCONFIG_TARGET_MODE{}), 48},
		{"DISPLAYCONFIG_SOURCE_MODE", unsafe.Sizeof(DISPLAYCONFIG_SOURCE_MODE{}), 20},
		{"DISPLAYCONFIG_DESKTOP_IMAGE_INFO", unsafe.Sizeof(DISPLAYCONFIG_DESKTOP_IMAGE_INFO{}), 40},
		{"DISPLAYCONFIG_MODE_INFO", unsafe.Sizeof(DISPLAYCONFIG_MODE_INFO{}), 64},
		{"DISPLAYCONFIG_PATH_SOURCE_INFO", unsafe.Sizeof(DISPLAYCONFIG_PATH_SOURCE_INFO{}), 20},
		{"DISPLAYCONFIG_PATH_TARGET_INFO", unsafe.Sizeof(DISPLAYCONFIG_PATH_TARGET_INFO{}), 48},
		{"DISPLAYCONFIG_PATH_INFO", unsafe.Sizeof(DISPLAYCONFIG_PATH_INFO{}), 72},
		{"DISPLAYCONFIG_DEVICE_INFO_HEADER", unsafe.Sizeof(DISPLAYCONFIG_DEVICE_INFO_HEADER{}), 20},
		{"DISPLAYCONFIG_TARGET_DEVICE_NAME", unsafe.Sizeof(DISPLAYCONFIG_TARGET_DEVICE_NAME{}), 420},
		{"DISPLAYCONFIG_SOURCE_DEVICE_NAME", unsafe.Sizeof(DISPLAYCONFIG_SOURCE_DEVICE_NAME{}), 84},
		{"PHYSICAL_MONITOR", unsafe.Sizeof(PHYSICAL_MONITOR{}), 264}, // physicalmonitorenumerationapi.h, pack(1): 8 + 128*2
		{"DISPLAYCONFIG_ADAPTER_NAME", unsafe.Sizeof(DISPLAYCONFIG_ADAPTER_NAME{}), 276},
		{"DISPLAYCONFIG_TARGET_PREFERRED_MODE", unsafe.Sizeof(DISPLAYCONFIG_TARGET_PREFERRED_MODE{}), 80},
		{"DEVMODEW", unsafe.Sizeof(DEVMODEW{}), 220},
		{"MONITORINFOEXW", unsafe.Sizeof(MONITORINFOEXW{}), 104},
	}
	for _, c := range cases {
		if c.got != c.want {
			t.Errorf("sizeof(%s) = %d, want %d", c.name, c.got, c.want)
		}
	}
}

func TestStructOffsets(t *testing.T) {
	var mi DISPLAYCONFIG_MODE_INFO
	var pi DISPLAYCONFIG_PATH_INFO
	var ti DISPLAYCONFIG_PATH_TARGET_INFO
	var tn DISPLAYCONFIG_TARGET_DEVICE_NAME
	var pm DISPLAYCONFIG_TARGET_PREFERRED_MODE
	var dm DEVMODEW
	var mon MONITORINFOEXW
	cases := []struct {
		name string
		got  uintptr
		want uintptr
	}{
		{"MODE_INFO.adapterId", unsafe.Offsetof(mi.AdapterID), 8},
		{"MODE_INFO.union", unsafe.Offsetof(mi.union), 16},
		{"PATH_INFO.targetInfo", unsafe.Offsetof(pi.TargetInfo), 20},
		{"PATH_INFO.flags", unsafe.Offsetof(pi.Flags), 68},
		{"PATH_TARGET_INFO.outputTechnology", unsafe.Offsetof(ti.OutputTechnology), 16},
		{"PATH_TARGET_INFO.rotation", unsafe.Offsetof(ti.Rotation), 20},
		{"PATH_TARGET_INFO.refreshRate", unsafe.Offsetof(ti.RefreshRate), 28},
		{"PATH_TARGET_INFO.targetAvailable", unsafe.Offsetof(ti.TargetAvailable), 40},
		{"PATH_TARGET_INFO.statusFlags", unsafe.Offsetof(ti.StatusFlags), 44},
		{"TARGET_DEVICE_NAME.flags", unsafe.Offsetof(tn.Flags), 20},
		{"TARGET_DEVICE_NAME.edidManufactureId", unsafe.Offsetof(tn.EdidManufactureID), 28},
		{"TARGET_DEVICE_NAME.connectorInstance", unsafe.Offsetof(tn.ConnectorInstance), 32},
		{"TARGET_DEVICE_NAME.monitorFriendlyDeviceName", unsafe.Offsetof(tn.MonitorFriendlyDeviceName), 36},
		{"TARGET_DEVICE_NAME.monitorDevicePath", unsafe.Offsetof(tn.MonitorDevicePath), 164},
		{"TARGET_PREFERRED_MODE.targetMode", unsafe.Offsetof(pm.TargetMode), 32},
		{"DEVMODEW.dmFields", unsafe.Offsetof(dm.Fields), 72},
		{"DEVMODEW.dmPosition", unsafe.Offsetof(dm.Position), 76},
		{"DEVMODEW.dmDisplayOrientation", unsafe.Offsetof(dm.DisplayOrientation), 84},
		{"DEVMODEW.dmColor", unsafe.Offsetof(dm.Color), 92},
		{"DEVMODEW.dmFormName", unsafe.Offsetof(dm.FormName), 102},
		{"DEVMODEW.dmLogPixels", unsafe.Offsetof(dm.LogPixels), 166},
		{"DEVMODEW.dmBitsPerPel", unsafe.Offsetof(dm.BitsPerPel), 168},
		{"DEVMODEW.dmPelsWidth", unsafe.Offsetof(dm.PelsWidth), 172},
		{"DEVMODEW.dmDisplayFrequency", unsafe.Offsetof(dm.DisplayFrequency), 184},
		{"DEVMODEW.dmPanningHeight", unsafe.Offsetof(dm.PanningHeight), 216},
		{"MONITORINFOEXW.dwFlags", unsafe.Offsetof(mon.DwFlags), 36},
		{"MONITORINFOEXW.szDevice", unsafe.Offsetof(mon.SzDevice), 40},
	}
	for _, c := range cases {
		if c.got != c.want {
			t.Errorf("offsetof(%s) = %d, want %d", c.name, c.got, c.want)
		}
	}
}

func TestModeInfoUnionAccessors(t *testing.T) {
	var m DISPLAYCONFIG_MODE_INFO
	// Source mode: width=2560 height=1440 format=4 position=(-1440,-1165)
	put := func(off int, v uint32) {
		m.union[off] = byte(v)
		m.union[off+1] = byte(v >> 8)
		m.union[off+2] = byte(v >> 16)
		m.union[off+3] = byte(v >> 24)
	}
	put(0, 2560)
	put(4, 1440)
	put(8, DISPLAYCONFIG_PIXELFORMAT_32BPP)
	x, y := int32(-1440), int32(-1165)
	put(12, uint32(x))
	put(16, uint32(y))
	sm := m.SourceMode()
	if sm.Width != 2560 || sm.Height != 1440 || sm.Position.X != -1440 || sm.Position.Y != -1165 {
		t.Fatalf("unexpected source mode %+v", sm)
	}
}

func TestDpiContextConstant(t *testing.T) {
	v := DPI_AWARENESS_CONTEXT_PER_MONITOR_AWARE_V2
	if int(v) != -4 {
		t.Fatalf("DPI_AWARENESS_CONTEXT_PER_MONITOR_AWARE_V2 = %d, want -4", int(v))
	}
}

func TestPhysicalMonitorOffsets(t *testing.T) {
	if o := unsafe.Offsetof(PHYSICAL_MONITOR{}.Description); o != 8 {
		t.Fatalf("szPhysicalMonitorDescription at %d, want 8", o)
	}
}
