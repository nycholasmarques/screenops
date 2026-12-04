package profiles

import (
	"fmt"
	"math"
	"time"

	"github.com/nycholasmarques/screenops/internal/display"
)

// DisplayEdit is one monitor's state as set in the layout editor (edit a profile, or create one from the editor). Width/Height are
// the unrotated mode; X/Y the top-left corner. Mode, orientation and
// position are ignored for a disabled monitor.
type DisplayEdit struct {
	MonitorID   string  `json:"monitorId"`
	Enabled     bool    `json:"enabled"`
	Primary     bool    `json:"primary"`
	Width       int     `json:"width"`
	Height      int     `json:"height"`
	RefreshHz   float64 `json:"refreshHz"`
	Orientation int     `json:"orientation"`
	X           int     `json:"x"`
	Y           int     `json:"y"`
	// InputSource is kept for a disabled monitor too (its input is switched
	// before Windows turns it off); nil = leave the input alone.
	InputSource *uint8 `json:"inputSource,omitempty"`
}

// WithLayout returns p with its displays set from edits, normalized so the
// primary is at (0,0) and checked like a real desktop (no overlap, no gap).
// Every display of p must be in edits; an edit for a monitor p does not
// contain is an error unless it is disabled (then it is ignored). A refresh
// rate within 0.5 Hz of the saved one keeps the saved exact value.
func (p Profile) WithLayout(edits []DisplayEdit, now time.Time) (Profile, error) {
	byID := map[string]DisplayEdit{}
	for _, e := range edits {
		if _, dup := byID[e.MonitorID]; dup {
			return Profile{}, invalid("monitor %s is listed more than once", e.MonitorID)
		}
		byID[e.MonitorID] = e
	}
	out := p
	out.Displays = make([]Display, 0, len(p.Displays))
	used := map[string]bool{}
	for _, d := range p.Displays {
		e, ok := byID[d.Monitor.ID]
		if !ok {
			return Profile{}, invalid("the edited layout does not include %s", d)
		}
		used[d.Monitor.ID] = true
		nd := Display{Monitor: d.Monitor, Label: d.Label, Enabled: e.Enabled, Primary: e.Enabled && e.Primary, InputSource: e.InputSource}
		if e.Enabled {
			if e.Width <= 0 || e.Height <= 0 {
				return Profile{}, invalid("%s: resolution unknown", d)
			}
			if e.RefreshHz <= 0 || e.RefreshHz > 1000 {
				return Profile{}, invalid("%s: refresh rate unknown; connect the monitor to choose its mode", d)
			}
			refresh := display.Rational{Numerator: uint32(math.Round(e.RefreshHz * 1000)), Denominator: 1000}
			if d.Mode != nil && d.Mode.Width == e.Width && d.Mode.Height == e.Height && math.Abs(d.Mode.Refresh.Hz()-e.RefreshHz) < 0.5 {
				refresh = d.Mode.Refresh
			}
			o := display.Orientation(e.Orientation)
			nd.Mode = &Mode{Width: e.Width, Height: e.Height, Refresh: refresh}
			nd.Orientation = &o
			nd.Position = &display.Point{X: e.X, Y: e.Y}
		}
		out.Displays = append(out.Displays, nd)
	}
	for _, e := range edits {
		if !used[e.MonitorID] && e.Enabled {
			return Profile{}, invalid("monitor %s is not part of this profile", e.MonitorID)
		}
	}

	var origin *display.Point
	for _, d := range out.Displays {
		if d.Enabled && d.Primary {
			o := *d.Position
			origin = &o
		}
	}
	var rects []display.Rect
	var names []string
	for i := range out.Displays {
		d := &out.Displays[i]
		if !d.Enabled {
			continue
		}
		if origin != nil {
			d.Position = &display.Point{X: d.Position.X - origin.X, Y: d.Position.Y - origin.Y}
		}
		w, h := d.Mode.Width, d.Mode.Height
		if d.Orientation.Portrait() {
			w, h = h, w
		}
		rects = append(rects, display.Rect{X: d.Position.X, Y: d.Position.Y, Width: w, Height: h})
		names = append(names, d.String())
	}
	if err := out.Validate(); err != nil {
		return Profile{}, err
	}
	if err := display.CheckLayout(rects, names); err != nil {
		return Profile{}, fmt.Errorf("%w: %w", ErrInvalidProfile, err)
	}
	out.UpdatedAt = now.UTC()
	return out, nil
}
