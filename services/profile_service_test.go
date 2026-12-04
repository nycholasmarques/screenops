package services

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/nycholasmarques/screenops/internal/display"
	"github.com/nycholasmarques/screenops/internal/display/displaytest"
	"github.com/nycholasmarques/screenops/internal/profiles"
)

func TestViewBoundsForPreview(t *testing.T) {
	prov := &displaytest.Provider{Snap: display.Snapshot{Monitors: displaytest.ReferenceSetup()}}
	snap, err := display.NewManager(prov).Snapshot(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	p, err := profiles.FromSnapshot(snap, "Desktop", nil, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	v := view(profiles.Entry{Profile: p}, snap)
	got := map[string]*display.Rect{}
	for _, d := range v.Displays {
		got[d.Label] = d.Bounds
	}
	if b := got["BETA 34W"]; b == nil || *b != (display.Rect{X: -1440, Y: -1165, Width: 1440, Height: 3440}) {
		t.Fatalf("portrait Beta must be drawn tall at its saved position: %+v", b)
	}
	if b := got["ALPHA 27Q"]; b == nil || *b != (display.Rect{Width: 2560, Height: 1440}) {
		t.Fatalf("primary: %+v", b)
	}
	if got["GAMMA 24G"] != nil {
		t.Fatal("a monitor that is off has no bounds")
	}
}

func newTestProfiles(t *testing.T) *ProfileService {
	t.Helper()
	prov := &displaytest.Provider{Snap: display.Snapshot{Monitors: displaytest.ReferenceSetup()}}
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	return NewProfileService(profiles.Store{Dir: t.TempDir()}, display.NewManager(prov), nil, nil, log, nil, nil)
}

func editsFrom(l ProfileLayout) []profiles.DisplayEdit {
	var out []profiles.DisplayEdit
	for _, m := range l.Monitors {
		out = append(out, profiles.DisplayEdit{MonitorID: m.MonitorID, Enabled: m.Enabled, Primary: m.Primary, Width: m.Width, Height: m.Height,
			RefreshHz: m.RefreshHz, Orientation: m.Orientation, X: m.X, Y: m.Y})
	}
	return out
}

func TestProfileLayoutRoundTripAndCreateFromLayout(t *testing.T) {
	ctx := context.Background()
	s := newTestProfiles(t)
	created, err := s.CreateFromCurrent(ctx, "Desktop", "", "")
	if err != nil {
		t.Fatal(err)
	}
	l, err := s.ProfileLayout(ctx, created.ID)
	if err != nil || len(l.Monitors) != 3 {
		t.Fatalf("layout %+v %v", l, err)
	}
	var beta *LayoutMonitor
	for i := range l.Monitors {
		if l.Monitors[i].Label == "BETA 34W" {
			beta = &l.Monitors[i]
		}
	}
	if beta == nil || beta.Status != "exact" || len(beta.Modes) == 0 || beta.Width != 3440 || beta.Orientation != 90 {
		t.Fatalf("Beta %+v", beta)
	}
	// Move the Beta to the right of the Alpha, landscape, and save.
	beta.Orientation, beta.X, beta.Y = 0, 2560, 0
	if err := s.SaveProfileLayout(created.ID, editsFrom(l)); err != nil {
		t.Fatal(err)
	}
	v, _ := s.ListProfiles(ctx)
	if v.Profiles[0].Current {
		t.Fatal("the edited profile no longer matches the current layout")
	}

	// Create a profile from an unapplied editor layout.
	p, err := s.CreateFromLayout(ctx, "Wide", "", "", editsFrom(l))
	if err != nil || p.Name != "Wide" || p.Current {
		t.Fatalf("create from layout %+v %v", p, err)
	}
	// Invalid layouts are refused.
	beta.X = 9000
	if err := s.SaveProfileLayout(created.ID, editsFrom(l)); err == nil {
		t.Fatal("a gap must be refused")
	}
}

func TestRenameMonitor(t *testing.T) {
	ctx := context.Background()
	s := newTestProfiles(t)
	l, _ := s.snapshot(ctx)
	id := l.Monitors[1].ID
	if err := s.RenameMonitor(ctx, id, "Vertical"); err != nil {
		t.Fatal(err)
	}
	names, err := s.MonitorNicknames()
	if err != nil || names[id] != "Vertical" {
		t.Fatalf("nicknames %v %v", names, err)
	}
	if err := s.RenameMonitor(ctx, l.Monitors[0].ID, "vertical"); err == nil {
		t.Fatal("a nickname must be unique")
	}
}

func TestQuickApplyRefusesWhatNeedsTheProfilesScreen(t *testing.T) {
	ctx := context.Background()
	s := newTestProfiles(t)
	created, err := s.CreateFromCurrent(ctx, "Desktop", "", "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.QuickApply(ctx, created.ID); !errors.Is(err, ErrAlreadyCurrent) {
		t.Fatalf("current profile: %v", err)
	}
	if QuickApplyBlock(ProfileView{}) != "" {
		t.Fatal("a plain profile is quick-appliable")
	}
	for name, v := range map[string]ProfileView{
		"read-only":       {ReadOnly: true},
		"missing primary": {MissingPrimary: true},
		"missing":         {MissingEnabled: []string{"Gamma"}},
		"needs choice":    {NeedsChoice: true},
	} {
		if QuickApplyBlock(v) == "" {
			t.Errorf("%s must need the Profiles screen", name)
		}
	}
	if _, err := s.QuickApply(ctx, "nope"); err == nil {
		t.Fatal("unknown profile must fail")
	}
}

func TestCreateFromTemplateLeavesOutUnusedMonitors(t *testing.T) {
	ctx := context.Background()
	s := newTestProfiles(t)
	desk, err := s.CreateFromCurrent(ctx, "Desktop", "", "")
	if err != nil {
		t.Fatal(err)
	}
	l, err := s.ProfileLayout(ctx, desk.ID)
	if err != nil {
		t.Fatal(err)
	}
	// "Console" for 2 monitors: the Alpha shows the console (off, input
	// 0x11), the Beta becomes primary; the Gamma is not used by any role.
	game := uint8(0x11)
	var edits []profiles.DisplayEdit
	for _, e := range editsFrom(l) {
		switch e.MonitorID {
		case l.Monitors[0].MonitorID: // Alpha
			e.Enabled, e.Primary, e.InputSource = false, false, &game
		case l.Monitors[1].MonitorID: // Beta
			e.Primary = true
		default:
			continue
		}
		edits = append(edits, e)
	}
	v, err := s.CreateFromTemplate(ctx, "Console", "from a template", "preserve", edits)
	if err != nil {
		t.Fatal(err)
	}
	if len(v.Displays) != 2 || v.Displays[0].Enabled || v.Displays[0].InputSource == nil || !v.Displays[1].Primary || v.UnlistedPolicy != "preserve" {
		t.Fatalf("%+v", v)
	}
	if _, err := s.CreateFromTemplate(ctx, "Console", "", "", edits); err == nil {
		t.Fatal("a second profile with the same name must be refused")
	}
	saved, err := s.SavedLayouts()
	if err != nil || len(saved) != 2 || saved[0].Profile != "Console" || len(saved[1].Monitors) != 2 {
		t.Fatalf("%+v %v", saved, err)
	}
}
