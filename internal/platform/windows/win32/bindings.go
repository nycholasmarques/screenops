//go:build windows

package win32

import (
	"errors"
	"fmt"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	user32 = windows.NewLazySystemDLL("user32.dll")

	procGetDisplayConfigBufferSizes   = user32.NewProc("GetDisplayConfigBufferSizes")
	procQueryDisplayConfig            = user32.NewProc("QueryDisplayConfig")
	procDisplayConfigGetDeviceInfo    = user32.NewProc("DisplayConfigGetDeviceInfo")
	procEnumDisplaySettingsExW        = user32.NewProc("EnumDisplaySettingsExW")
	procEnumDisplayMonitors           = user32.NewProc("EnumDisplayMonitors")
	procGetMonitorInfoW               = user32.NewProc("GetMonitorInfoW")
	procSetProcessDpiAwarenessContext = user32.NewProc("SetProcessDpiAwarenessContext")
	procSetDisplayConfig              = user32.NewProc("SetDisplayConfig")
	procGetCursorPos                  = user32.NewProc("GetCursorPos")
)

// ValidateDisplayConfig asks Windows whether the supplied configuration could
// be applied, without changing anything:
// SetDisplayConfig(..., SDC_VALIDATE | SDC_USE_SUPPLIED_DISPLAY_CONFIG).
//
// LONG SetDisplayConfig(UINT32 numPathArrayElements, DISPLAYCONFIG_PATH_INFO *pathArray,
// UINT32 numModeInfoArrayElements, DISPLAYCONFIG_MODE_INFO *modeInfoArray, UINT32 flags).
// https://learn.microsoft.com/windows/win32/api/winuser/nf-winuser-setdisplayconfig
func ValidateDisplayConfig(paths []DISPLAYCONFIG_PATH_INFO, modes []DISPLAYCONFIG_MODE_INFO) error {
	return setDisplayConfig(paths, modes, SDC_VALIDATE|SDC_USE_SUPPLIED_DISPLAY_CONFIG)
}

// ApplyDisplayConfig CHANGES the real display configuration:
// SDC_APPLY | SDC_USE_SUPPLIED_DISPLAY_CONFIG, plus SDC_SAVE_TO_DATABASE when
// save is true. Only the provider's Changer methods
// call it, and only the recovery pipeline (snapshot + confirm + rollback)
// calls those.
func ApplyDisplayConfig(paths []DISPLAYCONFIG_PATH_INFO, modes []DISPLAYCONFIG_MODE_INFO, save bool) error {
	flags := SDC_APPLY | SDC_USE_SUPPLIED_DISPLAY_CONFIG
	if save {
		flags |= SDC_SAVE_TO_DATABASE
	}
	return setDisplayConfig(paths, modes, flags)
}

func setDisplayConfig(paths []DISPLAYCONFIG_PATH_INFO, modes []DISPLAYCONFIG_MODE_INFO, flags uint32) error {
	var pPaths, pModes unsafe.Pointer
	if len(paths) > 0 {
		pPaths = unsafe.Pointer(&paths[0])
	}
	if len(modes) > 0 {
		pModes = unsafe.Pointer(&modes[0])
	}
	r, _, _ := procSetDisplayConfig.Call(
		uintptr(uint32(len(paths))),
		uintptr(pPaths),
		uintptr(uint32(len(modes))),
		uintptr(pModes),
		uintptr(flags),
	)
	return status("SetDisplayConfig", r)
}

// StatusError is a Win32 status code returned directly by an API (not via GetLastError).
type StatusError struct {
	API  string
	Code int32
}

func (e *StatusError) Error() string {
	return fmt.Sprintf("%s failed: %s (code %d)", e.API, statusName(e.Code), e.Code)
}

// APICall returns the API name and the status code, for error reports.
func (e *StatusError) APICall() (api, code string) {
	return e.API, fmt.Sprintf("%s (%d)", statusName(e.Code), e.Code)
}

// Is lets callers match with errors.Is(err, ErrInsufficientBuffer).
func (e *StatusError) Is(target error) bool {
	t, ok := target.(*StatusError)
	return ok && t.API == "" && t.Code == e.Code
}

