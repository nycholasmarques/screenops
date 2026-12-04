//go:build windows

package win32

import (
	"fmt"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	dwmapi                    = windows.NewLazySystemDLL("dwmapi.dll")
	procDwmSetWindowAttribute = dwmapi.NewProc("DwmSetWindowAttribute")
)

// DWMWA_USE_IMMERSIVE_DARK_MODE (dwmapi.h, DWMWINDOWATTRIBUTE = 20): with a
// BOOL TRUE the window frame and the Mica backdrop use dark colors. Supported
// from Windows 11 build 22000.
// https://learn.microsoft.com/windows/win32/api/dwmapi/ne-dwmapi-dwmwindowattribute
const DWMWA_USE_IMMERSIVE_DARK_MODE = 20

// DwmSetWindowAttributeBool — HRESULT DwmSetWindowAttribute(HWND hwnd,
// DWORD dwAttribute, LPCVOID pvAttribute, DWORD cbAttribute) with a 4-byte BOOL.
// https://learn.microsoft.com/windows/win32/api/dwmapi/nf-dwmapi-dwmsetwindowattribute
func DwmSetWindowAttributeBool(hwnd uintptr, attr uint32, value bool) error {
	var b int32
	if value {
		b = 1
	}
	hr, _, _ := procDwmSetWindowAttribute.Call(hwnd, uintptr(attr), uintptr(unsafe.Pointer(&b)), unsafe.Sizeof(b))
	if int32(hr) < 0 {
		return &CallError{API: "DwmSetWindowAttribute", Err: fmt.Errorf("HRESULT 0x%08X", uint32(hr))}
	}
	return nil
}
