package services

import (
	"context"

	"github.com/nycholasmarques/screenops/internal/display"
	"github.com/nycholasmarques/screenops/internal/display/displaytest"
	"io"
	"log/slog"
	"sync/atomic"
	"testing"
	"time"
)

func TestDisplayChangedIsDebounced(t *testing.T) {
	var n atomic.Int32
	s := NewDisplayService(nil, slog.New(slog.NewTextHandler(io.Discard, nil)), nil, func(name string, _ any) {
		if name == EventTopologyChanged {
			n.Add(1)
		}
	}, nil)
	for range 5 {
		s.DisplayChanged()
		time.Sleep(50 * time.Millisecond)
	}
	time.Sleep(topologyDebounce + 300*time.Millisecond)
	if got := n.Load(); got != 1 {
		t.Fatalf("burst of messages: want 1 event, got %d", got)
	}
	s.DisplayChanged()
	time.Sleep(topologyDebounce + 300*time.Millisecond)
	if got := n.Load(); got != 2 {
		t.Fatalf("a later change must emit again: got %d", got)
	}
}

func TestIdentifyTargetsUseUINumbersAndNicknames(t *testing.T) {
	prov := &displaytest.Provider{Snap: display.Snapshot{Monitors: displaytest.ReferenceSetup()}}
	snap, err := display.NewManager(prov).Snapshot(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	got := IdentifyTargets(snap, map[string]string{snap.Monitors[1].ID: "Vertical"})
	if len(got) != 2 { // the Gamma is disabled
		t.Fatalf("targets %+v", got)
	}
	if got[0].Number != 1 || got[0].Name != "ALPHA 27Q" || got[1].Number != 2 || got[1].Name != "Vertical" || got[1].Bounds.X != -1440 {
		t.Fatalf("targets %+v", got)
	}
}
