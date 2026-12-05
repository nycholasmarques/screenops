package services

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/nycholasmarques/screenops/internal/ddc"
	"github.com/nycholasmarques/screenops/internal/display"
	"github.com/nycholasmarques/screenops/internal/display/displaytest"
	"github.com/nycholasmarques/screenops/internal/profiles"
	"github.com/nycholasmarques/screenops/internal/recovery"
)

// monitorWall answers DDC/CI for every monitor of the reference setup, by
// \\.\DISPLAYn; a monitor that is off in Windows cannot be reached.
type monitorWall struct {
	mu     sync.Mutex
	prov   *displaytest.Provider
	inputs map[string]uint8
	log    []string
}

func (w *monitorWall) set(_ context.Context, dev string, value uint8, _ bool) (ddc.Switch, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	for _, m := range w.prov.Snap.Monitors {
		if m.GDIDeviceName == dev && m.State != display.StateActive {
			return ddc.Switch{}, recovery.ErrBusy // any error: unreachable
		}
	}
	sw := ddc.Switch{GDIDeviceName: dev, Before: uint32(w.inputs[dev]), Target: value}
	w.inputs[dev] = value
	after := uint32(value)
	sw.After = &after
	w.log = append(w.log, fmt.Sprintf("%s=%02X", dev, value))
	return sw, nil
}

type profileRig struct {
	prov     *displaytest.Provider
	wall     *monitorWall
	profiles *ProfileService
	changes  *ChangeService
	ids      map[string]string // manufacturer → monitor ID
}

