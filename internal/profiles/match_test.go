package profiles

import (
	"context"
	"testing"

	"github.com/nycholasmarques/screenops/internal/display"
	"github.com/nycholasmarques/screenops/internal/display/displaytest"
)

func snapOf(t *testing.T, ms []display.Monitor) display.Snapshot {
	t.Helper()
	prov := &displaytest.Provider{Snap: display.Snapshot{Monitors: ms}}
	s, err := display.NewManager(prov).Snapshot(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func statusOf(t *testing.T, r Report, mfg string) Match {
	t.Helper()
	for _, m := range r.Matches {
		if m.Display.Monitor.Identity.ManufacturerID == mfg {
			return m
		}
	}
	t.Fatalf("%s not in report", mfg)
	return Match{}
}

func TestMatchSameSetupIsExact(t *testing.T) {
	s := refSnap()
	p, _ := FromSnapshot(s, "Desktop", nil, t0)
	r := MatchProfile(p, s)
	for _, m := range r.Matches {
		if m.Status != MatchExact || m.Monitor == nil || m.Monitor.ID != m.Display.Monitor.ID {
			t.Fatalf("%s: %+v", m.Display, m)
		}
	}
	if len(r.Unlisted) != 0 || len(r.Problems) != 0 || r.NeedsChoice() {
		t.Fatalf("report: %+v", r)
	}
}

// The Gamma is on another input.
func TestMatchMissingLG(t *testing.T) {
	full := refSnap()
	work, _ := FromSnapshot(full, "Work", nil, t0) // Gamma stored disabled
	withLG := work
	withLG.Displays = append([]Display(nil), work.Displays...)
	for i := range withLG.Displays {
		if withLG.Displays[i].Monitor.Identity.ManufacturerID == "GMA" {
			withLG.Displays[i].Enabled = true
		}
	}
	noLG := snapOf(t, displaytest.ReferenceSetup()[:2])

	en, dis := MatchProfile(work, noLG).Missing()
	if len(en) != 0 || len(dis) != 1 {
		t.Fatalf("a missing display the profile disables must not block: %v %v", en, dis)
	}
	en, _ = MatchProfile(withLG, noLG).Missing()
	if len(en) != 1 || en[0].Monitor.Identity.ManufacturerID != "GMA" {
		t.Fatalf("a missing display the profile enables must be reported: %v", en)
	}
}

func TestMatchWeakMonitorOnAnotherPortIsProbable(t *testing.T) {
	p, _ := FromSnapshot(refSnap(), "Desktop", nil, t0)
	ms := displaytest.ReferenceSetup()
	ms[2].Identity.DeviceInstance = `DISPLAY\GMA3C24\7`
	ms[2].Identity.DevicePath = `\?\DISPLAY#GMA3C24#7`
	r := MatchProfile(p, snapOf(t, ms))
	gamma := statusOf(t, r, "GMA")
	if gamma.Status != MatchProbable || gamma.Why.Kind != ReasonSameModelNoSerial || gamma.Monitor == nil || gamma.Monitor.ID == gamma.Display.Monitor.ID {
		t.Fatalf("Gamma: %+v", gamma)
	}
	if !r.NeedsChoice() || len(r.Unlisted) != 0 {
		t.Fatalf("report: %+v", r)
	}
}

func TestMatchIdenticalTwinsWithoutSerialAreAmbiguous(t *testing.T) {
	ms := displaytest.ReferenceSetup()
	twin := ms[2]
	twin.Identity.DeviceInstance = `DISPLAY\GMA3C24\4`
	twin.Identity.DevicePath = `\?\DISPLAY#GMA3C24#4`
	ms = append(ms, twin)
	s := snapOf(t, ms)
	p, err := FromSnapshot(s, "Twins", nil, t0)
	if err != nil {
		t.Fatal(err)
	}
	r := MatchProfile(p, s)
	n := 0
	for _, m := range r.Matches {
		if m.Display.Monitor.Identity.ManufacturerID == "GMA" {
			n++
			if m.Status != MatchAmbiguous || m.Why.Kind != ReasonTwinNoSerial || len(m.Candidates) != 2 || m.Monitor != nil {
				t.Fatalf("twin must be ambiguous with both candidates: %+v", m)
			}
		}
	}
	if n != 2 {
		t.Fatalf("want 2 twins, got %d", n)
	}
}

func TestMatchOtherUnitOfSameModelIsNotTheSavedOne(t *testing.T) {
	p, _ := FromSnapshot(refSnap(), "Desktop", nil, t0)
	ms := displaytest.ReferenceSetup()
	ms[1].Identity.SerialString = "OTHER-UNIT"
	r := MatchProfile(p, snapOf(t, ms))
	if beta := statusOf(t, r, "BTA"); beta.Status != MatchMissing || beta.Why.Kind != ReasonNotConnected {
		t.Fatalf("a different serial is a different monitor: %+v", beta)
	}
	if len(r.Unlisted) != 1 || r.Unlisted[0].Identity.SerialString != "OTHER-UNIT" {
		t.Fatalf("the other unit must be listed as unlisted: %+v", r.Unlisted)
	}
}

func TestMatchReportsUnsupportedModesAndUnlisted(t *testing.T) {
	s := refSnap()
	p, _ := FromSnapshot(s, "Desktop", nil, t0)
	for i, d := range p.Displays {
		if d.Monitor.Identity.ManufacturerID == "BTA" {
			p.Displays[i].Mode = &Mode{Width: 1234, Height: 567, Refresh: display.Rational{Numerator: 60, Denominator: 1}}
		}
	}
	var only []Display
	for _, d := range p.Displays {
		if d.Monitor.Identity.ManufacturerID != "GMA" {
			only = append(only, d)
		}
	}
	p.Displays = only
	r := MatchProfile(p, s)
	if len(r.Problems) != 1 || r.Problems[0].Hz != nil || r.Problems[0].Size.Width != 1234 || len(r.Unlisted) != 1 || r.Unlisted[0].Identity.ManufacturerID != "GMA" {
		t.Fatalf("report: problems=%v unlisted=%v", r.Problems, r.Unlisted)
	}
}
