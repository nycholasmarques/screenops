package recovery_test

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/nycholasmarques/screenops/internal/display"
	"github.com/nycholasmarques/screenops/internal/display/displaytest"
	"github.com/nycholasmarques/screenops/internal/recovery"
)

// memLock emulates the cross-process lock.
type memLock struct {
	mu   sync.Mutex
	held map[string]bool
}

func (l *memLock) acquire(path string) (func() error, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.held == nil {
		l.held = map[string]bool{}
	}
	if l.held[path] {
		return nil, recovery.ErrLockHeld
	}
	l.held[path] = true
	return func() error {
		l.mu.Lock()
		defer l.mu.Unlock()
		delete(l.held, path)
		return nil
	}, nil
}

type rig struct {
	prov  *displaytest.Provider
	ch    *displaytest.Changer
	store recovery.Store
	lock  *memLock
	a     *recovery.Applier
	ids   map[string]string
}

func newRig(t *testing.T) *rig {
	t.Helper()
	r := &rig{prov: &displaytest.Provider{Snap: display.Snapshot{Monitors: displaytest.ReferenceSetup()}}, lock: &memLock{}}
	r.ch = &displaytest.Changer{P: r.prov}
	r.store = recovery.Store{Dir: t.TempDir()}
	mgr := display.NewManager(r.prov)
	r.a = recovery.NewApplier(mgr, r.ch, r.store, r.lock.acquire, nil, "test")
	s, err := mgr.Snapshot(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	r.ids = map[string]string{}
	for _, m := range s.Monitors {
		r.ids[m.Identity.ManufacturerID] = m.ID
	}
	return r
}

func (r *rig) disableBeta() display.DesiredTopology {
	off := false
	return display.DesiredTopology{Monitors: []display.MonitorChange{{ID: r.ids["BTA"], Enabled: &off}}}
}

func (r *rig) betaActive(t *testing.T) bool {
	t.Helper()
	for _, m := range r.prov.Snap.Monitors {
		if m.Identity.ManufacturerID == "BTA" {
			return m.State == display.StateActive
		}
	}
	t.Fatal("Beta missing")
	return false
}

func (r *rig) pendingExists(t *testing.T) bool {
	t.Helper()
	rec, err := r.store.Load()
	if err != nil {
		t.Fatal(err)
	}
	return rec != nil
}

func TestApplyConfirm(t *testing.T) {
	r := newRig(t)
	p, _, err := r.a.Apply(context.Background(), r.disableBeta(), recovery.Options{Timeout: time.Minute})
	if err != nil {
		t.Fatal(err)
	}
	if r.betaActive(t) || !r.pendingExists(t) {
		t.Fatal("change must be applied with a pending snapshot on disk")
	}
	if rec, err := r.store.Load(); err != nil || len(rec.Items) != 1 || rec.Items[0].Kind != display.ChangeDisable || rec.Items[0].String() != rec.Changes[0] {
		t.Fatalf("saved record: %+v %v", rec, err)
	}
	if res := p.Confirm(); res.Outcome != recovery.OutcomeConfirmed || res.Err != nil {
		t.Fatalf("confirm: %+v", res)
	}
	if r.betaActive(t) || r.pendingExists(t) || r.ch.Persisted != 1 {
		t.Fatal("confirmed change must stay, be persisted, and clear the snapshot")
	}
	if res := p.Revert(); !errors.Is(res.Err, recovery.ErrFinished) {
		t.Fatalf("revert after confirm must report ErrFinished, got %+v", res)
	}
}

func TestApplyTimeoutRollsBack(t *testing.T) {
	r := newRig(t)
	p, _, err := r.a.Apply(context.Background(), r.disableBeta(), recovery.Options{Timeout: 30 * time.Millisecond})
	if err != nil {
		t.Fatal(err)
	}
	select {
	case res := <-p.Done():
		if res.Outcome != recovery.OutcomeRevertedTimout || res.Err != nil {
			t.Fatalf("result: %+v", res)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timeout did not roll back")
	}
	if !r.betaActive(t) || r.pendingExists(t) || r.ch.Persisted != 0 {
		t.Fatal("previous configuration must be back, snapshot cleared, nothing persisted")
	}
}

func TestApplyRevert(t *testing.T) {
	r := newRig(t)
	p, _, err := r.a.Apply(context.Background(), r.disableBeta(), recovery.Options{Timeout: time.Minute})
	if err != nil {
		t.Fatal(err)
	}
	if res := p.Revert(); res.Outcome != recovery.OutcomeRevertedUser || res.Err != nil {
		t.Fatalf("revert: %+v", res)
	}
	if !r.betaActive(t) {
		t.Fatal("revert must restore")
	}
}

func TestSecondApplyIsBusy(t *testing.T) {
	r := newRig(t)
	p, _, err := r.a.Apply(context.Background(), r.disableBeta(), recovery.Options{Timeout: time.Minute})
	if err != nil {
		t.Fatal(err)
	}
	defer p.Revert()
	if _, _, err := r.a.Apply(context.Background(), r.disableBeta(), recovery.Options{}); !errors.Is(err, recovery.ErrBusy) {
		t.Fatalf("same process: want ErrBusy, got %v", err)
	}
	other := recovery.NewApplier(display.NewManager(r.prov), r.ch, r.store, r.lock.acquire, nil, "other")
	if _, _, err := other.Apply(context.Background(), r.disableBeta(), recovery.Options{}); !errors.Is(err, recovery.ErrBusy) {
		t.Fatalf("other process: want ErrBusy, got %v", err)
	}
	if rec, err := other.Interrupted(); rec != nil || err != nil {
		t.Fatalf("a change waiting in another process is not interrupted: %v %v", rec, err)
	}
}

func TestInterruptedChangeIsRecovered(t *testing.T) {
	r := newRig(t)
	// Simulate a process that applied and died: snapshot saved, change applied.
	native, _ := r.ch.Capture(context.Background())
	if err := r.store.Save(recovery.Record{Changes: []string{"x"}, Native: native}); err != nil {
		t.Fatal(err)
	}
	r.prov.Snap.Monitors[1].State = display.StateDetectedDisabled

	if _, _, err := r.a.Apply(context.Background(), r.disableBeta(), recovery.Options{}); !errors.Is(err, recovery.ErrInterrupted) {
		t.Fatalf("want ErrInterrupted, got %v", err)
	}
	if rec, err := r.a.Interrupted(); err != nil || rec == nil {
		t.Fatalf("Interrupted: %v %v", rec, err)
	}
	if _, err := r.a.Recover(context.Background()); err != nil {
		t.Fatal(err)
	}
	if !r.betaActive(t) || r.pendingExists(t) {
		t.Fatal("recover must restore and clear")
	}
	if _, err := r.a.Recover(context.Background()); !errors.Is(err, recovery.ErrNothingToRecover) {
		t.Fatalf("want ErrNothingToRecover, got %v", err)
	}
}

func TestVerifyMismatchRollsBack(t *testing.T) {
	r := newRig(t)
	r.ch.ApplyIgnored = true
	_, _, err := r.a.Apply(context.Background(), r.disableBeta(), recovery.Options{})
	if !errors.Is(err, recovery.ErrVerify) {
		t.Fatalf("want ErrVerify, got %v", err)
	}
	if r.ch.Restored != 1 || r.pendingExists(t) {
		t.Fatal("mismatch must restore and clear the snapshot")
	}
}

func TestDryRunAndValidationFailureApplyNothing(t *testing.T) {
	r := newRig(t)
	if p, plan, err := r.a.Apply(context.Background(), r.disableBeta(), recovery.Options{DryRun: true}); err != nil || p != nil || len(plan.Changes) == 0 {
		t.Fatalf("dry run: p=%v plan=%v err=%v", p, plan, err)
	}
	r.ch.ValidateErr = errors.New("rejected")
	if _, _, err := r.a.Apply(context.Background(), r.disableBeta(), recovery.Options{}); err == nil {
		t.Fatal("validation error must stop the apply")
	}
	if r.ch.Applied != 0 || r.ch.Captured != 0 || r.pendingExists(t) || !r.betaActive(t) {
		t.Fatal("nothing may be applied or saved")
	}
}

func TestFailedRestoreKeepsSnapshot(t *testing.T) {
	r := newRig(t)
	p, _, err := r.a.Apply(context.Background(), r.disableBeta(), recovery.Options{Timeout: time.Minute})
	if err != nil {
		t.Fatal(err)
	}
	r.ch.RestoreErr = errors.New("driver said no")
	if res := p.Revert(); res.Err == nil {
		t.Fatal("restore failure must be reported")
	}
	if !r.pendingExists(t) {
		t.Fatal("snapshot must be kept so recover can retry")
	}
}

func TestGuardBlocksChangesButNotReads(t *testing.T) {
	r := newRig(t)
	native, _ := r.ch.Capture(context.Background())
	if err := r.store.Save(recovery.Record{Changes: []string{"x"}, Native: native}); err != nil {
		t.Fatal(err)
	}
	r.a.SetGuard(func() error { return recovery.ErrWrongAccount })

	if rec, err := r.a.Interrupted(); err != nil || rec == nil {
		t.Fatalf("Interrupted must stay readable: %v %v", rec, err)
	}
	if _, err := r.a.Recover(context.Background()); !errors.Is(err, recovery.ErrWrongAccount) {
		t.Fatalf("Recover: want ErrWrongAccount, got %v", err)
	}
	if err := r.a.Discard(); !errors.Is(err, recovery.ErrWrongAccount) {
		t.Fatalf("Discard: want ErrWrongAccount, got %v", err)
	}
	if !r.pendingExists(t) || r.ch.Restored != 0 {
		t.Fatal("a guarded Recover/Discard must leave the snapshot alone")
	}
	if err := r.store.Clear(); err != nil {
		t.Fatal(err)
	}

	if _, _, err := r.a.Apply(context.Background(), r.disableBeta(), recovery.Options{DryRun: true}); err != nil {
		t.Fatalf("dry run must not be guarded: %v", err)
	}
	if _, _, err := r.a.Apply(context.Background(), r.disableBeta(), recovery.Options{}); !errors.Is(err, recovery.ErrWrongAccount) {
		t.Fatalf("Apply: want ErrWrongAccount, got %v", err)
	}
	if r.ch.Applied != 0 || r.ch.Captured != 1 || r.pendingExists(t) || !r.betaActive(t) {
		t.Fatal("a guarded Apply must not capture, save or apply")
	}
	// The lock must be released after a guarded call.
	r.a.SetGuard(nil)
	if _, _, err := r.a.Apply(context.Background(), r.disableBeta(), recovery.Options{DryRun: true}); err != nil {
		t.Fatalf("lock leaked: %v", err)
	}
}

// hookLog records each hook with whether the Beta was on at that moment.
type hookLog struct {
	r     *rig
	t     *testing.T
	calls []string
	fail  string // hook name that fails
}

func (h *hookLog) hook(name string) func(context.Context) error {
	return func(context.Context) error {
		on := "off"
		if h.r.betaActive(h.t) {
			on = "on"
		}
		h.calls = append(h.calls, name+":"+on)
		if name == h.fail {
			return errors.New(name + " failed")
		}
		return nil
	}
}

func (h *hookLog) hooks() *recovery.Hooks {
	return &recovery.Hooks{BeforeApply: h.hook("before"), AfterApply: h.hook("after"), BeforeRestore: h.hook("before-restore"),
		AfterRestore: h.hook("after-restore"), AfterConfirm: h.hook("confirm")}
}

func TestHooksOrderOnRevertAndConfirm(t *testing.T) {
	r := newRig(t)
	h := &hookLog{r: r, t: t}
	p, _, err := r.a.Apply(context.Background(), r.disableBeta(), recovery.Options{Timeout: time.Hour, Hooks: h.hooks()})
	if err != nil {
		t.Fatal(err)
	}
	if res := p.Revert(); res.Err != nil {
		t.Fatal(res.Err)
	}
	want := "before:on after:off before-restore:off after-restore:on"
	if got := strings.Join(h.calls, " "); got != want {
		t.Fatalf("revert: %s, want %s", got, want)
	}

	h.calls = nil
	p, _, err = r.a.Apply(context.Background(), r.disableBeta(), recovery.Options{Timeout: time.Hour, Hooks: h.hooks()})
	if err != nil {
		t.Fatal(err)
	}
	if res := p.Confirm(); res.Err != nil {
		t.Fatal(res.Err)
	}
	if got := strings.Join(h.calls, " "); got != "before:on after:off confirm:off" {
		t.Fatalf("confirm: %s", got)
	}
}

func TestHookFailures(t *testing.T) {
	r := newRig(t)
	// BeforeApply fails: nothing changes, nothing to recover.
	h := &hookLog{r: r, t: t, fail: "before"}
	if _, _, err := r.a.Apply(context.Background(), r.disableBeta(), recovery.Options{Hooks: h.hooks()}); err == nil || !r.betaActive(t) {
		t.Fatalf("before: err %v, Beta on %v", err, r.betaActive(t))
	}
	if strings.Join(h.calls, " ") != "before:on" {
		t.Fatalf("before: %v", h.calls)
	}
	// AfterApply fails: the topology comes back, then BeforeApply is undone.
	h = &hookLog{r: r, t: t, fail: "after"}
	if _, _, err := r.a.Apply(context.Background(), r.disableBeta(), recovery.Options{Hooks: h.hooks()}); err == nil || !r.betaActive(t) {
		t.Fatalf("after: err %v, Beta on %v", err, r.betaActive(t))
	}
	if got := strings.Join(h.calls, " "); got != "before:on after:off after-restore:on" {
		t.Fatalf("after: %s", got)
	}
	if rec, err := r.store.Load(); err != nil || rec != nil {
		t.Fatalf("record left: %v %v", rec, err)
	}
	// AfterConfirm fails: the layout stays, the error is reported.
	h = &hookLog{r: r, t: t, fail: "confirm"}
	p, _, err := r.a.Apply(context.Background(), r.disableBeta(), recovery.Options{Timeout: time.Hour, Hooks: h.hooks()})
	if err != nil {
		t.Fatal(err)
	}
	if res := p.Confirm(); res.Err == nil || r.betaActive(t) {
		t.Fatalf("confirm: %v, Beta on %v", res.Err, r.betaActive(t))
	}
}
