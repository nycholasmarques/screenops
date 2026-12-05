package services

import (
	"context"
	"errors"
	"log/slog"
	"sync"
	"time"

	"github.com/nycholasmarques/screenops/internal/display"
	"github.com/nycholasmarques/screenops/internal/recovery"
)

// EventChangeFinished is emitted with a ChangeResult whenever a pending change
// ends (confirmed, reverted by the user or by the timeout).
const EventChangeFinished = "display:change-finished"

// EventChangePending is emitted with a PendingChange when a change is applied
// and waits for confirmation (main.go opens the confirmation window on the
// primary monitor).
const EventChangePending = "display:change-pending"

// PendingChange describes an applied change waiting for confirmation.
type PendingChange struct {
	// Changes is the English list (layout changes, then input notes);
	// Items and Inputs are the same as data for the GUI.
	Changes        []string         `json:"changes"`
	Items          []display.Change `json:"items"`
	Inputs         []InputNote      `json:"inputs"`
	DeadlineUnixMs int64            `json:"deadlineUnixMs"`
	TimeoutSeconds int              `json:"timeoutSeconds"`
}

// ChangeResult is the final state of a change.
type ChangeResult struct {
	Outcome string     `json:"outcome"` // confirmed | reverted-by-user | reverted-timeout
	Error   string     `json:"error,omitempty"`
	Detail  *ErrorInfo `json:"detail,omitempty"`
}

// InterruptedChange describes a change whose process ended before it was
// confirmed or rolled back.
type InterruptedChange struct {
	CreatedAt time.Time `json:"createdAt"`
	Program   string    `json:"program"`
	Changes   []string  `json:"changes"`
	// Items is nil for a change saved by a version before v1.1; the GUI
	// then shows Changes as saved, in English.
	Items []display.Change `json:"items"`
}

// ChangeService exposes the safe apply pipeline to the UI. The
// confirmation timer runs in Go; the UI only displays it.
type ChangeService struct {
	applier *recovery.Applier
	log     *slog.Logger
	emit    func(name string, data any)
	timeout time.Duration

	mu          sync.Mutex
	pending     *recovery.Pending
	pendingInfo PendingChange
}

// NewChangeService builds the service. emit sends events to the frontend.
func NewChangeService(a *recovery.Applier, log *slog.Logger, emit func(string, any)) *ChangeService {
	return &ChangeService{applier: a, log: log, emit: emit, timeout: recovery.DefaultTimeout}
}

var errNoPending = errors.New("there is no change waiting for confirmation")

// ApplyChange validates and applies one monitor change temporarily. The
// previous configuration comes back automatically unless ConfirmChange is
// called before the deadline.
func (s *ChangeService) ApplyChange(ctx context.Context, c display.MonitorChange) (PendingChange, error) {
	d := display.DesiredTopology{SchemaVersion: display.SchemaVersion, Monitors: []display.MonitorChange{c}}
	return s.start(ctx, d)
}

// Preview is the result of checking an edited layout without applying it.
type Preview struct {
	Changes []string         `json:"changes"`
	Items   []display.Change `json:"items"`
	// Error is why the layout cannot be applied ("" when Windows accepted it
	// in validate-only mode).
	Error  string     `json:"error,omitempty"`
	Detail *ErrorInfo `json:"detail,omitempty"`
}

// PreviewTopology plans d and asks Windows to validate it (SDC_VALIDATE);
// nothing is applied. A rejected layout is not an error of
// the call: it comes back in Preview.Error with the planned changes, if any.
func (s *ChangeService) PreviewTopology(ctx context.Context, d display.DesiredTopology) (Preview, error) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	d.SchemaVersion = display.SchemaVersion
	_, plan, err := s.applier.Apply(ctx, d, recovery.Options{DryRun: true})
	out := Preview{Changes: plan.Changes, Items: plan.Items}
	if out.Changes == nil {
		out.Changes, out.Items = []string{}, []display.Change{}
	}
	if err != nil {
		out.Error = err.Error()
		d := Describe(err)
		out.Detail = &d
	}
	return out, nil
}

// ApplyTopology applies an edited layout through the safe pipeline; like
// ApplyChange, it reverts unless confirmed before the deadline.
func (s *ChangeService) ApplyTopology(ctx context.Context, d display.DesiredTopology) (PendingChange, error) {
	d.SchemaVersion = display.SchemaVersion
	return s.start(ctx, d)
}

// start applies d temporarily and tracks the pending change; shared by
// single-monitor actions and profiles.
func (s *ChangeService) start(ctx context.Context, d display.DesiredTopology) (PendingChange, error) {
	return s.startWith(ctx, d, nil, nil, 0)
}

