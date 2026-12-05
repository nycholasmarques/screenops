package display_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/nycholasmarques/screenops/internal/display"
	"github.com/nycholasmarques/screenops/internal/display/displaytest"
)

func refSnapshot(t *testing.T) (display.Snapshot, map[string]string) {
	t.Helper()
	mgr := display.NewManager(&displaytest.Provider{Snap: display.Snapshot{Monitors: displaytest.ReferenceSetup()}})
	s, err := mgr.Snapshot(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	ids := map[string]string{}
	for _, m := range s.Monitors {
		ids[m.Identity.ManufacturerID] = m.ID
	}
	return s, ids
}

func ptr[T any](v T) *T { return &v }

func target(t *testing.T, p display.Plan, id string) display.TargetState {
	t.Helper()
	for _, ts := range p.Targets {
		if ts.ID == id {
			return ts
		}
	}
	t.Fatalf("target %s not in plan", id)
	return display.TargetState{}
}

func checkLayout(t *testing.T, p display.Plan) {
	t.Helper()
	en := p.Enabled()
	if len(en) == 0 || !en[0].Primary || en[0].Position != (display.Point{}) {
		t.Fatalf("primary must be first and at 0,0: %+v", en)
	}
}

func TestPlanEnablePlacesAdjacent(t *testing.T) {
	s, ids := refSnapshot(t)
	p, err := display.PlanChange(s, display.DesiredTopology{Monitors: []display.MonitorChange{{ID: ids["GMA"], Enabled: ptr(true)}}})
	if err != nil {
		t.Fatal(err)
	}
	checkLayout(t, p)
	gamma := target(t, p, ids["GMA"])
	if !gamma.Enabled || gamma.Resolution != (display.Size{Width: 1920, Height: 1080}) {
		t.Fatalf("Gamma should be enabled at native resolution: %+v", gamma)
	}
	if gamma.Position != (display.Point{X: 0, Y: -1080}) {
		t.Errorf("Gamma should be placed above the primary (closest free side), got %+v", gamma.Position)
	}
	if len(p.Changes) != 1 {
		t.Errorf("changes = %v", p.Changes)
	}
}

func TestPlanDisablePrimaryRejected(t *testing.T) {
	s, ids := refSnapshot(t)
	_, err := display.PlanChange(s, display.DesiredTopology{Monitors: []display.MonitorChange{{ID: ids["ALP"], Enabled: ptr(false)}}})
	if !errors.Is(err, display.ErrInvalidChange) {
		t.Fatalf("want ErrInvalidChange, got %v", err)
	}
}

func TestPlanDisableLastActiveRejected(t *testing.T) {
	s, ids := refSnapshot(t)
	_, err := display.PlanChange(s, display.DesiredTopology{Monitors: []display.MonitorChange{
		{ID: ids["BTA"], Enabled: ptr(false), Primary: false},
		{ID: ids["ALP"], Enabled: ptr(false)},
	}})
	if !errors.Is(err, display.ErrInvalidChange) {
		t.Fatalf("want ErrInvalidChange, got %v", err)
	}
}

func TestPlanDisableSecondary(t *testing.T) {
	s, ids := refSnapshot(t)
	p, err := display.PlanChange(s, display.DesiredTopology{Monitors: []display.MonitorChange{{ID: ids["BTA"], Enabled: ptr(false)}}})
	if err != nil {
		t.Fatal(err)
	}
	if en := p.Enabled(); len(en) != 1 || en[0].ID != ids["ALP"] {
		t.Fatalf("only Alpha should remain: %+v", en)
	}
}

func TestPlanMakePrimaryNormalizesOrigin(t *testing.T) {
	s, ids := refSnapshot(t)
	p, err := display.PlanChange(s, display.DesiredTopology{Monitors: []display.MonitorChange{{ID: ids["BTA"], Primary: true}}})
	if err != nil {
		t.Fatal(err)
	}
	checkLayout(t, p)
	if aus := target(t, p, ids["ALP"]); aus.Primary || aus.Position != (display.Point{X: 1440, Y: 1165}) {
		t.Fatalf("Alpha should shift by the old Beta origin: %+v", aus)
	}
}

func TestPlanRotationKeepsSharedEdge(t *testing.T) {
	s, ids := refSnapshot(t)
	p, err := display.PlanChange(s, display.DesiredTopology{Monitors: []display.MonitorChange{{ID: ids["BTA"], Orientation: ptr(display.Orientation(0))}}})
	if err != nil {
		t.Fatal(err)
	}
	beta := target(t, p, ids["BTA"])
	if b := beta.Bounds(); b.X+b.Width != 0 || b.Width != 3440 || b.Height != 1440 {
		t.Fatalf("landscape Beta should keep its right edge at x=0: %+v", b)
	}
	if !beta.ModeChanged {
		t.Error("orientation change must mark ModeChanged")
	}
}

// Real-world layout: Beta portrait left of the primary with its top
// far above; turning it landscape must keep it attached to the primary.
func TestPlanRotationRealLayoutStaysConnected(t *testing.T) {
	s, ids := refSnapshot(t)
	for i := range s.Monitors {
		if s.Monitors[i].ID == ids["BTA"] {
			s.Monitors[i].Bounds = &display.Rect{X: -1440, Y: -1554, Width: 1440, Height: 3440}
		}
	}
	p, err := display.PlanChange(s, display.DesiredTopology{Monitors: []display.MonitorChange{{ID: ids["BTA"], Orientation: ptr(display.Orientation(0))}}})
	if err != nil {
		t.Fatal(err)
	}
	if b := target(t, p, ids["BTA"]).Bounds(); b != (display.Rect{X: -3440, Y: 0, Width: 3440, Height: 1440}) {
		t.Fatalf("expected Beta landscape left of the primary, top-aligned: %+v", b)
	}
}

func TestPlanRejectsUnknownModeAndOverlap(t *testing.T) {
	s, ids := refSnapshot(t)
	cases := map[string]display.MonitorChange{
		"resolution": {ID: ids["BTA"], Resolution: &display.Size{Width: 1234, Height: 567}},
		"refresh":    {ID: ids["BTA"], RefreshHz: ptr(240.0)},
		"overlap":    {ID: ids["BTA"], Position: &display.Point{X: 100, Y: 100}},
		"gap":        {ID: ids["BTA"], Position: &display.Point{X: -5000, Y: 0}},
		"noop":       {ID: ids["BTA"], Orientation: ptr(display.Orientation(90))},
		"rotation":   {ID: ids["BTA"], Orientation: ptr(display.Orientation(45))},
	}
	for name, c := range cases {
		if _, err := display.PlanChange(s, display.DesiredTopology{Monitors: []display.MonitorChange{c}}); !errors.Is(err, display.ErrInvalidChange) {
			t.Errorf("%s: want ErrInvalidChange, got %v", name, err)
		}
	}
	if _, err := display.PlanChange(s, display.DesiredTopology{Monitors: []display.MonitorChange{{ID: "XYZ", Enabled: ptr(true)}}}); !errors.Is(err, display.ErrNotFound) {
		t.Errorf("unknown id: want ErrNotFound, got %v", err)
	}
}

func TestPlanRefreshChange(t *testing.T) {
	s, ids := refSnapshot(t)
	p, err := display.PlanChange(s, display.DesiredTopology{Monitors: []display.MonitorChange{{ID: ids["BTA"], RefreshHz: ptr(60.0)}}})
	if err != nil {
		t.Fatal(err)
	}
	beta := target(t, p, ids["BTA"])
	if beta.Refresh == nil || beta.Refresh.Hz() != 60 || !beta.ModeChanged {
		t.Fatalf("refresh not planned: %+v", beta)
	}
}

func TestPlanResolutionAndRefreshSummary(t *testing.T) {
	s, ids := refSnapshot(t)
	p, err := display.PlanChange(s, display.DesiredTopology{Monitors: []display.MonitorChange{{ID: ids["BTA"], Resolution: &display.Size{Width: 2560, Height: 1080}, RefreshHz: ptr(60.0)}}})
	if err != nil {
		t.Fatal(err)
	}
	got := strings.Join(p.Changes, "; ")
	if !strings.Contains(got, "refresh 165 Hz -> 60 Hz") {
		t.Fatalf("summary must show the refresh rate before the change, got %q", got)
	}
}

func TestVerify(t *testing.T) {
	s, ids := refSnapshot(t)
	p, err := display.PlanChange(s, display.DesiredTopology{Monitors: []display.MonitorChange{{ID: ids["BTA"], Enabled: ptr(false)}}})
	if err != nil {
		t.Fatal(err)
	}
	if got := display.Verify(p, s); len(got) != 1 {
		t.Fatalf("unchanged snapshot should report the Beta still active, got %v", got)
	}
	after := s
	after.Monitors = append([]display.Monitor(nil), s.Monitors...)
	for i := range after.Monitors {
		if after.Monitors[i].ID == ids["BTA"] {
			after.Monitors[i].State = display.StateDetectedDisabled
		}
	}
	if got := display.Verify(p, after); len(got) != 0 {
		t.Fatalf("expected no mismatches, got %v", got)
	}
}

func TestPlanItems(t *testing.T) {
	s, ids := refSnapshot(t)
	p, err := display.PlanChange(s, display.DesiredTopology{Monitors: []display.MonitorChange{{ID: ids["BTA"], Resolution: &display.Size{Width: 2560, Height: 1080}, RefreshHz: ptr(60.0)}}})
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Items) != 2 || len(p.Changes) != 2 {
		t.Fatalf("items %+v, changes %v", p.Items, p.Changes)
	}
	res, hz := p.Items[0], p.Items[1]
	if res.Kind != display.ChangeResolution || res.MonitorID != ids["BTA"] || res.Monitor == "" ||
		res.FromSize == nil || res.ToSize == nil || *res.ToSize != (display.Size{Width: 2560, Height: 1080}) {
		t.Fatalf("resolution item: %+v", res)
	}
	if hz.Kind != display.ChangeRefresh || hz.FromHz == nil || *hz.FromHz != 165 || *hz.ToHz != 60 {
		t.Fatalf("refresh item: %+v", hz)
	}
	for i, c := range p.Items {
		if c.String() != p.Changes[i] {
			t.Fatalf("change %d: %q vs %q", i, c.String(), p.Changes[i])
		}
	}
}

