// Package services contains the thin Wails-bound services exposed to the
// frontend. They only adapt the core packages; no business logic lives here.
package services

import (
	"context"
	"errors"
	"log/slog"
	"sync"
	"time"

	"github.com/nycholasmarques/screenops/internal/display"
	"github.com/nycholasmarques/screenops/internal/version"
)

// EventTopologyChanged is emitted (no payload) when Windows reports a display
// change; the UI reloads the snapshot.
const EventTopologyChanged = "display:topology-changed"

// topologyDebounce merges the burst of WM_DISPLAYCHANGE messages Windows
// sends during one topology change into a single event.
const topologyDebounce = 500 * time.Millisecond

// IdentifyTarget is one active monitor to label with an overlay.
type IdentifyTarget struct {
	Number int
	Name   string
	Bounds display.Rect // desktop rectangle in physical pixels
}

// DisplayService exposes display information to the UI.
type DisplayService struct {
	mgr    *display.Manager
	log    *slog.Logger
	accent func() (string, error)
	emit   func(string, any)
	// identify shows the overlays and returns how many monitors it could
	// place one on. Set by main.go (it needs the Wails app); nil in tests.
	identify func([]IdentifyTarget) int

	mu    sync.Mutex
	timer *time.Timer
}

// NewDisplayService builds the service. accent and emit may be nil.
func NewDisplayService(mgr *display.Manager, log *slog.Logger, accent func() (string, error), emit func(string, any), identify func([]IdentifyTarget) int) *DisplayService {
	return &DisplayService{mgr: mgr, log: log, accent: accent, emit: emit, identify: identify}
}

// IdentifyTargets lists the active monitors with the numbers the UI uses
// (position in the snapshot, 1-based) and their nickname or name.
func IdentifyTargets(snap display.Snapshot, nicknames map[string]string) []IdentifyTarget {
	var out []IdentifyTarget
	for i, m := range snap.Monitors {
		if m.State != display.StateActive || m.Bounds == nil {
			continue
		}
		name := nicknames[m.ID]
		if name == "" {
			name = m.Name
		}
		out = append(out, IdentifyTarget{Number: i + 1, Name: name, Bounds: *m.Bounds})
	}
	return out
}

var errIdentify = errors.New("could not place the identify overlay on any monitor")

// Identify shows the number and name of each active monitor on that monitor
// for 3 seconds. nicknames come from the UI.
func (s *DisplayService) Identify(ctx context.Context, nicknames map[string]string) error {
	if s.identify == nil {
		return errors.ErrUnsupported
	}
	snap, err := s.Snapshot(ctx)
	if err != nil {
		return err
	}
	targets := IdentifyTargets(snap, nicknames)
	if n := s.identify(targets); n == 0 && len(targets) > 0 {
		return errIdentify
	} else if n < len(targets) {
		s.log.Warn("identify: some monitors had no matching screen", "placed", n, "monitors", len(targets))
	}
	return nil
}

// DisplayChanged is called from the window procedure on WM_DISPLAYCHANGE. It
// must return at once; the event is sent topologyDebounce after the last
// message. Exported for main.go only (it has no arguments or results, so the
// binding is harmless).
func (s *DisplayService) DisplayChanged() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.timer != nil {
		s.timer.Reset(topologyDebounce)
		return
	}
	s.timer = time.AfterFunc(topologyDebounce, func() {
		s.mu.Lock()
		s.timer = nil
		s.mu.Unlock()
		s.log.Info("display topology changed")
		if s.emit != nil {
			s.emit(EventTopologyChanged, nil)
		}
	})
}

// Snapshot returns the monitors currently reported by Windows.
func (s *DisplayService) Snapshot(ctx context.Context) (display.Snapshot, error) {
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	start := time.Now()
	snap, err := s.mgr.Snapshot(ctx)
	if err != nil {
		s.log.Error("snapshot failed", "err", err)
		return display.Snapshot{}, err
	}
	s.log.Info("snapshot", "monitors", len(snap.Monitors), "warnings", len(snap.Warnings), "duration", time.Since(start))
	return snap, nil
}

// Version returns build information.
func (s *DisplayService) Version() version.Info {
	return version.Get()
}

// AccentColor returns the Windows accent color ("#RRGGBB") or "" when unknown.
func (s *DisplayService) AccentColor() string {
	if s.accent == nil {
		return ""
	}
	c, err := s.accent()
	if err != nil {
		s.log.Debug("accent color unavailable", "err", err)
		return ""
	}
	return c
}
