package profiles

import (
	"fmt"
	"strings"

	"github.com/nycholasmarques/screenops/internal/display"
)

// MatchStatus is how a profile display maps to the present monitors.
type MatchStatus string

const (
	// MatchExact: the same monitor (same stable ID, nothing to confuse it with).
	MatchExact MatchStatus = "exact"
	// MatchProbable: one present monitor of the same model, but not the same
	// ID (e.g. a monitor without serial moved to another port). Needs confirmation.
	MatchProbable MatchStatus = "probable"
	// MatchAmbiguous: several present monitors could be it. The user chooses.
	MatchAmbiguous MatchStatus = "ambiguous"
	// MatchMissing: not connected (or on another input).
	MatchMissing MatchStatus = "missing"
)

// Match is the outcome for one profile display.
type Match struct {
	Display Display
	Status  MatchStatus
	// Monitor is the present monitor for exact and probable matches.
	Monitor *display.Monitor
	// Candidates are the choices for an ambiguous match (and the single
	// candidate of a probable one).
	Candidates []display.Monitor
	Why        MatchReason
}

// Reason is Why in English ("" for an exact match).
func (m Match) Reason() string { return m.Why.String() }

// Report is the compatibility report shown before applying.
type Report struct {
	Matches []Match
	// Unlisted are present monitors the profile does not refer to.
	Unlisted []display.Monitor
	// Problems are modes the matched monitor does not list.
	Problems []ModeProblem
}

func present(m display.Monitor) bool {
	return m.State == display.StateActive || m.State == display.StateDetectedDisabled
}

func sameModel(r MonitorRef, m display.Monitor) bool {
	return strings.EqualFold(r.Identity.ManufacturerID, m.Identity.ManufacturerID) &&
		strings.EqualFold(r.Identity.ProductCode, m.Identity.ProductCode)
}

// MatchProfile maps every display of p to the monitors of snap. It never
// picks silently: anything short of an exact match is reported as probable
// or ambiguous for the user to confirm (the CLI asks in the terminal).
func MatchProfile(p Profile, snap display.Snapshot) Report {
	var mons []display.Monitor
	for _, m := range snap.Monitors {
		if present(m) {
			mons = append(mons, m)
		}
	}
	rep := Report{Matches: make([]Match, len(p.Displays))}
	claimed := map[string]bool{} // present monitor IDs taken by an exact match

	// Pass 1: exact IDs.
	for i, d := range p.Displays {
		rep.Matches[i] = Match{Display: d}
		for j := range mons {
			m := mons[j]
			if m.ID != d.Monitor.ID {
				continue
			}
			switch {
			case m.Ambiguous:
				rep.Matches[i].Status = MatchAmbiguous
				rep.Matches[i].Why = MatchReason{Kind: ReasonIdentical}
			case d.Monitor.Strength == display.IdentityWeak && hasTwin(m, mons):
				rep.Matches[i].Status = MatchAmbiguous
				rep.Matches[i].Why = MatchReason{Kind: ReasonTwinNoSerial}
			default:
				rep.Matches[i].Status = MatchExact
				rep.Matches[i].Monitor = &m
				claimed[m.ID] = true
			}
		}
	}

	// Pass 2: same model, not claimed.
	for i := range rep.Matches {
		mt := &rep.Matches[i]
		if mt.Status == MatchExact {
			continue
		}
		var cands []display.Monitor
		for _, m := range mons {
			if claimed[m.ID] || !sameModel(mt.Display.Monitor, m) {
				continue
			}
			// Two strong identities with different serials are different units.
			if mt.Display.Monitor.Strength == display.IdentityStrong && m.Strength == display.IdentityStrong && m.ID != mt.Display.Monitor.ID {
				continue
			}
			cands = append(cands, m)
		}
		switch {
		case len(cands) == 0:
			mt.Status = MatchMissing
			mt.Why = MatchReason{Kind: ReasonNotConnected}
		case len(cands) == 1 && mt.Status != MatchAmbiguous:
			mt.Status = MatchProbable
			mt.Monitor = &cands[0]
			mt.Candidates = cands
			mt.Why = probableReason(mt.Display.Monitor, cands[0])
		default:
			mt.Status = MatchAmbiguous
			mt.Candidates = cands
			if mt.Why.Kind == "" {
				mt.Why = MatchReason{Kind: ReasonCandidates, Count: len(cands)}
			}
		}
	}

	// Unlisted: present monitors no display refers to or could refer to.
	referenced := map[string]bool{}
	for _, mt := range rep.Matches {
		if mt.Monitor != nil {
			referenced[mt.Monitor.ID] = true
		}
		for _, c := range mt.Candidates {
			referenced[c.ID] = true
		}
	}
	for _, m := range mons {
		if !referenced[m.ID] {
			rep.Unlisted = append(rep.Unlisted, m)
		}
	}
	rep.Problems = modeProblems(rep.Matches)
	return rep
}

func hasTwin(m display.Monitor, mons []display.Monitor) bool {
	for _, o := range mons {
		if o.ID != m.ID && o.Strength == display.IdentityWeak &&
			strings.EqualFold(o.Identity.ManufacturerID, m.Identity.ManufacturerID) &&
			strings.EqualFold(o.Identity.ProductCode, m.Identity.ProductCode) {
			return true
		}
	}
	return false
}

func probableReason(r MonitorRef, m display.Monitor) MatchReason {
	why := MatchReason{Kind: ReasonSameModel}
	if r.Strength == display.IdentityWeak || m.Strength == display.IdentityWeak {
		why.Kind = ReasonSameModelNoSerial
	}
	if r.NativeResolution != nil && m.NativeResolution != nil && *r.NativeResolution != *m.NativeResolution {
		saved, now := *r.NativeResolution, *m.NativeResolution
		why.SavedNative, why.NowNative = &saved, &now
	}
	return why
}

func modeProblems(ms []Match) []ModeProblem {
	var out []ModeProblem
	for _, mt := range ms {
		d := mt.Display
		if mt.Monitor == nil || !d.Enabled || d.Mode == nil {
			continue
		}
		size := display.Size{Width: d.Mode.Width, Height: d.Mode.Height}
		resOK, hzOK := display.SupportsMode(mt.Monitor.AvailableModes, size, d.Mode.Refresh.Hz())
		p := ModeProblem{Monitor: displayLabel(d), MonitorID: d.Monitor.ID, Size: size}
		switch {
		case !resOK:
			out = append(out, p)
		case !hzOK:
			hz := d.Mode.Refresh.Hz()
			p.Hz = &hz
			out = append(out, p)
		}
	}
	return out
}

func label(d Display) string {
	name := d.Label
	if name == "" {
		name = d.Monitor.Name
	}
	return fmt.Sprintf("%s (%s)", name, d.Monitor.ID)
}

// String is the display's nickname (or monitor name) with its ID.
func (d Display) String() string { return label(d) }

// Missing returns the displays that are not connected, split by whether the
// profile wants them enabled (those block a full apply).
func (r Report) Missing() (enabled, disabled []Display) {
	for _, mt := range r.Matches {
		if mt.Status != MatchMissing {
			continue
		}
		if mt.Display.Enabled {
			enabled = append(enabled, mt.Display)
		} else {
			disabled = append(disabled, mt.Display)
		}
	}
	return enabled, disabled
}

// NeedsChoice reports whether any display is probable or ambiguous.
func (r Report) NeedsChoice() bool {
	for _, mt := range r.Matches {
		if mt.Status == MatchProbable || mt.Status == MatchAmbiguous {
			return true
		}
	}
	return false
}
