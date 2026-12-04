package profiles

import (
	"errors"
	"testing"
	"time"

	"github.com/nycholasmarques/screenops/internal/display"
	"github.com/nycholasmarques/screenops/internal/display/displaytest"
)

// editsOf turns a profile back into editor input.
func editsOf(p Profile) []DisplayEdit {
	var out []DisplayEdit
	for _, d := range p.Displays {
		e := DisplayEdit{MonitorID: d.Monitor.ID, Enabled: d.Enabled, Primary: d.Primary}
		if d.Enabled {
			e.Width, e.Height, e.RefreshHz = d.Mode.Width, d.Mode.Height, d.Mode.Refresh.Hz()
			e.Orientation = int(*d.Orientation)
			e.X, e.Y = d.Position.X, d.Position.Y
		}
		out = append(out, e)
	}
	return out
}

func refProfile(t *testing.T) Profile {
	t.Helper()
	p, err := FromSnapshot(snapOf(t, displaytest.ReferenceSetup()), "Desktop", nil, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func TestWithLayoutUnchangedKeepsExactValues(t *testing.T) {
	p := refProfile(t)
	q, err := p.WithLayout(editsOf(p), time.Now())
	if err != nil {
		t.Fatal(err)
	}
	for i := range p.Displays {
		a, b := p.Displays[i], q.Displays[i]
		if a.Enabled && (*a.Mode != *b.Mode || *a.Position != *b.Position) {
			t.Fatalf("%s changed: %+v -> %+v", a, a, b)
		}
	}
}

func TestWithLayoutMovesAndNormalizes(t *testing.T) {
	p := refProfile(t)
	edits := editsOf(p)
	for i := range edits {
		switch {
		case edits[i].Primary: // Alpha moved to 100,100: everything is renormalized to it
			edits[i].X, edits[i].Y = 100, 100
		case edits[i].Enabled: // Beta to the right of the Alpha
			edits[i].X, edits[i].Y = 2660, 100
		}
	}
	q, err := p.WithLayout(edits, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range q.Displays {
		if d.Primary && *d.Position != (display.Point{}) {
			t.Fatalf("primary at %+v", *d.Position)
		}
		if d.Enabled && !d.Primary && *d.Position != (display.Point{X: 2560, Y: 0}) {
			t.Fatalf("Beta at %+v", *d.Position)
		}
	}
}

func TestWithLayoutRejects(t *testing.T) {
	p := refProfile(t)
	gap := editsOf(p)
	for i := range gap {
		if gap[i].Enabled && !gap[i].Primary {
			gap[i].X = 5000
		}
	}
	if _, err := p.WithLayout(gap, time.Now()); !errors.Is(err, ErrInvalidProfile) {
		t.Fatalf("gap: %v", err)
	}
	missing := editsOf(p)[1:]
	if _, err := p.WithLayout(missing, time.Now()); err == nil {
		t.Fatal("an edit list without every display must fail")
	}
	noRate := editsOf(p)
	for i := range noRate {
		if !noRate[i].Enabled { // enable the Gamma without a known refresh rate
			noRate[i] = DisplayEdit{MonitorID: noRate[i].MonitorID, Enabled: true, Width: 1920, Height: 1080, X: 2560}
		}
	}
	if _, err := p.WithLayout(noRate, time.Now()); err == nil {
		t.Fatal("enabling without a refresh rate must fail")
	}
	extra := append(editsOf(p), DisplayEdit{MonitorID: "nope", Enabled: true})
	if _, err := p.WithLayout(extra, time.Now()); err == nil {
		t.Fatal("unknown enabled monitor must fail")
	}
}
