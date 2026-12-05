package recovery

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/nycholasmarques/screenops/internal/display"
)

// DefaultTimeout is how long a change waits for confirmation.
const DefaultTimeout = 15 * time.Second

var (
	// ErrBusy: another apply is waiting for confirmation.
	ErrBusy = errors.New("another display change is in progress")
	// ErrInterrupted: an earlier change was never confirmed nor rolled back.
	ErrInterrupted = errors.New("an interrupted display change was found; restore it first (screenops-cli recover)")
	// ErrNothingToRecover: no pending snapshot.
	ErrNothingToRecover = errors.New("no interrupted display change to recover")
	// ErrVerify: Windows reported a different state than requested; rolled back.
	ErrVerify = errors.New("the display configuration did not match the request")
	// ErrFinished: Confirm/Revert after the change already ended.
	ErrFinished = errors.New("the change was already confirmed or rolled back")
	// ErrWrongAccount: the process runs under a different Windows account than
	// the signed-in user, so it would not share the per-user lock and recovery
	// snapshot with ScreenOps running in that session (returned by guards).
	ErrWrongAccount = errors.New("ScreenOps changes displays only as the signed-in Windows user")
)

// LockFunc takes the cross-process apply lock; it must fail fast when held.
type LockFunc func(path string) (release func() error, err error)

// Applier runs the safe apply pipeline: lock, snapshot, validate, apply,
// verify, confirm or roll back.
type Applier struct {
	mgr     *display.Manager
	changer display.Changer
	store   Store
	lock    LockFunc
	log     *slog.Logger
	program string
	guard   func() error // nil = no extra precondition

	mu sync.Mutex // in-process serialization; held while a change is pending
	// verifyAttempts/verifyDelay: re-query a few times; the new state may
	// take a moment to be reported after SetDisplayConfig returns.
	verifyAttempts int
	verifyDelay    time.Duration
}

// NewApplier wires the pipeline. program names the caller in pending.json.
func NewApplier(mgr *display.Manager, ch display.Changer, store Store, lock LockFunc, log *slog.Logger, program string) *Applier {
	if log == nil {
		log = slog.New(slog.DiscardHandler)
	}
	return &Applier{mgr: mgr, changer: ch, store: store, lock: lock, log: log, program: program, verifyAttempts: 5, verifyDelay: 300 * time.Millisecond}
}

// SetGuard installs a precondition checked before anything changes the
// display (Apply without DryRun, Recover, Discard). Reads and dry runs are
// not guarded. Call it before using the Applier.
func (a *Applier) SetGuard(g func() error) { a.guard = g }

// CheckGuard runs the guard; a non-nil error means changes are blocked.
func (a *Applier) CheckGuard() error {
	if a.guard == nil {
		return nil
	}
	return a.guard()
}

// Options for Apply.
type Options struct {
	Timeout time.Duration // 0 = DefaultTimeout
	DryRun  bool          // plan + validate only
	// Hooks change other state with the topology (input switching); nil = none. They are not run in a dry run.
	Hooks *Hooks
}

// Hooks run under the apply lock, around the topology change. Each one that
// fails must undo its own partial work before returning. Any may be nil.
// They are not part of the persisted recovery record: `recover` after a
// crash restores the topology only.
type Hooks struct {
	// BeforeApply runs after validation, before anything is captured or
	// changed; an error stops the apply with nothing changed.
	BeforeApply func(ctx context.Context) error
	// AfterApply runs once the new topology is verified, before the
	// countdown; an error rolls everything back.
	AfterApply func(ctx context.Context) error
	// BeforeRestore undoes AfterApply before the previous topology returns.
	BeforeRestore func(ctx context.Context) error
	// AfterRestore undoes BeforeApply once the previous topology is back.
	AfterRestore func(ctx context.Context) error
	// AfterConfirm runs after the user confirmed; an error is reported in
	// the result, the topology stays.
	AfterConfirm func(ctx context.Context) error
}

func (h *Hooks) run(ctx context.Context, f func(*Hooks) func(context.Context) error) error {
	if h == nil {
		return nil
	}
	if fn := f(h); fn != nil {
		return fn(ctx)
	}
	return nil
}

// Outcome of a pending change.
type Outcome string

const (
	OutcomeConfirmed      Outcome = "confirmed"
	OutcomeRevertedUser   Outcome = "reverted-by-user"
	OutcomeRevertedTimout Outcome = "reverted-timeout"
)

// Result is delivered once per pending change.
type Result struct {
	Outcome Outcome
	Err     error // non-nil if persisting or restoring failed
}

