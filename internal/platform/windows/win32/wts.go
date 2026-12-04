//go:build windows

package win32

import (
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	wtsapi32                        = windows.NewLazySystemDLL("wtsapi32.dll")
	procWTSQuerySessionInformationW = wtsapi32.NewProc("WTSQuerySessionInformationW")
)

// wtsapi32.h: WTS_CURRENT_SERVER_HANDLE is (HANDLE)NULL and WTS_CURRENT_SESSION
// is ((DWORD)-1). WTS_INFO_CLASS values follow the declaration order on
// https://learn.microsoft.com/windows/win32/api/wtsapi32/ne-wtsapi32-wts_info_class
// (WTSInitialProgram = 0 … WTSUserName = 5, WTSWinStationName = 6, WTSDomainName = 7).
const (
	WTS_CURRENT_SERVER_HANDLE uintptr = 0
	WTS_CURRENT_SESSION       uint32  = 0xFFFFFFFF
	WTSUserName               uint32  = 5
	WTSDomainName             uint32  = 7
)

// WTSQuerySessionString — BOOL WTSQuerySessionInformationW(HANDLE hServer,
// DWORD SessionId, WTS_INFO_CLASS WTSInfoClass, LPWSTR *ppBuffer, DWORD *pBytesReturned).
// The buffer is released with WTSFreeMemory.
// https://learn.microsoft.com/windows/win32/api/wtsapi32/nf-wtsapi32-wtsquerysessioninformationw
func WTSQuerySessionString(session, infoClass uint32) (string, error) {
	var buf *uint16
	var n uint32
	r, _, e := procWTSQuerySessionInformationW.Call(
		WTS_CURRENT_SERVER_HANDLE,
		uintptr(session),
		uintptr(infoClass),
		uintptr(unsafe.Pointer(&buf)),
		uintptr(unsafe.Pointer(&n)),
	)
	if r == 0 {
		return "", &CallError{API: "WTSQuerySessionInformationW", Err: e}
	}
	defer windows.WTSFreeMemory(uintptr(unsafe.Pointer(buf)))
	return windows.UTF16PtrToString(buf), nil
}
