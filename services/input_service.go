package services

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"time"

	"github.com/nycholasmarques/screenops/internal/ddc"
	"github.com/nycholasmarques/screenops/internal/display"
	"github.com/nycholasmarques/screenops/internal/profiles"
	"github.com/nycholasmarques/screenops/internal/recovery"
)

// EventInputTest carries an InputTestView whenever an input test starts,
// ends or fails.
const EventInputTest = "input:test"

// InputTestTimeout is how long a tested input stays before ScreenOps switches
// the monitor back to the input it showed.
const InputTestTimeout = 10 * time.Second

// ErrInputsOff: experimental input switching is off in Settings.
var ErrInputsOff = errors.New("input switching is experimental and turned off in Settings")

// ErrInputTestRunning: one input test at a time.
var ErrInputTestRunning = errors.New("an input test is already running")

// InputHooks are the DDC/CI and lock operations of internal/platform; tests
// replace them.
type InputHooks struct {
	Read func(ctx context.Context, gdiDeviceName string) (ddc.Reading, error)
	// ReadInput reads only VCP 0x60 (one short request).
	ReadInput func(ctx context.Context, gdiDeviceName string) (uint32, error)
	Set       func(ctx context.Context, gdiDeviceName string, value uint8, allowUndeclared bool) (ddc.Switch, error)
	// Lock takes the cross-process apply lock (no display change during a
	// test); it fails with recovery.ErrLockHeld when held.
	Lock func() (release func() error, err error)
}

// InputView is one input-source value of a monitor.
type InputView struct {
	Value        uint8  `json:"value"`
	StandardName string `json:"standardName,omitempty"` // MCCS name, unconfirmed
	Name         string `json:"name,omitempty"`         // the user's name
	Current      bool   `json:"current"`
}

// MonitorInputsView is the Inputs section of a monitor (Displays screen).
type MonitorInputsView struct {
	MonitorID string `json:"monitorId"`
	// Supported: the monitor answered and declares input values. Reason
	// says why not otherwise.
	Supported bool   `json:"supported"`
	Reason    string `json:"reason,omitempty"` // English
	// ReasonCode is Reason as a code the GUI words in the user's language;
	// ReasonDetail is the technical part (an error message), if any.
	ReasonCode   InputsReason `json:"reasonCode,omitempty"`
	ReasonDetail string       `json:"reasonDetail,omitempty"`
	// MarkedUnsupported: the user hid input switching for this monitor,
	// e.g. after a test that did not switch.
	MarkedUnsupported bool           `json:"markedUnsupported"`
	Inputs            []InputView    `json:"inputs"`
	Test              *InputTestView `json:"test,omitempty"`
}

// Input test states.
const (
	InputTestRunning      = "running"       // switched; back after the deadline unless kept
	InputTestReverting    = "reverting"     // switching back (takes a few seconds)
	InputTestKept         = "kept"          // the user kept the tested input
	InputTestReverted     = "reverted"      // switched back to the previous input
	InputTestNotSwitched  = "not-switched"  // the monitor still reports the old input
	InputTestRevertFailed = "revert-failed" // switching back failed: use the monitor's buttons
)

// InputTestView is the state of an input test.
type InputTestView struct {
	MonitorID string    `json:"monitorId"`
	From      uint8     `json:"from"`
	To        uint8     `json:"to"`
	State     string    `json:"state"`
	Deadline  time.Time `json:"deadline,omitzero"`
	Message   string    `json:"message,omitempty"`
}

// InputService names and tests monitor inputs over DDC/CI.
// Only VCP 0x60, only values the monitor declares.
type InputService struct {
	store   profiles.Store
	mgr     *display.Manager
	prefs   *SettingsService
	log     *slog.Logger
	emit    func(string, any)
	hooks   InputHooks
	timeout time.Duration

	mu   sync.Mutex
	test *inputTest
	// caps caches, per monitor ID, capabilities read successfully. They do
	// not change, and reading them is the slow, fragile part (seconds over
	// I²C); a switch still re-reads them before sending.
	caps map[string]ddc.Capabilities
}

type inputTest struct {
	view    InputTestView
	device  string
	release func() error
	timer   *time.Timer
	done    chan struct{} // closed when the test ends
}

