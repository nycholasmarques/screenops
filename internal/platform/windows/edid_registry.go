//go:build windows

package windows

import (
	"errors"
	"fmt"
	"strings"

	"golang.org/x/sys/windows/registry"
)

// deviceInstanceFromPath converts a CCD monitorDevicePath such as
//
//	\\?\DISPLAY#AUS27AF#5&2b3c4d&0&UID4352#{e6f07b5f-ee97-4a90-b076-33f57bf4eaa7}
//
// into the PnP device instance ID "DISPLAY\AUS27AF\5&2b3c4d&0&UID4352".
func deviceInstanceFromPath(devicePath string) (string, error) {
	s := strings.TrimPrefix(devicePath, `\\?\`)
	if i := strings.LastIndex(s, "#{"); i >= 0 {
		s = s[:i]
	}
	parts := strings.Split(s, "#")
	if len(parts) != 3 || !strings.EqualFold(parts[0], "DISPLAY") || parts[1] == "" || parts[2] == "" {
		return "", fmt.Errorf("unexpected monitor device path format %q", devicePath)
	}
	return strings.Join(parts, `\`), nil
}

// readEDID reads the raw EDID that Windows caches for the monitor at
// HKLM\SYSTEM\CurrentControlSet\Enum\<instance>\Device Parameters\EDID.
// Read-only access; no administrator rights required.
func readEDID(devicePath string) (instance string, raw []byte, err error) {
	instance, err = deviceInstanceFromPath(devicePath)
	if err != nil {
		return "", nil, err
	}
	keyPath := `SYSTEM\CurrentControlSet\Enum\` + instance + `\Device Parameters`
	k, err := registry.OpenKey(registry.LOCAL_MACHINE, keyPath, registry.QUERY_VALUE)
	if err != nil {
		return instance, nil, fmt.Errorf("open HKLM\\%s: %w", keyPath, err)
	}
	defer k.Close()
	raw, _, err = k.GetBinaryValue("EDID")
	if err != nil {
		return instance, nil, fmt.Errorf("read EDID value: %w", err)
	}
	if len(raw) == 0 {
		return instance, nil, errors.New("EDID value is empty")
	}
	return instance, raw, nil
}
