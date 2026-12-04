//go:build windows

package windows

import (
	"fmt"

	"golang.org/x/sys/windows/registry"
)

// AccentColor returns the Windows accent color as "#RRGGBB", read from
// HKCU\Software\Microsoft\Windows\DWM\AccentColor (DWORD, 0xAABBGGRR).
// Returns an error if the value is not present; callers fall back to the
// DESIGN.md default and must not treat this as fatal.
func AccentColor() (string, error) {
	k, err := registry.OpenKey(registry.CURRENT_USER, `Software\Microsoft\Windows\DWM`, registry.QUERY_VALUE)
	if err != nil {
		return "", fmt.Errorf("open DWM key: %w", err)
	}
	defer k.Close()
	v, _, err := k.GetIntegerValue("AccentColor")
	if err != nil {
		return "", fmt.Errorf("read AccentColor: %w", err)
	}
	return abgrToHex(uint32(v)), nil
}

func abgrToHex(v uint32) string {
	r, g, b := v&0xFF, (v>>8)&0xFF, (v>>16)&0xFF
	return fmt.Sprintf("#%02X%02X%02X", r, g, b)
}