// NewInputService builds the service. emit may be nil.
func NewInputService(store profiles.Store, mgr *display.Manager, prefs *SettingsService, log *slog.Logger, emit func(string, any), hooks InputHooks) *InputService {
	return &InputService{store: store, mgr: mgr, prefs: prefs, log: log, emit: emit, hooks: hooks, timeout: InputTestTimeout, caps: map[string]ddc.Capabilities{}}
}

func (s *InputService) enabled() error {
	if s.prefs == nil || !s.prefs.Current().ExperimentalInputSwitching {
		return ErrInputsOff
	}
	return nil
}

// MonitorInputs reads the monitor's inputs over DDC/CI (a few seconds) and
// merges the names saved in monitors.json.
func (s *InputService) MonitorInputs(ctx context.Context, monitorID string) (MonitorInputsView, error) {
	if err := s.enabled(); err != nil {
		return MonitorInputsView{}, err
	}
	v := MonitorInputsView{MonitorID: monitorID, Inputs: []InputView{}}
	m, err := s.mgr.Find(ctx, monitorID)
	if err != nil {
		return v, err
	}
	reg, err := s.store.LoadRegistry()
	if err != nil {
		return v, err
	}
	known, _ := reg.Known(m.ID)
	v.MarkedUnsupported = known.InputsUnsupported
	s.mu.Lock()
	if s.test != nil && s.test.view.MonitorID == m.ID {
		t := s.test.view
		v.Test = &t
	}
	s.mu.Unlock()
	if m.State != display.StateActive || m.GDIDeviceName == "" {
		v.ReasonCode = InputsNotActive
		v.Reason = v.ReasonCode.Text("")
		return v, nil
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	caps, input, code, detail := s.readInputs(ctx, m)
	if code != "" {
		v.ReasonCode, v.ReasonDetail, v.Reason = code, detail, code.Text(detail)
		return v, nil
	}
	names := map[uint8]string{}
	for _, in := range known.Inputs {
		names[in.Value] = in.Name
	}
	for _, val := range caps.InputValues {
		iv := InputView{Value: val, StandardName: ddc.MCCSInputName(val), Name: names[val]}
		iv.Current = input != nil && uint8(*input&0xFF) == val
		v.Inputs = append(v.Inputs, iv)
	}
	v.Supported = true
	return v, nil
}

// InputsReason is why a monitor's inputs cannot be listed.
type InputsReason string

const (
	InputsNotActive       InputsReason = "not-active"
	InputsNoAnswer        InputsReason = "no-answer"
	InputsNoCapabilities  InputsReason = "no-capabilities"
	InputsBadCapabilities InputsReason = "bad-capabilities"
	InputsNoInputSource   InputsReason = "no-input-source"
	InputsNoInputValues   InputsReason = "no-input-values"
)

// Text is the English sentence, with the technical detail where there is one.
func (r InputsReason) Text(detail string) string {
	switch r {
	case InputsNotActive:
		return "The monitor is not on the desktop; ScreenOps reaches only active monitors over DDC/CI."
	case InputsNoAnswer:
		return sentence("The monitor did not answer over DDC/CI: " + detail)
	case InputsNoCapabilities:
		return sentence("The monitor did not send its capabilities: " + detail)
	case InputsBadCapabilities:
		return sentence("The monitor's capabilities could not be read: " + detail)
	case InputsNoInputSource:
		return "The monitor does not offer input switching over DDC/CI (no VCP 0x60 in its capabilities)."
	case InputsNoInputValues:
		return "The monitor does not list its input values; ScreenOps does not guess them."
	}
	return sentence(string(r) + ": " + detail)
}

// readInputs returns the monitor's capabilities (cached after the first
// good read) and current input, or why the monitor cannot switch inputs.
func (s *InputService) readInputs(ctx context.Context, m display.Monitor) (ddc.Capabilities, *uint32, InputsReason, string) {
	s.mu.Lock()
	caps, cached := s.caps[m.ID]
	s.mu.Unlock()
	start := time.Now()
	if cached {
		cur, err := s.hooks.ReadInput(ctx, m.GDIDeviceName)
		s.log.Info("ddc: input read", "monitor", m.ID, "took", time.Since(start), "err", err)
		if err != nil {
			return caps, nil, InputsNoAnswer, err.Error()
		}
		return caps, &cur, "", ""
	}
	r, err := s.hooks.Read(ctx, m.GDIDeviceName)
	s.log.Info("ddc: monitor read", "monitor", m.ID, "took", time.Since(start), "err", err,
		"capsAttempts", r.CapabilitiesAttempts, "capsErr", r.CapabilitiesErr, "inputErr", r.InputErr)
	if err != nil {
		return caps, nil, InputsNoAnswer, err.Error()
	}
	if r.CapabilitiesErr != "" {
		return caps, nil, InputsNoCapabilities, r.CapabilitiesErr
	}
	caps, err = ddc.ParseCapabilities(r.Capabilities)
	switch {
	case err != nil:
		return caps, nil, InputsBadCapabilities, err.Error()
	case !caps.HasInputSource:
		return caps, nil, InputsNoInputSource, ""
	case len(caps.InputValues) == 0:
		return caps, nil, InputsNoInputValues, ""
	}
	s.mu.Lock()
	s.caps[m.ID] = caps
	s.mu.Unlock()
	return caps, r.Input, "", ""
}

// sentence ends a reason built from an error message with a full stop.
func sentence(s string) string {
	s = strings.TrimSpace(s)
	if !strings.HasSuffix(s, ".") {
		s += "."
	}
	return s
}

// SetInputName names one input of a monitor ("" removes the name).
func (s *InputService) SetInputName(ctx context.Context, monitorID string, value uint8, name string) error {
	return s.updateRegistry(ctx, monitorID, func(reg *profiles.Registry, id string) error {
		return reg.SetInputName(id, value, name)
	})
}

// SetInputsUnsupported hides (or shows again) input switching for a monitor.
func (s *InputService) SetInputsUnsupported(ctx context.Context, monitorID string, unsupported bool) error {
	return s.updateRegistry(ctx, monitorID, func(reg *profiles.Registry, id string) error {
		return reg.SetInputsUnsupported(id, unsupported)
	})
}

func (s *InputService) updateRegistry(ctx context.Context, monitorID string, f func(*profiles.Registry, string) error) error {
	if err := s.enabled(); err != nil {
		return err
	}
	snap, err := s.mgr.Snapshot(ctx)
	if err != nil {
		return err
	}
	m, err := s.mgr.Find(ctx, monitorID)
	if err != nil {
		return err
	}
	reg, err := s.store.LoadRegistry()
	if err != nil {
		return err
	}
	reg.Observe(snap, time.Now())
	if err := f(&reg, m.ID); err != nil {
		return err
	}
	return s.store.SaveRegistry(reg)
}

// TestInput switches the monitor to value and back to its current input
// after InputTestTimeout, unless KeepInput is called. The switch back runs
// in the backend, whether or not the UI is visible. No display change can
// run meanwhile (apply lock).
func (s *InputService) TestInput(ctx context.Context, monitorID string, value uint8) (InputTestView, error) {
	if err := s.enabled(); err != nil {
		return InputTestView{}, err
	}
	m, err := s.mgr.Find(ctx, monitorID)
	if err != nil {
		return InputTestView{}, err
	}
	if m.State != display.StateActive || m.GDIDeviceName == "" {
		return InputTestView{}, fmt.Errorf("%w: %s is not on the desktop", display.ErrInvalidChange, m.ID)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.test != nil {
		return InputTestView{}, ErrInputTestRunning
	}
	release, err := s.hooks.Lock()
	if err != nil {
		if errors.Is(err, recovery.ErrLockHeld) {
			return InputTestView{}, fmt.Errorf("%w: a display change is waiting for confirmation", recovery.ErrBusy)
		}
		return InputTestView{}, err
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	s.log.Info("input test: switching", "monitor", m.ID, "to", value)
	sw, err := s.hooks.Set(ctx, m.GDIDeviceName, value, false)
	if err != nil {
		s.releaseLock(release)
		return InputTestView{}, err
	}
	from := uint8(sw.Before & 0xFF)
	view := InputTestView{MonitorID: m.ID, From: from, To: value}
	if sw.After == nil || uint8(*sw.After&0xFF) != value {
		s.releaseLock(release)
		view.State = InputTestNotSwitched
		if sw.After != nil {
			view.Message = fmt.Sprintf("The monitor still reports input 0x%02X after %s.", uint8(*sw.After&0xFF), sw.AfterTime.Round(100*time.Millisecond))
		} else {
			view.Message = "The monitor stopped answering after the command (" + sw.AfterErr + ")."
		}
		s.log.Info("input test: not switched", "monitor", m.ID, "result", sw)
		s.send(view)
		return view, nil
	}
	view.State = InputTestRunning
	view.Deadline = time.Now().Add(s.timeout)
	t := &inputTest{view: view, device: m.GDIDeviceName, release: release, done: make(chan struct{})}
	t.timer = time.AfterFunc(s.timeout, func() { s.revert(t, "time is up") })
	s.test = t
	s.send(view)
	return view, nil
}

// KeepInput ends the running test and leaves the monitor on the tested input.
func (s *InputService) KeepInput() (InputTestView, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	t := s.test
	if t == nil || !t.timer.Stop() {
		return InputTestView{}, recovery.ErrFinished
	}
	s.releaseLock(t.release)
	s.test = nil
	t.view.State, t.view.Deadline = InputTestKept, time.Time{}
	close(t.done)
	s.log.Info("input test: kept", "monitor", t.view.MonitorID, "input", t.view.To)
	s.send(t.view)
	return t.view, nil
}

// RevertInput switches back now. When the switch back already started (the
// time ran out), it waits for it and returns how it ended.
func (s *InputService) RevertInput() (InputTestView, error) {
	s.mu.Lock()
	t := s.test
	s.mu.Unlock()
	if t == nil {
		return InputTestView{}, recovery.ErrFinished
	}
	if t.timer.Stop() {
		return s.revert(t, "user"), nil
	}
	return s.wait(t, 30*time.Second)
}

// ServiceShutdown switches a tested input back when the app closes, or waits
// for a switch back already under way.
func (s *InputService) ServiceShutdown() error {
	s.mu.Lock()
	t := s.test
	s.mu.Unlock()
	if t == nil {
		return nil
	}
	v := InputTestView{}
	if t.timer.Stop() {
		v = s.revert(t, "app closing")
	} else {
		var err error
		if v, err = s.wait(t, 30*time.Second); err != nil {
			return err
		}
	}
	if v.State == InputTestRevertFailed {
		return errors.New(v.Message)
	}
	return nil
}

// wait waits for the test t to end and returns its final state.
func (s *InputService) wait(t *inputTest, limit time.Duration) (InputTestView, error) {
	select {
	case <-t.done:
	case <-time.After(limit):
		return InputTestView{}, errors.New("switching the monitor back is taking too long")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return t.view, nil
}

// revert switches the monitor back. The service lock is not held during the
// I²C traffic (seconds): the UI can read the "reverting" state meanwhile.
func (s *InputService) revert(t *inputTest, why string) InputTestView {
	s.mu.Lock()
	if s.test != t || t.view.State != InputTestRunning {
		s.mu.Unlock()
		v, _ := s.wait(t, 30*time.Second)
		return v
	}
	t.view.State, t.view.Deadline = InputTestReverting, time.Time{}
	s.send(t.view)
	s.mu.Unlock()

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	s.log.Info("input test: switching back", "monitor", t.view.MonitorID, "to", t.view.From, "reason", why)
	sw, err := s.hooks.Set(ctx, t.device, t.view.From, false)
	s.releaseLock(t.release)

	s.mu.Lock()
	switch {
	case err != nil:
		t.view.State = InputTestRevertFailed
		t.view.Message = "Switching back failed (" + err.Error() + "). Use the monitor's own buttons."
	case sw.After == nil || uint8(*sw.After&0xFF) != t.view.From:
		t.view.State = InputTestRevertFailed
		t.view.Message = "The monitor did not confirm the switch back. If it does not show the PC, use its own buttons."
	default:
		t.view.State = InputTestReverted
	}
	s.test = nil
	v := t.view
	close(t.done)
	s.mu.Unlock()
	s.log.Info("input test: ended", "monitor", v.MonitorID, "state", v.State, "err", err)
	s.send(v)
	return v
}

func (s *InputService) releaseLock(release func() error) {
	if err := release(); err != nil {
		s.log.Warn("release apply lock", "err", err)
	}
}

func (s *InputService) send(v InputTestView) {
	if s.emit != nil {
		s.emit(EventInputTest, v)
	}
}
