package services

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/nycholasmarques/screenops/internal/ddc"
	"github.com/nycholasmarques/screenops/internal/display"
	"github.com/nycholasmarques/screenops/internal/profiles"
	"github.com/nycholasmarques/screenops/internal/recovery"
)

// switchedInput is an input a profile apply switched, to switch back on a
// rollback.
type switchedInput struct {
	step   profiles.InputStep
	before uint8
}

// inputRun switches the inputs of one profile apply. Its methods run as
// recovery hooks, under the apply lock.
type inputRun struct {
	s      *InputService
	names  map[string]string // monitor ID + value → "Console (0x11)"
	before []switchedInput
	after  []switchedInput
}

// InputNote describes one input step of a profile apply for the
// confirmation, as data the GUI words in the user's language.
type InputNote struct {
	// Monitor is the profile's label for the monitor; empty with Skip
	// "inputs-off", which stands for every step.
	Monitor string `json:"monitor,omitempty"`
	// Input is the input's name (the user's, else the MCCS one); empty
	// when neither is known.
	Input string             `json:"input,omitempty"`
	Value uint8              `json:"value"`
	When  profiles.InputWhen `json:"when,omitempty"`
	// Skip is why the step will not run ("" when it will).
	Skip profiles.InputSkip `json:"skip,omitempty"`
}

// String is the English line for the CLI-style change list and the log.
func (n InputNote) String() string {
	if n.Skip == profiles.SkipInputsOff {
		return "Inputs not switched: input switching is off in Settings."
	}
	name := n.Input
	if name == "" {
		name = "input"
	}
	name = fmt.Sprintf("%s (0x%02X)", name, n.Value)
	switch {
	case n.Skip != "":
		return fmt.Sprintf("%s: input %s not switched — %s", n.Monitor, name, n.Skip.Text())
	case n.When == profiles.InputBeforeApply:
		return fmt.Sprintf("%s: input → %s, before Windows turns it off", n.Monitor, name)
	case n.When == profiles.InputAfterApply:
		return fmt.Sprintf("%s: input → %s, once Windows turns it on", n.Monitor, name)
	default:
		return fmt.Sprintf("%s: input → %s, after you confirm", n.Monitor, name)
	}
}

// profileHooks turns the input steps of a profile apply into apply hooks.
// Notes describe every step
// for the confirmation, including the ones that will not run and why.
func (s *InputService) profileHooks(steps []profiles.InputStep) (*recovery.Hooks, []InputNote, error) {
	if len(steps) == 0 {
		return nil, nil, nil
	}
	if s == nil || s.enabled() != nil {
		return nil, []InputNote{{Skip: profiles.SkipInputsOff}}, nil
	}
	reg, err := s.store.LoadRegistry()
	if err != nil {
		return nil, nil, err
	}
	r := &inputRun{s: s, names: map[string]string{}}
	var before, after, confirm []profiles.InputStep
	var notes []InputNote
	for _, st := range steps {
		name := ddc.MCCSInputName(st.Value)
		if k, ok := reg.Known(st.MonitorID); ok {
			for _, in := range k.Inputs {
				if in.Value == st.Value {
					name = in.Name
				}
			}
			if st.Skip == "" && k.InputsUnsupported {
				st.Skip = profiles.SkipHidden
			}
		}
		note := InputNote{Monitor: st.Label, Input: name, Value: st.Value, When: st.When, Skip: st.Skip}
		if name == "" {
			name = "input"
		}
		r.names[nameKey(st.MonitorID, st.Value)] = fmt.Sprintf("%s (0x%02X)", name, st.Value)
		switch {
		case st.Skip != "":
			note.When = ""
		case st.When == profiles.InputBeforeApply:
			before = append(before, st)
		case st.When == profiles.InputAfterApply:
			after = append(after, st)
		default:
			confirm = append(confirm, st)
		}
		notes = append(notes, note)
	}
	h := &recovery.Hooks{}
	if len(before) > 0 {
		h.BeforeApply = func(ctx context.Context) error { return r.switchAll(ctx, before, &r.before, true) }
		h.AfterRestore = func(ctx context.Context) error { return r.undo(ctx, &r.before) }
	}
	if len(after) > 0 {
		h.AfterApply = func(ctx context.Context) error { return r.switchAll(ctx, after, &r.after, true) }
		h.BeforeRestore = func(ctx context.Context) error { return r.undo(ctx, &r.after) }
	}
	if len(confirm) > 0 {
		h.AfterConfirm = func(ctx context.Context) error {
			var done []switchedInput
			if err := r.switchAll(ctx, confirm, &done, false); err != nil {
				return fmt.Errorf("the layout was kept, but %w", err)
			}
			return nil
		}
	}
	return h, notes, nil
}

