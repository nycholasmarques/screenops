//go:build windows

package win32

import (
	"unsafe"

	"golang.org/x/sys/windows"
)

// DDC/CI (Monitor Configuration API, dxva2.dll). The only write is
// SetVCPFeature, and its only caller sets VCP 0x60 (Input Source) to a value
// the monitor declared, after the user confirmed.

var (
	dxva2 = windows.NewLazySystemDLL("dxva2.dll")

	procGetNumberOfPhysicalMonitorsFromHMONITOR = dxva2.NewProc("GetNumberOfPhysicalMonitorsFromHMONITOR")
	procGetPhysicalMonitorsFromHMONITOR         = dxva2.NewProc("GetPhysicalMonitorsFromHMONITOR")
	procDestroyPhysicalMonitors                 = dxva2.NewProc("DestroyPhysicalMonitors")
	procGetCapabilitiesStringLength             = dxva2.NewProc("GetCapabilitiesStringLength")
	procCapabilitiesRequestAndCapabilitiesReply = dxva2.NewProc("CapabilitiesRequestAndCapabilitiesReply")
	procGetVCPFeatureAndVCPFeatureReply         = dxva2.NewProc("GetVCPFeatureAndVCPFeatureReply")
	procSetVCPFeature                           = dxva2.NewProc("SetVCPFeature")
)

// PHYSICAL_MONITOR_DESCRIPTION_SIZE (physicalmonitorenumerationapi.h).
const PHYSICAL_MONITOR_DESCRIPTION_SIZE = 128

// PHYSICAL_MONITOR (physicalmonitorenumerationapi.h):
//
//	typedef struct _PHYSICAL_MONITOR {
//	  HANDLE hPhysicalMonitor;
//	  WCHAR  szPhysicalMonitorDescription[PHYSICAL_MONITOR_DESCRIPTION_SIZE];
//	} PHYSICAL_MONITOR;
//
// The SDK header wraps it in #pragma pack(push, 1); on x64 the layout is the
// same as with natural alignment (handle at 0, description at 8, 264 bytes).
// https://learn.microsoft.com/windows/win32/api/physicalmonitorenumerationapi/ns-physicalmonitorenumerationapi-physical_monitor
type PHYSICAL_MONITOR struct {
	Handle      windows.Handle
	Description [PHYSICAL_MONITOR_DESCRIPTION_SIZE]uint16
}

// PhysicalMonitors returns the physical monitors behind an HMONITOR. Release
// them with DestroyPhysicalMonitors.
//
// BOOL GetNumberOfPhysicalMonitorsFromHMONITOR(HMONITOR, LPDWORD);
// BOOL GetPhysicalMonitorsFromHMONITOR(HMONITOR, DWORD, LPPHYSICAL_MONITOR);
// https://learn.microsoft.com/windows/win32/api/physicalmonitorenumerationapi/nf-physicalmonitorenumerationapi-getphysicalmonitorsfromhmonitor
func PhysicalMonitors(hMonitor uintptr) ([]PHYSICAL_MONITOR, error) {
	var n uint32
	r, _, e := procGetNumberOfPhysicalMonitorsFromHMONITOR.Call(hMonitor, uintptr(unsafe.Pointer(&n)))
	if r == 0 {
		return nil, &CallError{API: "GetNumberOfPhysicalMonitorsFromHMONITOR", Err: e}
	}
	if n == 0 {
		return nil, nil
	}
	pm := make([]PHYSICAL_MONITOR, n)
	r, _, e = procGetPhysicalMonitorsFromHMONITOR.Call(hMonitor, uintptr(n), uintptr(unsafe.Pointer(&pm[0])))
	if r == 0 {
		return nil, &CallError{API: "GetPhysicalMonitorsFromHMONITOR", Err: e}
	}
	return pm, nil
}

// DestroyPhysicalMonitors closes the handles from PhysicalMonitors.
//
// BOOL DestroyPhysicalMonitors(DWORD, LPPHYSICAL_MONITOR);
// https://learn.microsoft.com/windows/win32/api/physicalmonitorenumerationapi/nf-physicalmonitorenumerationapi-destroyphysicalmonitors
func DestroyPhysicalMonitors(pm []PHYSICAL_MONITOR) error {
	if len(pm) == 0 {
		return nil
	}
	r, _, e := procDestroyPhysicalMonitors.Call(uintptr(len(pm)), uintptr(unsafe.Pointer(&pm[0])))
	if r == 0 {
		return &CallError{API: "DestroyPhysicalMonitors", Err: e}
	}
	return nil
}

// CapabilitiesString reads the monitor's MCCS capabilities string (ASCII).
// Each call can take several seconds (I²C).
//
// BOOL GetCapabilitiesStringLength(HANDLE, LPDWORD) — length includes the NUL;
// BOOL CapabilitiesRequestAndCapabilitiesReply(HANDLE, LPSTR, DWORD).
// https://learn.microsoft.com/windows/win32/api/lowlevelmonitorconfigurationapi/nf-lowlevelmonitorconfigurationapi-capabilitiesrequestandcapabilitiesreply
func CapabilitiesString(h windows.Handle) (string, error) {
	var n uint32
	r, _, e := procGetCapabilitiesStringLength.Call(uintptr(h), uintptr(unsafe.Pointer(&n)))
	if r == 0 {
		return "", &CallError{API: "GetCapabilitiesStringLength", Err: e}
	}
	if n == 0 {
		return "", nil
	}
	buf := make([]byte, n)
	r, _, e = procCapabilitiesRequestAndCapabilitiesReply.Call(uintptr(h), uintptr(unsafe.Pointer(&buf[0])), uintptr(n))
	if r == 0 {
		return "", &CallError{API: "CapabilitiesRequestAndCapabilitiesReply", Err: e}
	}
	return windows.ByteSliceToString(buf), nil
}

// GetVCPFeature reads one VCP code: its current and maximum value (the
// maximum is undefined for non-continuous codes such as 0x60). About 40 ms.
//
// BOOL GetVCPFeatureAndVCPFeatureReply(HANDLE, BYTE, LPMC_VCP_CODE_TYPE, LPDWORD, LPDWORD);
// https://learn.microsoft.com/windows/win32/api/lowlevelmonitorconfigurationapi/nf-lowlevelmonitorconfigurationapi-getvcpfeatureandvcpfeaturereply
func GetVCPFeature(h windows.Handle, code byte) (current, maximum uint32, err error) {
	r, _, e := procGetVCPFeatureAndVCPFeatureReply.Call(uintptr(h), uintptr(code), 0,
		uintptr(unsafe.Pointer(&current)), uintptr(unsafe.Pointer(&maximum)))
	if r == 0 {
		return 0, 0, &CallError{API: "GetVCPFeatureAndVCPFeatureReply", Err: e}
	}
	return current, maximum, nil
}

// SetVCPFeature CHANGES a monitor setting: it sends the DDC/CI "Set VCP
// Feature" command. About 50 ms. Microsoft warns that many monitors implement
// MCCS partially, so only validated codes and values may be sent.
//
// BOOL SetVCPFeature(HANDLE hMonitor, BYTE bVCPCode, DWORD dwNewValue);
// https://learn.microsoft.com/windows/win32/api/lowlevelmonitorconfigurationapi/nf-lowlevelmonitorconfigurationapi-setvcpfeature
func SetVCPFeature(h windows.Handle, code byte, value uint32) error {
	r, _, e := procSetVCPFeature.Call(uintptr(h), uintptr(code), uintptr(value))
	if r == 0 {
		return &CallError{API: "SetVCPFeature", Err: e}
	}
	return nil
}