// CallError is a failed Win32 call that reports its error via GetLastError.
type CallError struct {
	API string
	Err error
}

func (e *CallError) Error() string { return fmt.Sprintf("%s failed: %v", e.API, e.Err) }
func (e *CallError) Unwrap() error { return e.Err }

// APICall returns the API name and the error code, for error reports.
func (e *CallError) APICall() (api, code string) {
	var errno syscall.Errno
	if errors.As(e.Err, &errno) {
		return e.API, fmt.Sprintf("0x%08X (%v)", uint32(errno), errno)
	}
	return e.API, e.Err.Error()
}

// ErrInsufficientBuffer matches any StatusError with ERROR_INSUFFICIENT_BUFFER.
var ErrInsufficientBuffer = &StatusError{Code: ERROR_INSUFFICIENT_BUFFER}

func statusName(code int32) string {
	switch code {
	case ERROR_SUCCESS:
		return "ERROR_SUCCESS"
	case ERROR_ACCESS_DENIED:
		return "ERROR_ACCESS_DENIED"
	case ERROR_GEN_FAILURE:
		return "ERROR_GEN_FAILURE"
	case ERROR_NOT_SUPPORTED:
		return "ERROR_NOT_SUPPORTED"
	case ERROR_INVALID_PARAMETER:
		return "ERROR_INVALID_PARAMETER"
	case ERROR_INSUFFICIENT_BUFFER:
		return "ERROR_INSUFFICIENT_BUFFER"
	case ERROR_BAD_CONFIGURATION:
		return "ERROR_BAD_CONFIGURATION"
	default:
		return syscall.Errno(uint32(code)).Error()
	}
}

func status(api string, r uintptr) error {
	code := int32(uint32(r)) // LONG return value
	if code == ERROR_SUCCESS {
		return nil
	}
	return &StatusError{API: api, Code: code}
}

// GetDisplayConfigBufferSizes — LONG GetDisplayConfigBufferSizes(UINT32 flags, UINT32 *numPathArrayElements, UINT32 *numModeInfoArrayElements).
// https://learn.microsoft.com/windows/win32/api/winuser/nf-winuser-getdisplayconfigbuffersizes
func GetDisplayConfigBufferSizes(flags uint32) (numPaths, numModes uint32, err error) {
	r, _, _ := procGetDisplayConfigBufferSizes.Call(
		uintptr(flags),
		uintptr(unsafe.Pointer(&numPaths)),
		uintptr(unsafe.Pointer(&numModes)),
	)
	return numPaths, numModes, status("GetDisplayConfigBufferSizes", r)
}

// QueryDisplayConfig — LONG QueryDisplayConfig(UINT32 flags, UINT32 *numPathArrayElements,
// DISPLAYCONFIG_PATH_INFO *pathArray, UINT32 *numModeInfoArrayElements,
// DISPLAYCONFIG_MODE_INFO *modeInfoArray, DISPLAYCONFIG_TOPOLOGY_ID *currentTopologyId).
// currentTopologyId must be NULL unless QDC_DATABASE_CURRENT is set; it is always NULL here.
// The returned slices are truncated to the element counts written by the API.
// https://learn.microsoft.com/windows/win32/api/winuser/nf-winuser-querydisplayconfig
func QueryDisplayConfig(flags uint32, paths []DISPLAYCONFIG_PATH_INFO, modes []DISPLAYCONFIG_MODE_INFO) ([]DISPLAYCONFIG_PATH_INFO, []DISPLAYCONFIG_MODE_INFO, error) {
	if flags&QDC_DATABASE_CURRENT != 0 {
		return nil, nil, errors.New("QueryDisplayConfig: QDC_DATABASE_CURRENT is not supported by this binding")
	}
	numPaths := uint32(len(paths))
	numModes := uint32(len(modes))
	var pPaths, pModes unsafe.Pointer
	if numPaths > 0 {
		pPaths = unsafe.Pointer(&paths[0])
	}
	if numModes > 0 {
		pModes = unsafe.Pointer(&modes[0])
	}
	r, _, _ := procQueryDisplayConfig.Call(
		uintptr(flags),
		uintptr(unsafe.Pointer(&numPaths)),
		uintptr(pPaths),
		uintptr(unsafe.Pointer(&numModes)),
		uintptr(pModes),
		0,
	)
	if err := status("QueryDisplayConfig", r); err != nil {
		return nil, nil, err
	}
	return paths[:numPaths], modes[:numModes], nil
}