// Pending is an applied, not yet confirmed change.
type Pending struct {
	Plan     display.Plan
	Deadline time.Time

	a       *Applier
	native  display.NativeConfig
	release func() error
	hooks   *Hooks
	timer   *time.Timer
	once    sync.Once
	result  Result
	done    chan Result
}

// Apply plans, validates, snapshots, applies and verifies a change, then
// starts the confirmation timer. With DryRun it stops after validation and
// returns a nil Pending.
func (a *Applier) Apply(ctx context.Context, d display.DesiredTopology, opt Options) (*Pending, display.Plan, error) {
	if opt.Timeout <= 0 {
		opt.Timeout = DefaultTimeout
	}
	release, err := a.acquire()
	if err != nil {
		return nil, display.Plan{}, err
	}
	keep := false
	defer func() {
		if !keep {
			a.releaseAll(release)
		}
	}()

	if rec, err := a.store.Load(); err != nil {
		return nil, display.Plan{}, err
	} else if rec != nil {
		return nil, display.Plan{}, ErrInterrupted
	}

	snap, err := a.mgr.Snapshot(ctx)
	if err != nil {
		return nil, display.Plan{}, err
	}
	plan, err := display.PlanChange(snap, d)
	if err != nil {
		return nil, display.Plan{}, err
	}
	start := time.Now()
	if err := a.changer.Validate(ctx, plan); err != nil {
		a.log.Warn("display change rejected by validation", "changes", plan.Summary(), "err", err)
		return nil, plan, err
	}
	if opt.DryRun {
		a.log.Info("display change dry run ok", "changes", plan.Summary())
		return nil, plan, nil
	}
	if err := a.CheckGuard(); err != nil {
		return nil, plan, err
	}
	if err := opt.Hooks.run(ctx, func(h *Hooks) func(context.Context) error { return h.BeforeApply }); err != nil {
		return nil, plan, err
	}
	undoBefore := func(cause error) error {
		if err := opt.Hooks.run(context.Background(), func(h *Hooks) func(context.Context) error { return h.AfterRestore }); err != nil {
			return errors.Join(cause, err)
		}
		return cause
	}

	native, err := a.changer.Capture(ctx)
	if err != nil {
		return nil, plan, undoBefore(err)
	}
	if err := a.store.Save(Record{CreatedAt: time.Now().UTC(), PID: os.Getpid(), Program: a.program, Changes: plan.Changes, Items: plan.Items, Native: native}); err != nil {
		return nil, plan, undoBefore(err) // no topology applied yet
	}

	if err := a.changer.Apply(ctx, plan); err != nil {
		a.log.Error("display change apply failed", "changes", plan.Summary(), "err", err)
		return nil, plan, undoBefore(a.rollbackAfterFailure(native, fmt.Errorf("apply: %w", err)))
	}

	if mismatches := a.verify(ctx, plan); len(mismatches) > 0 {
		a.log.Error("display change verification failed", "changes", plan.Summary(), "mismatches", mismatches)
		return nil, plan, undoBefore(a.rollbackAfterFailure(native, fmt.Errorf("%w: %s", ErrVerify, strings.Join(mismatches, "; "))))
	}
	if err := opt.Hooks.run(ctx, func(h *Hooks) func(context.Context) error { return h.AfterApply }); err != nil {
		a.log.Error("display change: step after apply failed", "changes", plan.Summary(), "err", err)
		return nil, plan, undoBefore(a.rollbackAfterFailure(native, err))
	}

	p := &Pending{Plan: plan, Deadline: time.Now().Add(opt.Timeout), a: a, native: native, release: release, hooks: opt.Hooks, done: make(chan Result, 1)}
	p.timer = time.AfterFunc(opt.Timeout, func() { p.finish(OutcomeRevertedTimout) })
	keep = true
	a.log.Info("display change applied, waiting for confirmation", "changes", plan.Summary(), "timeout", opt.Timeout, "duration", time.Since(start))
	return p, plan, nil
}

// Done delivers the final result once.
func (p *Pending) Done() <-chan Result { return p.done }

// Confirm keeps the change and saves it for the next boot.
func (p *Pending) Confirm() Result { return p.finish(OutcomeConfirmed) }

// Revert restores the previous configuration now.
func (p *Pending) Revert() Result { return p.finish(OutcomeRevertedUser) }