// startWith is start with hooks run around the topology change (profile
// input switches); notes are added to the listed changes
// and steps extends the time limit (each switch takes seconds over I²C).
func (s *ChangeService) startWith(ctx context.Context, d display.DesiredTopology, hooks *recovery.Hooks, notes []InputNote, steps int) (PendingChange, error) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second+time.Duration(steps)*20*time.Second)
	defer cancel()
	s.mu.Lock()
	timeout := s.timeout
	s.mu.Unlock()
	p, plan, err := s.applier.Apply(ctx, d, recovery.Options{Timeout: timeout, Hooks: hooks})
	if err != nil {
		s.log.Warn("ui change failed", "changes", plan.Summary(), "err", err)
		return PendingChange{}, err
	}
	changes := append([]string{}, plan.Changes...)
	for _, n := range notes {
		changes = append(changes, n.String())
	}
	if notes == nil {
		notes = []InputNote{}
	}
	info := PendingChange{Changes: changes, Items: plan.Items, Inputs: notes, DeadlineUnixMs: p.Deadline.UnixMilli(), TimeoutSeconds: int(timeout / time.Second)}
	s.mu.Lock()
	s.pending, s.pendingInfo = p, info
	s.mu.Unlock()
	go s.watch(p)
	if s.emit != nil {
		s.emit(EventChangePending, info)
	}
	return info, nil
}

// setTimeout changes the confirmation window of the next change (Settings).
func (s *ChangeService) setTimeout(d time.Duration) {
	if d <= 0 {
		d = recovery.DefaultTimeout
	}
	s.mu.Lock()
	s.timeout = d
	s.mu.Unlock()
}

func (s *ChangeService) watch(p *recovery.Pending) {
	res := <-p.Done()
	s.mu.Lock()
	if s.pending == p {
		s.pending = nil
	}
	s.mu.Unlock()
	if s.emit != nil {
		s.emit(EventChangeFinished, toResult(res))
	}
}

// CurrentPending returns the change waiting for confirmation, or nil.
func (s *ChangeService) CurrentPending() *PendingChange {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.pending == nil {
		return nil
	}
	info := s.pendingInfo
	return &info
}

// ConfirmChange keeps the pending change and saves it for the next boot.
func (s *ChangeService) ConfirmChange() (ChangeResult, error) {
	p := s.current()
	if p == nil {
		return ChangeResult{}, errNoPending
	}
	return toResult(p.Confirm()), nil
}

// RevertChange restores the previous configuration now.
func (s *ChangeService) RevertChange() (ChangeResult, error) {
	p := s.current()
	if p == nil {
		return ChangeResult{}, errNoPending
	}
	return toResult(p.Revert()), nil
}

// ChangeBlocked returns why display changes are disabled for this process
// (e.g. it runs under another Windows account), or nil when allowed. The
// UI shows it on every action instead of letting the user try.
func (s *ChangeService) ChangeBlocked() *ErrorInfo {
	if err := s.applier.CheckGuard(); err != nil {
		d := Describe(err)
		return &d
	}
	return nil
}

// InterruptedChange returns the interrupted change, or nil.
func (s *ChangeService) InterruptedChange() (*InterruptedChange, error) {
	rec, err := s.applier.Interrupted()
	if err != nil || rec == nil {
		return nil, err
	}
	return &InterruptedChange{CreatedAt: rec.CreatedAt, Program: rec.Program, Changes: rec.Changes, Items: rec.Items}, nil
}

// RecoverInterrupted restores the configuration saved before the interrupted change.
func (s *ChangeService) RecoverInterrupted(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	_, err := s.applier.Recover(ctx)
	return err
}

// DiscardInterrupted forgets the interrupted change and keeps the current configuration.
func (s *ChangeService) DiscardInterrupted() error { return s.applier.Discard() }

// ServiceShutdown reverts an unconfirmed change when the app closes: closing
// the window is not a confirmation.
func (s *ChangeService) ServiceShutdown() error {
	if p := s.current(); p != nil {
		s.log.Info("app closing with an unconfirmed change; reverting")
		if res := p.Revert(); res.Err != nil {
			return res.Err
		}
	}
	return nil
}

func (s *ChangeService) current() *recovery.Pending {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.pending
}

func toResult(r recovery.Result) ChangeResult {
	out := ChangeResult{Outcome: string(r.Outcome)}
	if r.Err != nil {
		out.Error = r.Err.Error()
		d := Describe(r.Err)
		out.Detail = &d
	}
	return out
}
