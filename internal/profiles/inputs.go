package profiles

import "github.com/nycholasmarques/screenops/internal/display"

// InputWhen says when a profile switches a monitor's input.
type InputWhen string

const (
	// InputBeforeApply: the profile turns the monitor off in Windows, so
	// its input is switched while it can still be reached.
	InputBeforeApply InputWhen = "before-apply"
	// InputAfterApply: the profile turns the monitor on; it can only be
	// reached once Windows has it, and it is switched before the
	// confirmation so the confirmation can be seen on it.
	InputAfterApply InputWhen = "after-apply"
	// InputAfterConfirm: the monitor stays on; its input is switched only
	// after the user confirms the new layout.
	InputAfterConfirm InputWhen = "after-confirm"
)

// InputSkip says why an input step cannot run.
type InputSkip string

const (
	SkipNotConnected InputSkip = "not-connected"
	// SkipAlreadyOff: the profile turns the monitor off and Windows already
	// has it off, so it cannot be reached over DDC/CI.
	SkipAlreadyOff InputSkip = "already-off"
	// SkipHidden: the user hid input switching for this monitor.
	SkipHidden InputSkip = "hidden"
	// SkipInputsOff: input switching is off in Settings (every step).
	SkipInputsOff InputSkip = "inputs-off"
)

// Text is the English reason, for logs and the CLI.
func (s InputSkip) Text() string {
	switch s {
	case SkipNotConnected:
		return "not connected"
	case SkipAlreadyOff:
		return "already off in Windows, where ScreenOps cannot reach it over DDC/CI"
	case SkipHidden:
		return "input switching is hidden for this monitor"
	case SkipInputsOff:
		return "input switching is off in Settings"
	}
	return string(s)
}

// InputStep is one input switch of a profile apply.
type InputStep struct {
	MonitorID string // the connected monitor (present ID)
	Label     string
	Value     uint8
	When      InputWhen
	// Skip says why the step cannot run ("" when it can); skipped steps are
	// reported, never dropped silently.
	Skip InputSkip
}

// InputSteps lists the input switches of profile p against the matches in
// r (after any choice was resolved). Displays without an input are left out.
func InputSteps(p Profile, r Report) []InputStep {
	var out []InputStep
	for _, mt := range r.Matches {
		d := mt.Display
		if d.InputSource == nil {
			continue
		}
		st := InputStep{Label: d.String(), Value: *d.InputSource}
		m := mt.Monitor
		switch {
		case m == nil:
			st.Skip = SkipNotConnected
		case !d.Enabled && m.State == display.StateActive:
			st.When = InputBeforeApply
		case !d.Enabled:
			st.Skip = SkipAlreadyOff
		case m.State == display.StateActive:
			st.When = InputAfterConfirm
		default:
			st.When = InputAfterApply
		}
		if m != nil {
			st.MonitorID = m.ID
		}
		out = append(out, st)
	}
	return out
}
