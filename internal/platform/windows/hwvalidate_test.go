//go:build windows && hwread

package windows

import (
	"encoding/json"
	"testing"

	"github.com/nycholasmarques/screenops/internal/platform/windows/win32"
)

// SetDisplayConfig with SDC_VALIDATE only. These calls never
// change the display configuration (SDC_APPLY is not reachable from the
// binding), so they belong to the read-only hwread suite.

func TestHWValidateCurrentConfig(t *testing.T) {
	before := topologyFingerprint(t)

	paths, modes, err := queryConfig(win32.QDC_ONLY_ACTIVE_PATHS)
	if err != nil {
		t.Fatal(err)
	}
	if err := win32.ValidateDisplayConfig(paths, modes); err != nil {
		t.Fatalf("current active config should validate: %v", err)
	}

	// With QDC_ALL_PATHS the array also holds inactive paths; only paths
	// flagged DISPLAYCONFIG_PATH_ACTIVE are applied, so this must validate too.
	all, allModes, err := queryConfig(win32.QDC_ALL_PATHS)
	if err != nil {
		t.Fatal(err)
	}
	if err := win32.ValidateDisplayConfig(all, allModes); err != nil {
		t.Errorf("current config from QDC_ALL_PATHS should validate: %v", err)
	}

	if after := topologyFingerprint(t); after != before {
		t.Fatalf("topology changed during validate-only test:\nbefore %s\nafter  %s", before, after)
	}
}

func TestHWValidateRejectsNoActivePath(t *testing.T) {
	paths, modes, err := queryConfig(win32.QDC_ONLY_ACTIVE_PATHS)
	if err != nil {
		t.Fatal(err)
	}
	for i := range paths {
		paths[i].Flags &^= win32.DISPLAYCONFIG_PATH_ACTIVE
	}
	err = win32.ValidateDisplayConfig(paths, modes)
	t.Logf("validate with no active path: %v", err)
	if err == nil {
		t.Fatal("Windows accepted a configuration with no active display; own validation must keep rejecting it")
	}
}

func topologyFingerprint(t *testing.T) string {
	t.Helper()
	raw, err := New(nil).Topology(t.Context(), true)
	if err != nil {
		t.Fatal(err)
	}
	b, err := json.Marshal(raw)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}
