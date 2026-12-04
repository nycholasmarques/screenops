package services

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/nycholasmarques/screenops/internal/display"
	"github.com/nycholasmarques/screenops/internal/display/displaytest"
	"github.com/nycholasmarques/screenops/internal/recovery"
)

func newTestChanges(t *testing.T) (*ChangeService, *displaytest.Changer, map[string]string) {
	t.Helper()
	prov := &displaytest.Provider{Snap: display.Snapshot{Monitors: displaytest.ReferenceSetup()}}
	ch := &displaytest.Changer{P: prov}
	mgr := display.NewManager(prov)
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	lock := func(string) (func() error, error) { return func() error { return nil }, nil }
	a := recovery.NewApplier(mgr, ch, recovery.Store{Dir: t.TempDir()}, lock, log, "test")
	snap, err := mgr.Snapshot(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	ids := map[string]string{}
	for _, m := range snap.Monitors {
		ids[m.Identity.ManufacturerID] = m.ID
	}
	return NewChangeService(a, log, nil), ch, ids
}

func TestPreviewTopologyValidatesWithoutApplying(t *testing.T) {
	s, ch, ids := newTestChanges(t)
	// Beta to the right of the Alpha, top-aligned.
	d := display.DesiredTopology{Monitors: []display.MonitorChange{{ID: ids["BTA"], Position: &display.Point{X: 2560, Y: 0}}}}
	p, err := s.PreviewTopology(context.Background(), d)
	if err != nil || p.Error != "" || len(p.Changes) != 1 || !strings.Contains(p.Changes[0], "position -> 2560,0") {
		t.Fatalf("preview %+v, %v", p, err)
	}
	if ch.Validated != 1 || ch.Applied != 0 || ch.Captured != 0 {
		t.Fatalf("preview must only validate: %+v", ch)
	}

	// A gap is reported in the preview, not as a call error.
	gap := display.DesiredTopology{Monitors: []display.MonitorChange{{ID: ids["BTA"], Position: &display.Point{X: 3000, Y: 0}}}}
	p, err = s.PreviewTopology(context.Background(), gap)
	if err != nil || !strings.Contains(p.Error, "gap") {
		t.Fatalf("gap preview %+v, %v", p, err)
	}

	// Windows rejecting the layout is reported the same way.
	ch.ValidateErr = errors.New("SetDisplayConfig(SDC_VALIDATE) failed: ERROR_INVALID_PARAMETER")
	p, _ = s.PreviewTopology(context.Background(), d)
	if !strings.Contains(p.Error, "SDC_VALIDATE") || len(p.Changes) != 1 {
		t.Fatalf("validation failure %+v", p)
	}
}

func TestApplyTopologyWaitsForConfirmation(t *testing.T) {
	s, ch, ids := newTestChanges(t)
	d := display.DesiredTopology{Monitors: []display.MonitorChange{{ID: ids["BTA"], Position: &display.Point{X: 2560, Y: 0}}}}
	p, err := s.ApplyTopology(context.Background(), d)
	if err != nil || len(p.Changes) != 1 || p.TimeoutSeconds != 15 {
		t.Fatalf("apply %+v, %v", p, err)
	}
	if ch.Applied != 1 {
		t.Fatalf("applied %d", ch.Applied)
	}
	if cur := s.CurrentPending(); cur == nil || cur.DeadlineUnixMs != p.DeadlineUnixMs {
		t.Fatalf("current pending %+v", cur)
	}
	if r, err := s.RevertChange(); err != nil || r.Outcome != "reverted-by-user" || ch.Restored != 1 {
		t.Fatalf("revert %+v %v restored=%d", r, err, ch.Restored)
	}
	for range 100 { // watch clears the pending change asynchronously
		if s.CurrentPending() == nil {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("pending change not cleared after revert")
}
