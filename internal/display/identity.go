package display

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"sort"
	"strings"
)

// plausibleSerial mirrors edid.PlausibleSerial; duplicated to keep this package
// free of parsing concerns. Placeholder values many monitors ship with are rejected.
func plausibleSerial(n uint32) bool {
	switch n {
	case 0, 1, 0x01010101, 0xFFFFFFFF:
		return false
	}
	return true
}

// identityKey returns the material hashed into the stable ID and its strength.
func identityKey(id Identity) (string, IdentityStrength) {
	base := strings.ToUpper(id.ManufacturerID) + "|" + strings.ToUpper(id.ProductCode)
	switch {
	case strings.TrimSpace(id.SerialString) != "":
		return base + "|s:" + strings.TrimSpace(id.SerialString), IdentityStrong
	case plausibleSerial(id.SerialNumber):
		return base + fmt.Sprintf("|n:%08X", id.SerialNumber), IdentityStrong
	case id.DeviceInstance != "":
		return base + "|i:" + strings.ToUpper(id.DeviceInstance), IdentityWeak
	case id.DevicePath != "":
		return base + "|p:" + strings.ToUpper(id.DevicePath), IdentityWeak
	default:
		return base + fmt.Sprintf("|c:%s:%d", strings.ToUpper(id.AdapterDevicePath), id.ConnectorInstance), IdentityWeak
	}
}

func formatID(id Identity, key string) string {
	mfg := id.ManufacturerID
	if mfg == "" {
		mfg = "UNK"
	}
	prod := id.ProductCode
	if prod == "" {
		prod = "0000"
	}
	sum := sha256.Sum256([]byte(key))
	return strings.ToUpper(mfg) + "-" + strings.ToUpper(prod) + "-" + hex.EncodeToString(sum[:4])
}

// AssignIDs sets ID, Strength and Ambiguous on every monitor. Monitors whose
// fingerprints collide (e.g. two identical units without serial numbers on the
// same device instance data) are flagged Ambiguous and disambiguated
// deterministically with a "~n" suffix ordered by device path — such IDs must
// never be trusted silently (ask the user).
func AssignIDs(ms []Monitor) {
	byID := map[string][]int{}
	for i := range ms {
		key, strength := identityKey(ms[i].Identity)
		ms[i].ID = formatID(ms[i].Identity, key)
		ms[i].Strength = strength
		ms[i].Ambiguous = false
		byID[ms[i].ID] = append(byID[ms[i].ID], i)
	}
	for id, idx := range byID {
		if len(idx) < 2 {
			continue
		}
		sort.Slice(idx, func(a, b int) bool {
			return ms[idx[a]].Identity.DevicePath < ms[idx[b]].Identity.DevicePath
		})
		for n, i := range idx {
			ms[i].ID = fmt.Sprintf("%s~%d", id, n+1)
			ms[i].Ambiguous = true
		}
	}
}
