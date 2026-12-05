package profiles

import (
	"errors"
	"fmt"
	"math"
	"strings"

	"github.com/nycholasmarques/screenops/internal/display"
)

var (
	// ErrIncompatible: the profile cannot be applied to the connected
	// monitors as they are (missing monitors, unanswered choices).
	ErrIncompatible = errors.New("profile does not fit the connected monitors")
	// ErrNotConfirmed: the user declined a probable match or made no choice.
	ErrNotConfirmed = errors.New("monitor assignment not confirmed")
)

// Chooser asks the user which present monitor a probable or ambiguous
// display is. Returning nil means "none of them / do not apply".
type Chooser func(m Match) (*display.Monitor, error)

// Resolve settles probable and ambiguous matches through choose. A monitor
// can be assigned to one display only. With a nil chooser it fails with
// ErrIncompatible as soon as a choice is needed (non-interactive use).
func (r *Report) Resolve(choose Chooser) error {
	used := map[string]bool{}
	for _, mt := range r.Matches {
		if mt.Status == MatchExact {
			used[mt.Monitor.ID] = true
		}
	}
	for i := range r.Matches {
		mt := &r.Matches[i]
		if mt.Status != MatchProbable && mt.Status != MatchAmbiguous {
			continue
		}
		if choose == nil {
			return fmt.Errorf("%w: %s is %s (%s); confirm it in an interactive terminal", ErrIncompatible, mt.Display, mt.Status, mt.Reason())
		}
		var free []display.Monitor
		for _, c := range mt.Candidates {
			if !used[c.ID] {
				free = append(free, c)
			}
		}
		if len(free) == 0 {
			return fmt.Errorf("%w: every candidate for %s is already assigned", ErrIncompatible, mt.Display)
		}
		mt.Candidates = free
		m, err := choose(*mt)
		if err != nil {
			return err
		}
		if m == nil {
			return fmt.Errorf("%w: %s", ErrNotConfirmed, mt.Display)
		}
		ok := false
		for _, c := range free {
			ok = ok || c.ID == m.ID
		}
		if !ok {
			return fmt.Errorf("%w: %s was not one of the candidates for %s", ErrNotConfirmed, m.ID, mt.Display)
		}
		chosen := *m
		mt.Monitor = &chosen
		used[m.ID] = true
	}
	return nil
}

// Desired turns a resolved report into the change the recovery pipeline
// applies. Missing displays the profile enables stop it unless allowPartial; the profile's primary must always be present, because the
// saved positions are relative to it. skipped lists what was left out.
func Desired(p Profile, r Report, allowPartial bool) (d display.DesiredTopology, skipped []string, err error) {
	d.SchemaVersion = display.SchemaVersion
	var missing []string
	for _, mt := range r.Matches {
		dd := mt.Display
		if mt.Monitor == nil {
			if mt.Status != MatchMissing {
				return display.DesiredTopology{}, nil, fmt.Errorf("%w: %s is %s and was not confirmed", ErrIncompatible, dd, mt.Status)
			}
			if !dd.Enabled {
				skipped = append(skipped, dd.String()+": not connected (the profile disables it anyway)")
				continue
			}
			if dd.Primary {
				return display.DesiredTopology{}, nil, fmt.Errorf("%w: the profile's primary monitor %s is not connected", ErrIncompatible, dd)
			}
			missing = append(missing, dd.String())
			skipped = append(skipped, dd.String()+": not connected — left out")
			continue
		}
		enabled := dd.Enabled
		c := display.MonitorChange{ID: mt.Monitor.ID, Enabled: &enabled}
		if dd.Enabled {
			c.Primary = dd.Primary
			if dd.Mode != nil {
				c.Resolution = &display.Size{Width: dd.Mode.Width, Height: dd.Mode.Height}
				hz := dd.Mode.Refresh.Hz()
				c.RefreshHz = &hz
			}
			if dd.Orientation != nil {
				o := *dd.Orientation
				c.Orientation = &o
			}
			if dd.Position != nil {
				pos := *dd.Position
				c.Position = &pos
			}
		}
		d.Monitors = append(d.Monitors, c)
	}
	if len(missing) > 0 && !allowPartial {
		return display.DesiredTopology{}, skipped, fmt.Errorf("%w: not connected: %s (use --allow-partial to apply the rest)", ErrIncompatible, strings.Join(missing, ", "))
	}
	if p.UnlistedPolicy == UnlistedDisable {
		off := false
		for _, m := range r.Unlisted {
			if m.State == display.StateActive {
				d.Monitors = append(d.Monitors, display.MonitorChange{ID: m.ID, Enabled: &off})
			}
		}
	}
	return d, skipped, nil
}

// Differences lists how the connected monitors differ from the profile;
// none means the profile is the current configuration. Only exact
// matches count: a probable or ambiguous match is a difference.
func Differences(p Profile, r Report) []Difference {
	var out []Difference
	var origin display.Point
	for _, mt := range r.Matches {
		if mt.Monitor != nil && mt.Monitor.Primary && mt.Monitor.Bounds != nil {
			origin = display.Point{X: mt.Monitor.Bounds.X, Y: mt.Monitor.Bounds.Y}
		}
	}
	for _, mt := range r.Matches {
		dd := mt.Display
		base := Difference{Monitor: displayLabel(dd), MonitorID: dd.Monitor.ID}
		add := func(d Difference) {
			d.Monitor, d.MonitorID = base.Monitor, base.MonitorID
			out = append(out, d)
		}
		if mt.Status == MatchMissing {
			if dd.Enabled {
				add(Difference{Kind: DiffNotConnected})
			}
			continue
		}
		if mt.Status != MatchExact {
			add(Difference{Kind: DiffUnconfirmed, Status: mt.Status})
			continue
		}
		m := mt.Monitor
		active := m.State == display.StateActive
		if active != dd.Enabled {
			add(Difference{Kind: DiffEnabled, Now: active})
			continue
		}
		if !active {
			continue
		}
		if m.Primary != dd.Primary {
			add(Difference{Kind: DiffPrimary, Now: m.Primary})
		}
		if dd.Mode != nil {
			if m.Resolution == nil || m.Resolution.Width != dd.Mode.Width || m.Resolution.Height != dd.Mode.Height {
				add(Difference{Kind: DiffResolution, Size: &display.Size{Width: dd.Mode.Width, Height: dd.Mode.Height}})
			} else if m.Refresh == nil || math.Abs(m.Refresh.Hz()-dd.Mode.Refresh.Hz()) >= 0.5 {
				hz := dd.Mode.Refresh.Hz()
				add(Difference{Kind: DiffRefresh, Hz: &hz})
			}
		}
		if dd.Orientation != nil && (m.Orientation == nil || *m.Orientation != *dd.Orientation) {
			o := *dd.Orientation
			add(Difference{Kind: DiffOrientation, Orientation: &o})
		}
		if dd.Position != nil && m.Bounds != nil {
			at := display.Point{X: m.Bounds.X - origin.X, Y: m.Bounds.Y - origin.Y}
			if at != *dd.Position {
				want := *dd.Position
				add(Difference{Kind: DiffPosition, At: &at, Want: &want})
			}
		}
	}
	if p.UnlistedPolicy == UnlistedDisable {
		for _, m := range r.Unlisted {
			if m.State == display.StateActive {
				out = append(out, Difference{Kind: DiffUnlistedActive, Monitor: m.Name, MonitorID: m.ID})
			}
		}
	}
	return out
}