func (p *Pending) finish(o Outcome) Result {
	ran := false
	p.once.Do(func() {
		ran = true
		p.timer.Stop()
		// Input switches (hooks) take a few seconds each over I²C.
		ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
		defer cancel()
		a := p.a
		res := Result{Outcome: o}
		if o == OutcomeConfirmed {
			if err := a.changer.Persist(ctx); err != nil {
				res.Err = fmt.Errorf("the change stays active but could not be saved for the next boot: %w", err)
			}
			if err := a.store.Clear(); err != nil && res.Err == nil {
				res.Err = err
			}
			if err := p.hooks.run(ctx, func(h *Hooks) func(context.Context) error { return h.AfterConfirm }); err != nil {
				res.Err = errors.Join(res.Err, err)
			}
		} else {
			before := p.hooks.run(ctx, func(h *Hooks) func(context.Context) error { return h.BeforeRestore })
			res.Err = a.restore(ctx, p.native)
			after := p.hooks.run(ctx, func(h *Hooks) func(context.Context) error { return h.AfterRestore })
			res.Err = errors.Join(res.Err, before, after)
		}
		a.log.Info("display change finished", "outcome", o, "changes", p.Plan.Summary(), "err", res.Err)
		a.releaseAll(p.release)
		p.result = res
		p.done <- res
	})
	if !ran {
		r := p.result
		if r.Outcome != o {
			r.Err = errors.Join(ErrFinished, r.Err)
		}
		return r
	}
	return p.result
}

// Interrupted returns the pending record of a change whose process ended
// without confirming or rolling back. It returns nil while another process
// is still waiting for its own confirmation (lock held).
func (a *Applier) Interrupted() (*Record, error) {
	release, err := a.acquire()
	if errors.Is(err, ErrBusy) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	defer a.releaseAll(release)
	return a.store.Load()
}

// Recover restores the snapshot of an interrupted change.
func (a *Applier) Recover(ctx context.Context) (*Record, error) {
	if err := a.CheckGuard(); err != nil {
		return nil, err
	}
	release, err := a.acquire()
	if err != nil {
		return nil, err
	}
	defer a.releaseAll(release)
	rec, err := a.store.Load()
	if err != nil {
		return nil, err
	}
	if rec == nil {
		return nil, ErrNothingToRecover
	}
	a.log.Info("recovering interrupted display change", "createdAt", rec.CreatedAt, "pid", rec.PID, "changes", strings.Join(rec.Changes, "; "))
	return rec, a.restore(ctx, rec.Native)
}

// Discard deletes the pending snapshot without restoring it (the user fixed
// the configuration by hand).
func (a *Applier) Discard() error {
	if err := a.CheckGuard(); err != nil {
		return err
	}
	release, err := a.acquire()
	if err != nil {
		return err
	}
	defer a.releaseAll(release)
	a.log.Info("discarding interrupted display change snapshot")
	return a.store.Clear()
}

// restore applies the snapshot; the recovery file is kept if it fails so
// `recover` can retry.
func (a *Applier) restore(ctx context.Context, native display.NativeConfig) error {
	if err := a.changer.Restore(ctx, native); err != nil {
		a.log.Error("display restore failed", "err", err)
		return fmt.Errorf("could not restore the previous display configuration (the recovery snapshot was kept): %w", err)
	}
	if err := a.store.Clear(); err != nil {
		return err
	}
	a.log.Info("display configuration restored")
	return nil
}

func (a *Applier) rollbackAfterFailure(native display.NativeConfig, cause error) error {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	if err := a.restore(ctx, native); err != nil {
		return errors.Join(cause, err)
	}
	return fmt.Errorf("%w (previous configuration restored)", cause)
}

func (a *Applier) verify(ctx context.Context, plan display.Plan) []string {
	var last []string
	for i := 0; i < a.verifyAttempts; i++ {
		if i > 0 {
			time.Sleep(a.verifyDelay)
		}
		snap, err := a.mgr.Snapshot(ctx)
		if err != nil {
			last = []string{"re-query failed: " + err.Error()}
			continue
		}
		if last = display.Verify(plan, snap); len(last) == 0 {
			return nil
		}
	}
	return last
}

func (a *Applier) acquire() (func() error, error) {
	if !a.mu.TryLock() {
		return nil, ErrBusy
	}
	release, err := a.lock(a.store.LockPath())
	if err != nil {
		a.mu.Unlock()
		if isLocked(err) {
			return nil, ErrBusy
		}
		return nil, fmt.Errorf("apply lock: %w", err)
	}
	return release, nil
}

func (a *Applier) releaseAll(release func() error) {
	if err := release(); err != nil {
		a.log.Warn("release apply lock", "err", err)
	}
	a.mu.Unlock()
}

// ErrLockHeld must be returned (or wrapped) by a LockFunc when another
// process holds the lock.
var ErrLockHeld = errors.New("apply lock is held by another process")

func isLocked(err error) bool { return errors.Is(err, ErrLockHeld) }
