package profiles

import (
	"errors"
	"testing"

	"github.com/nycholasmarques/screenops/internal/display"
	"github.com/nycholasmarques/screenops/internal/display/displaytest"
)

func findChange(d display.DesiredTopology, id string) *display.MonitorChange {
	for i := range d.Monitors {
		if d.Monitors[i].ID == id {
			return &d.Monitors[i]
		}
	}
	return nil
}

func TestDesiredFullProfileAndCurrentDetection(t *testing.T) {
	s := refSnap()
	p, _ := FromSnapshot(s, "Desktop", nil, t0)
	r := MatchProfile(p, s)
	if diffs := Differences(p, r); len(diffs) != 0 {
		t.Fatalf("profile captured from the current state must be current: %v", diffs)
	}
	d, skipped, err := Desired(p, r, false)
	if err != nil || len(skipped) != 0 || len(d.Monitors) != 3 {
		t.Fatalf("desired: %+v %v %v", d, skipped, err)
	}
	beta := findChange(d, byMfg(t, p, "BTA").Monitor.ID)
	if *beta.Enabled != true || *beta.Orientation != 90 || *beta.Position != (display.Point{X: -1440, Y: -1165}) || beta.Resolution.Width != 3440 || *beta.RefreshHz != 165 {
		t.Fatalf("Beta change: %+v", beta)
	}
	if gamma := findChange(d, byMfg(t, p, "GMA").Monitor.ID); *gamma.Enabled || gamma.Resolution != nil {
		t.Fatalf("Gamma must be requested disabled only: %+v", gamma)
	}
	// The plan accepts it as a no-op request: nothing to change.
	if _, err := display.PlanChange(s, d); !errors.Is(err, display.ErrInvalidChange) {
		t.Fatalf("same state must be 'nothing to change', got %v", err)
	}
}

func TestDesiredDetectsDifferenceAndPlans(t *testing.T) {
	s := refSnap()
	p, _ := FromSnapshot(s, "Portrait60", nil, t0)
	for i, dd := range p.Displays {
		if dd.Monitor.Identity.ManufacturerID == "BTA" {
			p.Displays[i].Mode.Refresh = display.Rational{Numerator: 60, Denominator: 1}
		}
	}
	r := MatchProfile(p, s)
	if diffs := Differences(p, r); len(diffs) != 1 || diffs[0].Kind != DiffRefresh || *diffs[0].Hz != 60 || diffs[0].Monitor == "" {
		t.Fatalf("want one difference (refresh), got %v", diffs)
	}
	d, _, err := Desired(p, r, false)
	if err != nil {
		t.Fatal(err)
	}
	plan, err := display.PlanChange(s, d)
	if err != nil || len(plan.Changes) != 1 {
		t.Fatalf("plan: %v %v", plan.Changes, err)
	}
}

func TestDesiredMissingAndPartial(t *testing.T) {
	full := refSnap()
	p, _ := FromSnapshot(full, "Desktop", nil, t0)
	for i := range p.Displays {
		if p.Displays[i].Monitor.Identity.ManufacturerID == "GMA" {
			p.Displays[i].Enabled = true
			p.Displays[i].Mode = &Mode{Width: 1920, Height: 1080, Refresh: display.Rational{Numerator: 60, Denominator: 1}}
			o := display.Orientation(0)
			p.Displays[i].Orientation = &o
			p.Displays[i].Position = &display.Point{X: 0, Y: -1080}
		}
	}
	noLG := snapOf(t, displaytest.ReferenceSetup()[:2])
	r := MatchProfile(p, noLG)
	if _, _, err := Desired(p, r, false); !errors.Is(err, ErrIncompatible) {
		t.Fatalf("missing enabled monitor must block, got %v", err)
	}
	d, skipped, err := Desired(p, r, true)
	if err != nil || len(skipped) != 1 || len(d.Monitors) != 2 {
		t.Fatalf("partial: %+v %v %v", d, skipped, err)
	}

	noAlpha := snapOf(t, displaytest.ReferenceSetup()[1:])
	if _, _, err := Desired(p, MatchProfile(p, noAlpha), true); !errors.Is(err, ErrIncompatible) {
		t.Fatalf("missing primary must block even with --allow-partial, got %v", err)
	}
}

func TestResolveProbable(t *testing.T) {
	p, _ := FromSnapshot(refSnap(), "Desktop", nil, t0)
	ms := displaytest.ReferenceSetup()
	ms[2].Identity.DeviceInstance = `DISPLAY\GMA3C24\7`
	s := snapOf(t, ms)

	r := MatchProfile(p, s)
	if err := r.Resolve(nil); !errors.Is(err, ErrIncompatible) {
		t.Fatalf("non-interactive must refuse, got %v", err)
	}
	r = MatchProfile(p, s)
	if err := r.Resolve(func(Match) (*display.Monitor, error) { return nil, nil }); !errors.Is(err, ErrNotConfirmed) {
		t.Fatalf("declined must fail, got %v", err)
	}
	r = MatchProfile(p, s)
	asked := 0
	if err := r.Resolve(func(m Match) (*display.Monitor, error) { asked++; return &m.Candidates[0], nil }); err != nil || asked != 1 {
		t.Fatalf("resolve: %v asked=%d", err, asked)
	}
	d, _, err := Desired(p, r, false)
	if err != nil || findChange(d, statusOf(t, r, "GMA").Monitor.ID) == nil {
		t.Fatalf("confirmed monitor must be used by its present ID: %v", err)
	}
	r = MatchProfile(p, s)
	alpha := statusOf(t, r, "ALP").Monitor
	if err := r.Resolve(func(Match) (*display.Monitor, error) { return alpha, nil }); !errors.Is(err, ErrNotConfirmed) {
		t.Fatalf("a non-candidate must be refused, got %v", err)
	}
}

func TestUnlistedDisable(t *testing.T) {
	s := refSnap()
	p, _ := FromSnapshot(s, "OnlyAlpha", nil, t0)
	var only []Display
	for _, d := range p.Displays {
		if d.Monitor.Identity.ManufacturerID == "ALP" {
			only = append(only, d)
		}
	}
	p.Displays, p.UnlistedPolicy = only, UnlistedDisable
	r := MatchProfile(p, s)
	if diffs := Differences(p, r); len(diffs) != 1 || diffs[0].Kind != DiffUnlistedActive {
		t.Fatalf("active unlisted Beta must be a difference: %v", diffs)
	}
	d, _, err := Desired(p, r, false)
	if err != nil {
		t.Fatal(err)
	}
	aocID := ""
	for _, m := range s.Monitors {
		if m.Identity.ManufacturerID == "BTA" {
			aocID = m.ID
		}
	}
	if c := findChange(d, aocID); c == nil || *c.Enabled {
		t.Fatalf("unlisted active Beta must be disabled: %+v", d)
	}
}
