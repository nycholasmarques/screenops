package display_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/nycholasmarques/screenops/internal/display"
	"github.com/nycholasmarques/screenops/internal/display/displaytest"
)

func TestRationalHz(t *testing.T) {
	cases := []struct {
		r    display.Rational
		want float64
	}{
		{display.Rational{Numerator: 165000, Denominator: 1000}, 165},
		{display.Rational{Numerator: 60000, Denominator: 1001}, 59.94},
		{display.Rational{Numerator: 1, Denominator: 0}, 0},
	}
	for _, c := range cases {
		if got := c.r.Hz(); got != c.want {
			t.Errorf("%v.Hz() = %v, want %v", c.r, got, c.want)
		}
	}
}

func TestAssignIDsStrength(t *testing.T) {
	ms := displaytest.ReferenceSetup()
	display.AssignIDs(ms)
	want := map[string]display.IdentityStrength{
		"ALPHA 27Q": display.IdentityStrong, // numeric serial
		"BETA 34W":  display.IdentityStrong, // string serial
		"GAMMA 24G": display.IdentityWeak,   // no serial
	}
	for _, m := range ms {
		if m.Strength != want[m.Name] {
			t.Errorf("%s strength = %s, want %s", m.Name, m.Strength, want[m.Name])
		}
		if m.Ambiguous {
			t.Errorf("%s should not be ambiguous", m.Name)
		}
		prefix := m.Identity.ManufacturerID + "-" + m.Identity.ProductCode + "-"
		if !strings.HasPrefix(m.ID, prefix) || len(m.ID) != len(prefix)+8 {
			t.Errorf("%s id %q has unexpected format", m.Name, m.ID)
		}
	}
}

// The ID must not depend on volatile data (position, GDI name, LUID, state).
func TestAssignIDsStableAcrossTopologyChanges(t *testing.T) {
	a := displaytest.ReferenceSetup()
	b := displaytest.ReferenceSetup()
	b[0].Bounds = &display.Rect{X: 1440, Y: 0, Width: 2560, Height: 1440}
	b[0].Primary = false
	b[0].GDIDeviceName = `\\.\DISPLAY7`
	b[0].Volatile = display.Volatile{AdapterLUID: "00000000:0000DEAD", SourceID: 3, TargetID: 9}
	b[0].State = display.StateDetectedDisabled
	// A strong identity also survives a port change (device path changes).
	b[0].Identity.DevicePath = `\\?\DISPLAY#ALP1A27#other-port`
	display.AssignIDs(a)
	display.AssignIDs(b)
	for i := range a {
		if a[i].ID != b[i].ID {
			t.Errorf("%s: id changed %s -> %s", a[i].Name, a[i].ID, b[i].ID)
		}
	}
}

func TestAssignIDsWeakChangesWithPort(t *testing.T) {
	a := displaytest.ReferenceSetup()[2:]
	b := displaytest.ReferenceSetup()[2:]
	b[0].Identity.DeviceInstance = `DISPLAY\GMA3C24\other`
	display.AssignIDs(a)
	display.AssignIDs(b)
	if a[0].ID == b[0].ID {
		t.Error("weak identity is expected to change when the device instance changes")
	}
}

func TestAssignIDsAmbiguous(t *testing.T) {
	twin := display.Identity{ManufacturerID: "DEL", ProductCode: "A0B1", SerialNumber: 0x01010101}
	a, b := twin, twin
	a.DevicePath, b.DevicePath = "path-b", "path-a"
	// Same device instance on purpose: forces a collision of the weak key.
	a.DeviceInstance, b.DeviceInstance = "same", "same"
	ms := []display.Monitor{{Name: "one", Identity: a}, {Name: "two", Identity: b}}
	display.AssignIDs(ms)
	if !ms[0].Ambiguous || !ms[1].Ambiguous {
		t.Fatal("colliding fingerprints must be flagged ambiguous")
	}
	if ms[0].ID == ms[1].ID {
		t.Fatal("ambiguous monitors still need distinct IDs")
	}
	if !strings.HasSuffix(ms[1].ID, "~1") || !strings.HasSuffix(ms[0].ID, "~2") {
		t.Errorf("suffixes should follow device path order: %s %s", ms[0].ID, ms[1].ID)
	}
}

func TestManagerSnapshotOrdering(t *testing.T) {
	p := &displaytest.Provider{Snap: display.Snapshot{Monitors: displaytest.ReferenceSetup()}}
	// Reverse to make sure ordering is applied.
	ms := p.Snap.Monitors
	ms[0], ms[2] = ms[2], ms[0]
	s, err := display.NewManager(p).Snapshot(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if s.SchemaVersion != display.SchemaVersion {
		t.Errorf("schema version = %d", s.SchemaVersion)
	}
	names := []string{s.Monitors[0].Name, s.Monitors[1].Name, s.Monitors[2].Name}
	want := []string{"ALPHA 27Q", "BETA 34W", "GAMMA 24G"}
	for i := range want {
		if names[i] != want[i] {
			t.Fatalf("order = %v, want %v", names, want)
		}
	}
}

func TestFindIn(t *testing.T) {
	ms := displaytest.ReferenceSetup()
	display.AssignIDs(ms)
	got, err := display.FindIn(ms, strings.ToLower(ms[1].ID[:10]))
	if err != nil || got.Name != "BETA 34W" {
		t.Fatalf("prefix lookup: %v %v", got.Name, err)
	}
	if got, err := display.FindIn(ms, "gamma"); err != nil || got.Name != "GAMMA 24G" {
		t.Fatalf("name prefix lookup: %v %v", got.Name, err)
	}
	if _, err := display.FindIn(ms, "ZZZ"); !errors.Is(err, display.ErrNotFound) {
		t.Errorf("expected ErrNotFound, got %v", err)
	}
	dup := []display.Monitor{{ID: "ALP-1A27-aaaa"}, {ID: "ALP-1A27-bbbb"}}
	if _, err := display.FindIn(dup, "ALP-1A27"); !errors.Is(err, display.ErrAmbiguousQuery) {
		t.Errorf("expected ErrAmbiguousQuery, got %v", err)
	}
}

func TestProviderErrorPropagates(t *testing.T) {
	boom := errors.New("boom")
	_, err := display.NewManager(&displaytest.Provider{Err: boom}).Snapshot(context.Background())
	if !errors.Is(err, boom) {
		t.Fatalf("err = %v", err)
	}
}
