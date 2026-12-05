package services

import (
	"encoding/json"
	"errors"

	"github.com/nycholasmarques/screenops/internal/display"
	"github.com/nycholasmarques/screenops/internal/profiles"
	"github.com/nycholasmarques/screenops/internal/recovery"
	"github.com/nycholasmarques/screenops/internal/settings"
)

// ErrorInfo is what the UI shows for a failed call: what
// happened, the Windows API and code when one failed, and what to do. It is
// sent as the "cause" of the rejected promise (Wails Options.MarshalError).
type ErrorInfo struct {
	// Kind names the error for the GUI, which words the title and the
	// action in the user's language: one per entry of actions,
	// KindWindowsRefused or KindOther. What and Action stay in English (the
	// technical detail, also in the log).
	Kind   string `json:"kind"`
	What   string `json:"what"`
	API    string `json:"api,omitempty"`
	Code   string `json:"code,omitempty"`
	Action string `json:"action,omitempty"`
}

// apiError is implemented by the Win32 error types of internal/platform
// (StatusError, CallError) without importing them here.
type apiError interface {
	error
	APICall() (api, code string)
}

// actions maps known errors to a suggested next step, most specific first.
var actions = []struct {
	err    error
	kind   string
	action string
}{
	{recovery.ErrWrongAccount, "wrong-account", "Start ScreenOps normally from your own Windows session (not with \"Run as different user\")."},
	{ErrInputsOff, "inputs-off", "Turn on \"Input switching (experimental)\" in Settings."},
	{ErrInputTestRunning, "input-test-running", "Wait for the running input test to end, or keep or revert it."},
	{recovery.ErrBusy, "busy", "Another display change is running, maybe in screenops-cli or a second ScreenOps window. Wait for it to finish, then try again."},
	{recovery.ErrInterrupted, "interrupted", "Restore or keep the interrupted change on the Dashboard first."},
	{recovery.ErrVerify, "verify", "Windows applied something different, so the previous settings were restored. Try another resolution or refresh rate, or update the graphics driver."},
	{recovery.ErrFinished, "finished", "Nothing to do: the change already ended."},
	{display.ErrTopologyChanged, "topology-changed", "A monitor was connected or disconnected meanwhile. Reload and try again."},
	{display.ErrInvalidChange, "invalid-change", "Adjust the layout so every monitor touches another, none overlap and one stays enabled and primary."},
	{display.ErrNotFound, "monitor-not-found", "Reload: the monitor is no longer reported by Windows."},
	{display.ErrAmbiguousQuery, "ambiguous-query", "Pick the monitor by its full id."},
	{profiles.ErrIncompatible, "incompatible", "Connect the missing monitors, or apply without them from the Profiles screen."},
	{profiles.ErrNotConfirmed, "not-confirmed", "Choose which connected monitor each saved display is, then apply again."},
	{ErrNeedsProfilesScreen, "needs-profiles-screen", "Apply it from the Profiles screen, where you can choose the monitors or apply without the missing ones."},
	{ErrAlreadyCurrent, "already-current", "Nothing to do: Windows already uses this profile."},
	{profiles.ErrReadOnly, "read-only", "Update ScreenOps to edit this profile; it was saved by a newer version."},
	{profiles.ErrNotFound, "profile-not-found", "Reload the Profiles screen: the profile file is gone."},
	{profiles.ErrInvalidProfile, "invalid-profile", "Fix the highlighted values and save again."},
	{profiles.ErrConflict, "conflict", "Choose what to do with profiles that already exist: rename, replace or skip."},
	{ErrHotkeyInUse, "hotkey-in-use", "Pick another combination, or free it in the program that uses it. Your previous hotkeys stay active."},
	{settings.ErrInvalid, "invalid-setting", "Use one of the allowed values."},
}

// Kinds outside the actions list.
const (
	// KindWindowsRefused: a Windows API call failed (API and Code are set).
	KindWindowsRefused = "windows-refused"
	KindOther          = "other"
)

// Describe classifies err for the UI.
func Describe(err error) ErrorInfo {
	info := ErrorInfo{Kind: KindOther, What: err.Error()}
	var ae apiError
	if errors.As(err, &ae) {
		info.API, info.Code = ae.APICall()
		info.Kind = KindWindowsRefused
		info.Action = "Windows refused the request. Check the monitor cables and the graphics driver; the log (Settings → Open logs folder) has the details."
	}
	for _, a := range actions {
		if errors.Is(err, a.err) {
			info.Kind, info.Action = a.kind, a.action
			break
		}
	}
	return info
}

// MarshalError is the Wails error marshaler: every bound method error reaches
// the UI with its ErrorInfo. It never fails (Wails requirement).
func MarshalError(err error) []byte {
	b, jerr := json.Marshal(Describe(err))
	if jerr != nil {
		return nil // Wails falls back to its default marshaling
	}
	return b
}
