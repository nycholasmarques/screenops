package profiles

import (
	"context"
	"testing"
	"time"

	"github.com/nycholasmarques/screenops/internal/display"
	"github.com/nycholasmarques/screenops/internal/display/displaytest"
)

func TestInputSteps(t *testing.T) {
	snap, err := display.NewManager(&displaytest.Provider{Snap: display.Snapshot{Monitors: displaytest.ReferenceSetup()}}).Snapshot(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	p, err := FromSnapshot(snap, "Inputs", nil, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Displays) != 3 || p.Displays[2].Enabled {
		t.Fatalf("reference setup changed: %+v", p.Displays)
	}
	in := func(v uint8) *uint8 { return &v }
	p.Displays[0].InputSource = in(0x0F) // stays on → after confirm
	// The second is turned off by the profile → before the apply.
	p.Displays[1].Enabled, p.Displays[1].Primary, p.Displays[1].InputSource = false, false, in(0x11)
	p.Displays[2].InputSource = in(0x12) // off now and off in the profile → cannot be reached
	steps := InputSteps(p, MatchProfile(p, snap))
	if len(steps) != 3 {
		t.Fatalf("%+v", steps)
	}
	if steps[0].When != InputAfterConfirm || steps[1].When != InputBeforeApply || steps[2].Skip == "" {
		t.Fatalf("%+v", steps)
	}
	// Turned on by the profile → after the apply, before the confirmation.
	p.Displays[2].Enabled = true
	p.Displays[2].Mode, p.Displays[2].Orientation, p.Displays[2].Position = p.Displays[0].Mode, p.Displays[0].Orientation, &display.Point{X: -5000}
	if s := InputSteps(p, MatchProfile(p, snap)); s[2].When != InputAfterApply || s[2].Skip != "" || s[2].MonitorID == "" {
		t.Fatalf("%+v", s[2])
	}
	// A profile without inputs has no steps.
	q, _ := FromSnapshot(snap, "None", nil, time.Now())
	if s := InputSteps(q, MatchProfile(q, snap)); len(s) != 0 {
		t.Fatalf("%+v", s)
	}
}