// DisplayConfigGetDeviceInfo — LONG DisplayConfigGetDeviceInfo(DISPLAYCONFIG_DEVICE_INFO_HEADER *requestPacket).
// header must be the first field of a correctly sized request packet whose
// Header.Type and Header.Size are already set.
// https://learn.microsoft.com/windows/win32/api/winuser/nf-winuser-displayconfiggetdeviceinfo
func DisplayConfigGetDeviceInfo(header *DISPLAYCONFIG_DEVICE_INFO_HEADER) error {
	r, _, _ := procDisplayConfigGetDeviceInfo.Call(uintptr(unsafe.Pointer(header)))
	return status("DisplayConfigGetDeviceInfo", r)
}

// GetTargetName queries DISPLAYCONFIG_DEVICE_INFO_GET_TARGET_NAME.
func GetTargetName(adapter LUID, targetID uint32) (DISPLAYCONFIG_TARGET_DEVICE_NAME, error) {
	var req DISPLAYCONFIG_TARGET_DEVICE_NAME
	req.Header = DISPLAYCONFIG_DEVICE_INFO_HEADER{
		Type: DISPLAYCONFIG_DEVICE_INFO_GET_TARGET_NAME, Size: uint32(unsafe.Sizeof(req)),
		AdapterID: adapter, ID: targetID,
	}
	err := DisplayConfigGetDeviceInfo(&req.Header)
	return req, err
}

// GetSourceName queries DISPLAYCONFIG_DEVICE_INFO_GET_SOURCE_NAME.
func GetSourceName(adapter LUID, sourceID uint32) (DISPLAYCONFIG_SOURCE_DEVICE_NAME, error) {
	var req DISPLAYCONFIG_SOURCE_DEVICE_NAME
	req.Header = DISPLAYCONFIG_DEVICE_INFO_HEADER{
		Type: DISPLAYCONFIG_DEVICE_INFO_GET_SOURCE_NAME, Size: uint32(unsafe.Sizeof(req)),
		AdapterID: adapter, ID: sourceID,
	}
	err := DisplayConfigGetDeviceInfo(&req.Header)
	return req, err
}

// GetAdapterName queries DISPLAYCONFIG_DEVICE_INFO_GET_ADAPTER_NAME.
func GetAdapterName(adapter LUID) (DISPLAYCONFIG_ADAPTER_NAME, error) {
	var req DISPLAYCONFIG_ADAPTER_NAME
	req.Header = DISPLAYCONFIG_DEVICE_INFO_HEADER{
		Type: DISPLAYCONFIG_DEVICE_INFO_GET_ADAPTER_NAME, Size: uint32(unsafe.Sizeof(req)),
		AdapterID: adapter,
	}
	err := DisplayConfigGetDeviceInfo(&req.Header)
	return req, err
}

// GetTargetPreferredMode queries DISPLAYCONFIG_DEVICE_INFO_GET_TARGET_PREFERRED_MODE.
func GetTargetPreferredMode(adapter LUID, targetID uint32) (DISPLAYCONFIG_TARGET_PREFERRED_MODE, error) {
	var req DISPLAYCONFIG_TARGET_PREFERRED_MODE
	req.Header = DISPLAYCONFIG_DEVICE_INFO_HEADER{
		Type: DISPLAYCONFIG_DEVICE_INFO_GET_TARGET_PREFERRED_MODE, Size: uint32(unsafe.Sizeof(req)),
		AdapterID: adapter, ID: targetID,
	}
	err := DisplayConfigGetDeviceInfo(&req.Header)
	return req, err
}