func newProfileRig(t *testing.T) *profileRig {
	t.Helper()
	mons := displaytest.ReferenceSetup()
	for i := range mons {
		mons[i].GDIDeviceName = `\\.\DISPLAY` + string(rune('1'+i))
	}
	prov := &displaytest.Provider{Snap: display.Snapshot{Monitors: mons}}
	mgr := display.NewManager(prov)
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	var lockMu sync.Mutex
	held := false
	lock := func(string) (func() error, error) {
		lockMu.Lock()
		defer lockMu.Unlock()
		if held {
			return nil, recovery.ErrLockHeld
		}
		held = true
		return func() error { lockMu.Lock(); held = false; lockMu.Unlock(); return nil }, nil
	}
	a := recovery.NewApplier(mgr, &displaytest.Changer{P: prov}, recovery.Store{Dir: t.TempDir()}, lock, log, "test")
	changes := NewChangeService(a, log, nil)
	changes.timeout = time.Hour
	prefs, _, _ := newTestSettings(t)
	if _, err := prefs.SetExperimentalInputSwitching(true); err != nil {
		t.Fatal(err)
	}
	store := profiles.Store{Dir: t.TempDir()}
	wall := &monitorWall{prov: prov, inputs: map[string]uint8{}}
	for _, m := range mons {
		wall.inputs[m.GDIDeviceName] = 0x0F
	}
	inputs := NewInputService(store, mgr, prefs, log, nil, InputHooks{Set: wall.set})
	ps := NewProfileService(store, mgr, changes, prefs, log, nil, nil)
	LinkInputs(ps, inputs)
	snap, err := mgr.Snapshot(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	ids := map[string]string{}
	for _, m := range snap.Monitors {
		ids[m.Identity.ManufacturerID] = m.ID
	}
	return &profileRig{prov: prov, wall: wall, profiles: ps, changes: changes, ids: ids}
}

func (r *profileRig) dev(id string) string {
	snap, _ := display.NewManager(r.prov).Snapshot(context.Background())
	for _, m := range snap.Monitors {
		if m.ID == id {
			return m.GDIDeviceName
		}
	}
	return ""
}

// consoleProfile: the Alpha (primary) switches to the Game and is turned off
// in Windows; the Beta becomes primary and switches to a notebook after the
// confirmation.
func (r *profileRig) consoleProfile(t *testing.T) string {
	t.Helper()
	ctx := context.Background()
	created, err := r.profiles.CreateFromCurrent(ctx, "Console", "", "")
	if err != nil {
		t.Fatal(err)
	}
	l, err := r.profiles.ProfileLayout(ctx, created.ID)
	if err != nil {
		t.Fatal(err)
	}
	edits := editsFrom(l)
	game, nb := uint8(0x11), uint8(0x12)
	for i := range edits {
		switch edits[i].MonitorID {
		case r.ids["ALP"]:
			edits[i].Enabled, edits[i].Primary, edits[i].InputSource = false, false, &game
		case r.ids["BTA"]:
			edits[i].Primary, edits[i].InputSource = true, &nb
		}
	}
	if err := r.profiles.SaveProfileLayout(created.ID, edits); err != nil {
		t.Fatal(err)
	}
	return created.ID
}

func TestProfileInputsOrderAndRollback(t *testing.T) {
	r := newProfileRig(t)
	if r.ids["ALP"] == "" || r.ids["BTA"] == "" {
		t.Fatalf("reference setup changed: %v", r.ids)
	}
	alpha, beta := r.dev(r.ids["ALP"]), r.dev(r.ids["BTA"])
	id := r.consoleProfile(t)
	ctx := context.Background()

	pc, err := r.profiles.ApplyProfile(ctx, id, nil, false)
	if err != nil {
		t.Fatal(err)
	}
	joined := strings.Join(pc.Changes, "\n")
	if !strings.Contains(joined, "before Windows turns it off") || !strings.Contains(joined, "after you confirm") {
		t.Fatalf("changes do not explain the inputs:\n%s", joined)
	}
	if len(pc.Inputs) != 2 || pc.Inputs[0].Value == 0 || pc.Inputs[0].Monitor == "" || len(pc.Items) == 0 ||
		len(pc.Changes) != len(pc.Items)+len(pc.Inputs) {
		t.Fatalf("structured notes: %+v", pc)
	}
	whens := map[profiles.InputWhen]bool{}
	for _, n := range pc.Inputs {
		whens[n.When] = n.Skip == ""
	}
	if !whens[profiles.InputBeforeApply] || !whens[profiles.InputAfterConfirm] {
		t.Fatalf("input notes: %+v", pc.Inputs)
	}
	// Before the confirmation only the Alpha switched (it had to, before
	// going off); the Beta waits.
	if !slices.Equal(r.wall.log, []string{alpha + "=11"}) {
		t.Fatalf("before confirm: %v", r.wall.log)
	}
	// Not confirmed: the layout comes back, then the Alpha returns to the PC.
	if res, err := r.changes.RevertChange(); err != nil || res.Error != "" {
		t.Fatalf("%+v %v", res, err)
	}
	if !slices.Equal(r.wall.log, []string{alpha + "=11", alpha + "=0F"}) || r.wall.inputs[beta] != 0x0F {
		t.Fatalf("after revert: %v", r.wall.log)
	}

	r.wall.log = nil
	if _, err := r.profiles.ApplyProfile(ctx, id, nil, false); err != nil {
		t.Fatal(err)
	}
	if res, err := r.changes.ConfirmChange(); err != nil || res.Error != "" {
		t.Fatalf("%+v %v", res, err)
	}
	if !slices.Equal(r.wall.log, []string{alpha + "=11", beta + "=12"}) {
		t.Fatalf("after confirm: %v", r.wall.log)
	}
}

func TestProfileInputsOffInSettings(t *testing.T) {
	r := newProfileRig(t)
	id := r.consoleProfile(t)
	if _, err := r.profiles.inputs.prefs.SetExperimentalInputSwitching(false); err != nil {
		t.Fatal(err)
	}
	pc, err := r.profiles.ApplyProfile(context.Background(), id, nil, false)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(strings.Join(pc.Changes, "\n"), "input switching is off in Settings") {
		t.Fatalf("%v", pc.Changes)
	}
	if len(pc.Inputs) != 1 || pc.Inputs[0].Skip != profiles.SkipInputsOff {
		t.Fatalf("inputs: %+v", pc.Inputs)
	}
	if _, err := r.changes.ConfirmChange(); err != nil {
		t.Fatal(err)
	}
	if len(r.wall.log) != 0 {
		t.Fatalf("nothing may be sent: %v", r.wall.log)
	}
}
