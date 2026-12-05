package services

import (
	"context"
	"errors"
	"io"
	"log/slog"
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

// fakeMonitor answers DDC/CI like a monitor that switches (or, with ignore, one that
// it acknowledges writes but keeps its input).
type fakeMonitor struct {
	mu       sync.Mutex
	input    uint8
	ignore   bool
	sets     []uint8
	locked   bool
	capsRead int
	garbled  bool // the next capabilities reply is garbled once
	setDelay time.Duration
}

func (f *fakeMonitor) hooks() InputHooks {
	return InputHooks{
		Read: func(context.Context, string) (ddc.Reading, error) {
			f.mu.Lock()
			defer f.mu.Unlock()
			v := uint32(f.input)
			f.capsRead++
			if f.garbled {
				f.garbled = false
				return ddc.Reading{Capabilities: "1 ", Input: &v}, nil
			}
			return ddc.Reading{Capabilities: "(model(VG27A)vcp(10 60(0F 11 12)))", Input: &v}, nil
		},
		ReadInput: func(context.Context, string) (uint32, error) {
			f.mu.Lock()
			defer f.mu.Unlock()
			return uint32(f.input), nil
		},
		Set: func(_ context.Context, _ string, value uint8, _ bool) (ddc.Switch, error) {
			f.mu.Lock()
			defer f.mu.Unlock()
			time.Sleep(f.setDelay)
			sw := ddc.Switch{Before: uint32(f.input), Target: value}
			f.sets = append(f.sets, value)
			if !f.ignore {
				f.input = value
			}
			after := uint32(f.input)
			sw.After = &after
			return sw, nil
		},
		Lock: func() (func() error, error) {
			f.mu.Lock()
			defer f.mu.Unlock()
			if f.locked {
				return nil, recovery.ErrLockHeld
			}
			f.locked = true
			return func() error { f.mu.Lock(); f.locked = false; f.mu.Unlock(); return nil }, nil
		},
	}
}

func newTestInputs(t *testing.T, f *fakeMonitor) (*InputService, string, *[]InputTestView) {
	t.Helper()
	mons := displaytest.ReferenceSetup()
	mons[0].GDIDeviceName = `\\.\DISPLAY1`
	mgr := display.NewManager(&displaytest.Provider{Snap: display.Snapshot{Monitors: mons}})
	snap, err := mgr.Snapshot(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	prefs, _, _ := newTestSettings(t)
	if _, err := prefs.SetExperimentalInputSwitching(true); err != nil {
		t.Fatal(err)
	}
	var mu sync.Mutex
	var events []InputTestView
	emit := func(name string, data any) {
		if v, ok := data.(InputTestView); ok && name == EventInputTest {
			mu.Lock()
			events = append(events, v)
			mu.Unlock()
		}
	}
	s := NewInputService(profiles.Store{Dir: t.TempDir()}, mgr, prefs, slog.New(slog.NewTextHandler(io.Discard, nil)), emit, f.hooks())
	s.timeout = 50 * time.Millisecond
	return s, snap.Monitors[0].ID, &events
}

func TestInputsOffByDefault(t *testing.T) {
	s, id, _ := newTestInputs(t, &fakeMonitor{input: 0x0F})
	if _, err := s.prefs.SetExperimentalInputSwitching(false); err != nil {
		t.Fatal(err)
	}
	if _, err := s.MonitorInputs(context.Background(), id); !errors.Is(err, ErrInputsOff) {
		t.Fatalf("got %v", err)
	}
	if _, err := s.TestInput(context.Background(), id, 0x11); !errors.Is(err, ErrInputsOff) {
		t.Fatalf("got %v", err)
	}
}

func TestMonitorInputsWithNames(t *testing.T) {
	s, id, _ := newTestInputs(t, &fakeMonitor{input: 0x0F})
	ctx := context.Background()
	if err := s.SetInputName(ctx, id, 0x11, "Game"); err != nil {
		t.Fatal(err)
	}
	v, err := s.MonitorInputs(ctx, id)
	if err != nil || !v.Supported || len(v.Inputs) != 3 {
		t.Fatalf("%+v %v", v, err)
	}
	if !v.Inputs[0].Current || v.Inputs[0].StandardName != "DisplayPort-1" || v.Inputs[1].Name != "Game" {
		t.Fatalf("inputs: %+v", v.Inputs)
	}
	// A disabled monitor is not reachable.
	snap, _ := s.mgr.Snapshot(ctx)
	if v, err := s.MonitorInputs(ctx, snap.Monitors[2].ID); err != nil || v.Supported || v.Reason == "" || v.ReasonCode != InputsNotActive {
		t.Fatalf("disabled: %+v %v", v, err)
	}
}

func waitState(t *testing.T, events *[]InputTestView, state string) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		for _, e := range *events {
			if e.State == state {
				return
			}
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("no %q event in %+v", state, *events)
}

func TestInputTestSwitchesBackAfterTimeout(t *testing.T) {
	f := &fakeMonitor{input: 0x0F}
	s, id, events := newTestInputs(t, f)
	v, err := s.TestInput(context.Background(), id, 0x11)
	if err != nil || v.State != InputTestRunning || v.From != 0x0F {
		t.Fatalf("%+v %v", v, err)
	}
	if _, err := s.TestInput(context.Background(), id, 0x12); !errors.Is(err, ErrInputTestRunning) {
		t.Fatalf("second test: %v", err)
	}
	waitState(t, events, InputTestReverted)
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.input != 0x0F || f.locked || len(f.sets) != 2 {
		t.Fatalf("input 0x%02X locked=%v sets=%v", f.input, f.locked, f.sets)
	}
}

func TestInputTestKeep(t *testing.T) {
	f := &fakeMonitor{input: 0x0F}
	s, id, _ := newTestInputs(t, f)
	s.timeout = time.Hour
	if _, err := s.TestInput(context.Background(), id, 0x11); err != nil {
		t.Fatal(err)
	}
	if v, err := s.KeepInput(); err != nil || v.State != InputTestKept {
		t.Fatalf("%+v %v", v, err)
	}
	if _, err := s.KeepInput(); !errors.Is(err, recovery.ErrFinished) {
		t.Fatalf("second keep: %v", err)
	}
	if f.input != 0x11 || f.locked {
		t.Fatalf("input 0x%02X locked=%v", f.input, f.locked)
	}
}

func TestInputTestRevertNowAndShutdown(t *testing.T) {
	f := &fakeMonitor{input: 0x0F}
	s, id, _ := newTestInputs(t, f)
	s.timeout = time.Hour
	if _, err := s.TestInput(context.Background(), id, 0x11); err != nil {
		t.Fatal(err)
	}
	if v, err := s.RevertInput(); err != nil || v.State != InputTestReverted || f.input != 0x0F {
		t.Fatalf("%+v %v", v, err)
	}
	if _, err := s.TestInput(context.Background(), id, 0x12); err != nil {
		t.Fatal(err)
	}
	if err := s.ServiceShutdown(); err != nil || f.input != 0x0F || f.locked {
		t.Fatalf("shutdown: %v input 0x%02X locked=%v", err, f.input, f.locked)
	}
}

func TestInputTestNotSwitched(t *testing.T) {
	f := &fakeMonitor{input: 0x0F, ignore: true}
	s, id, _ := newTestInputs(t, f)
	v, err := s.TestInput(context.Background(), id, 0x11)
	if err != nil || v.State != InputTestNotSwitched || v.Message == "" || f.locked {
		t.Fatalf("%+v %v locked=%v", v, err, f.locked)
	}
	if err := s.SetInputsUnsupported(context.Background(), id, true); err != nil {
		t.Fatal(err)
	}
	if mv, _ := s.MonitorInputs(context.Background(), id); !mv.MarkedUnsupported {
		t.Fatal("not marked")
	}
}

func TestInputTestRefusedWhileChangePending(t *testing.T) {
	f := &fakeMonitor{input: 0x0F, locked: true}
	s, id, _ := newTestInputs(t, f)
	if _, err := s.TestInput(context.Background(), id, 0x11); !errors.Is(err, recovery.ErrBusy) {
		t.Fatalf("got %v", err)
	}
	if len(f.sets) != 0 {
		t.Fatal("nothing may be sent while a display change is pending")
	}
}

func TestMonitorInputsCachesCapabilities(t *testing.T) {
	f := &fakeMonitor{input: 0x0F, garbled: true}
	s, id, _ := newTestInputs(t, f)
	ctx := context.Background()
	// A garbled reply leaves the card with a reason and caches nothing.
	if v, err := s.MonitorInputs(ctx, id); err != nil || v.Supported || !strings.HasSuffix(v.Reason, ".") || v.ReasonCode == "" {
		t.Fatalf("garbled: %+v %v", v, err)
	}
	if v, err := s.MonitorInputs(ctx, id); err != nil || !v.Supported {
		t.Fatalf("retry: %+v %v", v, err)
	}
	f.mu.Lock()
	f.input = 0x11
	f.mu.Unlock()
	v, err := s.MonitorInputs(ctx, id)
	if err != nil || !v.Supported || !v.Inputs[1].Current {
		t.Fatalf("cached: %+v %v", v, err)
	}
	if f.capsRead != 2 {
		t.Fatalf("capabilities read %d times, want 2 (then cached)", f.capsRead)
	}
}

func TestRevertWhileSwitchingBack(t *testing.T) {
	f := &fakeMonitor{input: 0x0F}
	s, id, events := newTestInputs(t, f)
	s.timeout = 10 * time.Millisecond
	if _, err := s.TestInput(context.Background(), id, 0x11); err != nil {
		t.Fatal(err)
	}
	f.mu.Lock()
	f.setDelay = 200 * time.Millisecond
	f.mu.Unlock()
	waitState(t, events, InputTestReverting)
	// The time ran out and the switch back is under way: Switch back now
	// waits for it instead of failing.
	v, err := s.RevertInput()
	if err != nil || v.State != InputTestReverted {
		t.Fatalf("%+v %v", v, err)
	}
	if _, err := s.KeepInput(); !errors.Is(err, recovery.ErrFinished) {
		t.Fatalf("keep after the end: %v", err)
	}
	if f.input != 0x0F || f.locked {
		t.Fatalf("input 0x%02X locked=%v", f.input, f.locked)
	}
}
