package profiles

import (
	"fmt"

	"github.com/nycholasmarques/screenops/internal/display"
)

// The types below carry what the matching found as data, so the GUI can
// word it in the user's language. Their String methods give the English
// lines of the CLI and the log.

// ReasonKind is why a profile display is not an exact match.
type ReasonKind string

const (
	// ReasonIdentical: identical monitors cannot be told apart.
	ReasonIdentical ReasonKind = "identical"
	// ReasonTwinNoSerial: another monitor of the same model without a
	// serial number is connected; the ID only tells the ports apart.
	ReasonTwinNoSerial ReasonKind = "twin-no-serial"
	ReasonNotConnected ReasonKind = "not-connected"
	// ReasonSameModel: one monitor of the same model with another ID.
	ReasonSameModel ReasonKind = "same-model"
	// ReasonSameModelNoSerial: as ReasonSameModel, without a serial
	// number, so probably the same monitor on another port.
	ReasonSameModelNoSerial ReasonKind = "same-model-no-serial"
	// ReasonCandidates: Count connected monitors of the same model.
	ReasonCandidates ReasonKind = "candidates"
)

// MatchReason explains a probable, ambiguous or missing match.
type MatchReason struct {
	Kind  ReasonKind `json:"kind"`
	Count int        `json:"count,omitempty"`
	// SavedNative and NowNative are set when a probable match reports
	// another native resolution than the saved one.
	SavedNative *display.Size `json:"savedNative,omitempty"`
	NowNative   *display.Size `json:"nowNative,omitempty"`
}

func (r MatchReason) String() string {
	var s string
	switch r.Kind {
	case "":
		return ""
	case ReasonIdentical:
		s = "identical monitors cannot be told apart"
	case ReasonTwinNoSerial:
		s = "another monitor of the same model without a serial number is connected; the ID only tells the ports apart"
	case ReasonNotConnected:
		s = "not connected, turned off or on another input"
	case ReasonSameModel:
		s = "same model, different ID"
	case ReasonSameModelNoSerial:
		s = "same model without a serial number, probably on another port"
	case ReasonCandidates:
		s = fmt.Sprintf("%d connected monitors of the same model could be this one", r.Count)
	default:
		s = string(r.Kind)
	}
	if r.SavedNative != nil && r.NowNative != nil {
		s += fmt.Sprintf("; native resolution differs (%dx%d saved, %dx%d now)", r.SavedNative.Width, r.SavedNative.Height, r.NowNative.Width, r.NowNative.Height)
	}
	return s
}

// DifferenceKind is how a connected monitor differs from a profile.
type DifferenceKind string

const (
	DiffNotConnected DifferenceKind = "not-connected"
	// DiffUnconfirmed: the monitor is only a probable or ambiguous match
	// (Status).
	DiffUnconfirmed DifferenceKind = "unconfirmed"
	// DiffEnabled: Now is whether it is on; the profile wants the opposite.
	DiffEnabled DifferenceKind = "enabled"
	// DiffPrimary: Now is whether it is primary; the profile wants the opposite.
	DiffPrimary     DifferenceKind = "primary"
	DiffResolution  DifferenceKind = "resolution"  // Size is the profile's
	DiffRefresh     DifferenceKind = "refresh"     // Hz is the profile's
	DiffOrientation DifferenceKind = "orientation" // Orientation is the profile's
	DiffPosition    DifferenceKind = "position"    // At now, Want in the profile
	// DiffUnlistedActive: a monitor the profile does not list is on, and
	// the profile turns unlisted monitors off.
	DiffUnlistedActive DifferenceKind = "unlisted-active"
)

// Difference is one way the connected monitors differ from a profile.
type Difference struct {
	Kind DifferenceKind `json:"kind"`
	// Monitor is the profile's nickname or the monitor name.
	Monitor     string               `json:"monitor"`
	MonitorID   string               `json:"monitorId"`
	Status      MatchStatus          `json:"status,omitempty"`
	Now         bool                 `json:"now,omitempty"`
	Size        *display.Size        `json:"size,omitempty"`
	Hz          *float64             `json:"hz,omitempty"`
	Orientation *display.Orientation `json:"orientation,omitempty"`
	At          *display.Point       `json:"at,omitempty"`
	Want        *display.Point       `json:"want,omitempty"`
}

func (d Difference) String() string {
	l := fmt.Sprintf("%s (%s)", d.Monitor, d.MonitorID)
	switch d.Kind {
	case DiffNotConnected:
		return l + ": not connected"
	case DiffUnconfirmed:
		return fmt.Sprintf("%s: %s match", l, d.Status)
	case DiffEnabled:
		return fmt.Sprintf("%s: enabled is %v, profile wants %v", l, d.Now, !d.Now)
	case DiffPrimary:
		return fmt.Sprintf("%s: primary is %v, profile wants %v", l, d.Now, !d.Now)
	case DiffResolution:
		return fmt.Sprintf("%s: resolution differs (profile %dx%d)", l, d.Size.Width, d.Size.Height)
	case DiffRefresh:
		return fmt.Sprintf("%s: refresh differs (profile %g Hz)", l, *d.Hz)
	case DiffOrientation:
		return fmt.Sprintf("%s: orientation differs (profile %d°)", l, *d.Orientation)
	case DiffPosition:
		return fmt.Sprintf("%s: position %d,%d, profile %d,%d", l, d.At.X, d.At.Y, d.Want.X, d.Want.Y)
	case DiffUnlistedActive:
		return l + ": active, profile disables unlisted monitors"
	}
	return fmt.Sprintf("%s: %s", l, d.Kind)
}

// ModeProblem is a saved mode the matched monitor does not list.
type ModeProblem struct {
	Monitor   string       `json:"monitor"`
	MonitorID string       `json:"monitorId"`
	Size      display.Size `json:"size"`
	// Hz is set when the resolution is listed but not at this rate.
	Hz *float64 `json:"hz,omitempty"`
}

func (p ModeProblem) String() string {
	l := fmt.Sprintf("%s (%s)", p.Monitor, p.MonitorID)
	if p.Hz == nil {
		return fmt.Sprintf("%s: %dx%d is not in the monitor's mode list", l, p.Size.Width, p.Size.Height)
	}
	return fmt.Sprintf("%s: %g Hz is not available at %dx%d", l, *p.Hz, p.Size.Width, p.Size.Height)
}

// Strings gives the English lines of a list of differences or problems.
func Strings[T fmt.Stringer](items []T) []string {
	out := make([]string, len(items))
	for i, it := range items {
		out[i] = it.String()
	}
	return out
}

func displayLabel(d Display) string {
	if d.Label != "" {
		return d.Label
	}
	return d.Monitor.Name
}