// EnumDisplaySettingsEx — BOOL EnumDisplaySettingsExW(LPCWSTR lpszDeviceName, DWORD iModeNum, DEVMODEW *lpDevMode, DWORD dwFlags).
// Returns ok=false when iModeNum is past the last mode (or on failure; the API
// does not distinguish via GetLastError reliably).
func EnumDisplaySettingsEx(deviceName string, modeNum uint32, flags uint32) (DEVMODEW, bool, error) {
	var dm DEVMODEW
	dm.Size = uint16(unsafe.Sizeof(dm))
	name, err := windows.UTF16PtrFromString(deviceName)
	if err != nil {
		return dm, false, err
	}
	r, _, _ := procEnumDisplaySettingsExW.Call(
		uintptr(unsafe.Pointer(name)),
		uintptr(modeNum),
		uintptr(unsafe.Pointer(&dm)),
		uintptr(flags),
	)
	return dm, r != 0, nil
}

// MonitorInfo is the result of EnumDisplayMonitors + GetMonitorInfoW for one HMONITOR.
type MonitorInfo struct {
	Handle uintptr
	Info   MONITORINFOEXW
}

// CursorPos returns the cursor position in screen coordinates (physical
// pixels for a per-monitor DPI-aware process). POINT (windef.h) has the same
// layout as POINTL.
// https://learn.microsoft.com/windows/win32/api/winuser/nf-winuser-getcursorpos
func CursorPos() (x, y int, err error) {
	var p POINTL
	r, _, e := procGetCursorPos.Call(uintptr(unsafe.Pointer(&p)))
	if r == 0 {
		return 0, 0, &CallError{API: "GetCursorPos", Err: e}
	}
	return int(p.X), int(p.Y), nil
}

// EnumMonitors enumerates all display monitors with EnumDisplayMonitors and
// fills MONITORINFOEXW for each with GetMonitorInfoW.
// https://learn.microsoft.com/windows/win32/api/winuser/nf-winuser-enumdisplaymonitors
func EnumMonitors() ([]MonitorInfo, error) {
	var out []MonitorInfo
	var cbErr error
	cb := windows.NewCallback(func(hMonitor, hdc, lprc, lparam uintptr) uintptr {
		var mi MONITORINFOEXW
		mi.CbSize = uint32(unsafe.Sizeof(mi))
		r, _, e := procGetMonitorInfoW.Call(hMonitor, uintptr(unsafe.Pointer(&mi)))
		if r == 0 {
			cbErr = fmt.Errorf("GetMonitorInfoW failed: %w", e)
			return 0 // stop enumeration
		}
		out = append(out, MonitorInfo{Handle: hMonitor, Info: mi})
		return 1
	})
	r, _, e := procEnumDisplayMonitors.Call(0, 0, cb, 0)
	if cbErr != nil {
		return nil, cbErr
	}
	if r == 0 {
		return nil, fmt.Errorf("EnumDisplayMonitors failed: %w", e)
	}
	return out, nil
}

// SetProcessDpiAwarenessContextPerMonitorV2 makes the process Per-Monitor DPI
// Aware v2 so GDI/monitor APIs report physical pixels. Fails with
// ERROR_ACCESS_DENIED if the awareness was already set (e.g. via manifest),
// which callers may treat as success.
// https://learn.microsoft.com/windows/win32/api/winuser/nf-winuser-setprocessdpiawarenesscontext
func SetProcessDpiAwarenessContextPerMonitorV2() error {
	if err := procSetProcessDpiAwarenessContext.Find(); err != nil {
		return err
	}
	r, _, e := procSetProcessDpiAwarenessContext.Call(DPI_AWARENESS_CONTEXT_PER_MONITOR_AWARE_V2)
	if r == 0 {
		return fmt.Errorf("SetProcessDpiAwarenessContext failed: %w", e)
	}
	return nil
}

// UTF16ToString converts a NUL-terminated fixed-size WCHAR array.
func UTF16ToString(s []uint16) string {
	return windows.UTF16ToString(s)
}