func TestChangeString(t *testing.T) {
	o0, o90 := display.Orientation(0), display.Orientation(90)
	hz := 60.0
	base := display.Change{MonitorID: "ID", Monitor: "Alpha"}
	for _, tc := range []struct {
		c    display.Change
		want string
	}{
		{display.Change{Kind: display.ChangeEnable}, "Alpha (ID): enable"},
		{display.Change{Kind: display.ChangeDisable}, "Alpha (ID): disable"},
		{display.Change{Kind: display.ChangePrimary}, "Alpha (ID): make primary"},
		{display.Change{Kind: display.ChangeResolution, FromSize: &display.Size{Width: 1920, Height: 1080}, ToSize: &display.Size{Width: 2560, Height: 1440}}, "Alpha (ID): resolution 1920x1080 -> 2560x1440"},
		{display.Change{Kind: display.ChangeRefresh, ToHz: &hz}, "Alpha (ID): refresh unknown -> 60 Hz"},
		{display.Change{Kind: display.ChangeOrientation, FromOrientation: &o0, ToOrientation: &o90}, "Alpha (ID): orientation 0° -> 90°"},
		{display.Change{Kind: display.ChangePosition, ToPosition: &display.Point{X: -1440, Y: 0}}, "Alpha (ID): position -> -1440,0"},
	} {
		c := tc.c
		c.MonitorID, c.Monitor = base.MonitorID, base.Monitor
		if got := c.String(); got != tc.want {
			t.Errorf("%s: %q, want %q", c.Kind, got, tc.want)
		}
	}
}