func nameKey(id string, v uint8) string { return fmt.Sprintf("%s/%02X", id, v) }

// Attempts per switch: a monitor Windows just turned on may not be
// reachable over DDC/CI for a moment.
const (
	profileInputAttempts = 3
	profileInputRetry    = time.Second
)

// switchAll switches each step in order and records it in done. On a
// failure it switches back what it did when undo is set.
func (r *inputRun) switchAll(ctx context.Context, steps []profiles.InputStep, done *[]switchedInput, undo bool) error {
	for _, st := range steps {
		before, err := r.set(ctx, st.MonitorID, st.Value)
		if err != nil {
			err = fmt.Errorf("switching %s to %s failed: %w", st.Label, r.names[nameKey(st.MonitorID, st.Value)], err)
			if undo {
				err = errors.Join(err, r.undo(ctx, done))
			}
			return err
		}
		*done = append(*done, switchedInput{step: st, before: before})
	}
	return nil
}

// undo switches the recorded inputs back, last first.
func (r *inputRun) undo(ctx context.Context, done *[]switchedInput) error {
	var errs []error
	for i := len(*done) - 1; i >= 0; i-- {
		sw := (*done)[i]
		if sw.before == sw.step.Value {
			continue
		}
		if _, err := r.set(ctx, sw.step.MonitorID, sw.before); err != nil {
			errs = append(errs, fmt.Errorf("could not switch %s back to input 0x%02X (%w); use the monitor's own buttons", sw.step.Label, sw.before, err))
		}
	}
	*done = nil
	return errors.Join(errs...)
}

// set switches one monitor, found by ID (its \\.\DISPLAYn may change when
// Windows turns it on), and returns the input it showed before.
func (r *inputRun) set(ctx context.Context, monitorID string, value uint8) (uint8, error) {
	s := r.s
	var last error
	for attempt := 1; attempt <= profileInputAttempts; attempt++ {
		if attempt > 1 {
			select {
			case <-ctx.Done():
				return 0, errors.Join(last, ctx.Err())
			case <-time.After(profileInputRetry):
			}
		}
		m, err := s.mgr.Find(ctx, monitorID)
		if err != nil {
			last = err
			continue
		}
		if m.State != display.StateActive || m.GDIDeviceName == "" {
			last = fmt.Errorf("%s is not on the desktop", m.ID)
			continue
		}
		s.log.Info("profile input: switching", "monitor", m.ID, "device", m.GDIDeviceName, "to", value, "attempt", attempt)
		sw, err := s.hooks.Set(ctx, m.GDIDeviceName, value, false)
		if err != nil {
			last = err
			s.log.Warn("profile input: switch failed", "monitor", m.ID, "attempt", attempt, "err", err)
			continue
		}
		if sw.After == nil || uint8(*sw.After&0xFF) != value {
			// The command went through but the monitor did not switch:
			// sending it again would not help.
			s.log.Warn("profile input: not switched", "monitor", m.ID, "result", sw)
			return uint8(sw.Before & 0xFF), errors.New("the monitor did not switch")
		}
		s.log.Info("profile input: switched", "monitor", m.ID, "from", uint8(sw.Before&0xFF), "to", value, "after", sw.AfterTime)
		return uint8(sw.Before & 0xFF), nil
	}
	return 0, last
}
