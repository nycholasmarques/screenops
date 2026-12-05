package display

import (
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"
)

// ErrInvalidChange: the requested configuration breaks a ScreenOps rule
// (checked before asking the operating system).
var ErrInvalidChange = errors.New("invalid display change")

// MonitorChange describes the desired state of one monitor. Nil fields keep
// the current value. Monitors not mentioned are preserved.
type MonitorChange struct {
	ID          string       `json:"id"`
	Enabled     *bool        `json:"enabled,omitempty"`
	Primary     bool         `json:"primary,omitempty"`
	Resolution  *Size        `json:"resolution,omitempty"` // unrotated, as in Windows Settings
	RefreshHz   *float64     `json:"refreshHz,omitempty"`
	Orientation *Orientation `json:"orientation,omitempty"`
	Position    *Point       `json:"position,omitempty"` // top-left of the desktop rectangle
}

// DesiredTopology is the input of `screenops-cli apply --file` and of the GUI.
type DesiredTopology struct {
	SchemaVersion int             `json:"schemaVersion"`
	Monitors      []MonitorChange `json:"monitors"`
}

// TargetState is the complete desired state of one monitor after planning.
type TargetState struct {
	ID          string      `json:"id"`
	Name        string      `json:"name"`
	Enabled     bool        `json:"enabled"`
	Primary     bool        `json:"primary"`
	Position    Point       `json:"position"`
	Resolution  Size        `json:"resolution"`        // unrotated
	Refresh     *Rational   `json:"refresh,omitempty"` // nil: let the OS choose
	Orientation Orientation `json:"orientation"`
	WasEnabled  bool        `json:"wasEnabled"`
	// ModeChanged: resolution, refresh or orientation differ from the current
	// state, so the platform must not reuse the current signal timing.
	ModeChanged bool     `json:"modeChanged"`
	Volatile    Volatile `json:"volatile"` // handles from the snapshot used for planning
}

// Bounds is the desktop rectangle (rotated for 90°/270°).
func (t TargetState) Bounds() Rect {
	w, h := t.Resolution.Width, t.Resolution.Height
	if t.Orientation.Portrait() {
		w, h = h, w
	}
	return Rect{X: t.Position.X, Y: t.Position.Y, Width: w, Height: h}
}

// ChangeKind is what a planned change does to one monitor.
type ChangeKind string

const (
	ChangeEnable      ChangeKind = "enable"
	ChangeDisable     ChangeKind = "disable"
	ChangePrimary     ChangeKind = "primary"
	ChangeResolution  ChangeKind = "resolution"
	ChangeRefresh     ChangeKind = "refresh"
	ChangeOrientation ChangeKind = "orientation"
	ChangePosition    ChangeKind = "position"
)

// Change is one planned change as data, so the GUI can word it in the
// user's language; String gives the English line of the CLI and the log.
// Only the fields of its kind are set.
type Change struct {
	Kind      ChangeKind `json:"kind"`
	MonitorID string     `json:"monitorId"`
	Monitor   string     `json:"monitor"`
	FromSize  *Size      `json:"fromSize,omitempty"`
	ToSize    *Size      `json:"toSize,omitempty"`
	// FromHz is nil when the current rate is unknown.
	FromHz          *float64     `json:"fromHz,omitempty"`
	ToHz            *float64     `json:"toHz,omitempty"`
	FromOrientation *Orientation `json:"fromOrientation,omitempty"`
	ToOrientation   *Orientation `json:"toOrientation,omitempty"`
	ToPosition      *Point       `json:"toPosition,omitempty"`
}

func (c Change) String() string {
	label := fmt.Sprintf("%s (%s)", c.Monitor, c.MonitorID)
	switch c.Kind {
	case ChangeEnable:
		return label + ": enable"
	case ChangeDisable:
		return label + ": disable"
	case ChangePrimary:
		return label + ": make primary"
	case ChangeResolution:
		return fmt.Sprintf("%s: resolution %dx%d -> %dx%d", label, c.FromSize.Width, c.FromSize.Height, c.ToSize.Width, c.ToSize.Height)
	case ChangeRefresh:
		from := "unknown"
		if c.FromHz != nil {
			from = fmt.Sprintf("%g Hz", *c.FromHz)
		}
		return fmt.Sprintf("%s: refresh %s -> %g Hz", label, from, *c.ToHz)
	case ChangeOrientation:
		return fmt.Sprintf("%s: orientation %d° -> %d°", label, *c.FromOrientation, *c.ToOrientation)
	case ChangePosition:
		return fmt.Sprintf("%s: position -> %d,%d", label, c.ToPosition.X, c.ToPosition.Y)
	}
	return fmt.Sprintf("%s: %s", label, c.Kind)
}

// Plan is a validated, complete target configuration.
type Plan struct {
	Targets []TargetState `json:"targets"` // every known monitor, enabled or not
	Items   []Change      `json:"items"`
	Changes []string      `json:"changes"` // Items in English, for the CLI and logs
}

// Enabled returns the targets that will be part of the desktop, primary first.
func (p Plan) Enabled() []TargetState {
	var out []TargetState
	for _, t := range p.Targets {
		if t.Enabled {
			out = append(out, t)
		}
	}
	slices.SortStableFunc(out, func(a, b TargetState) int {
		switch {
		case a.Primary == b.Primary:
			return 0
		case a.Primary:
			return -1
		default:
			return 1
		}
	})
	return out
}

func invalid(format string, args ...any) error {
	return fmt.Errorf("%w: %s", ErrInvalidChange, fmt.Sprintf(format, args...))
}

// PlanChange turns a desired topology into a complete, validated plan based on
// the snapshot (own rules only; the OS validation is separate).
func PlanChange(snap Snapshot, d DesiredTopology) (Plan, error) {
	targets := make([]TargetState, 0, len(snap.Monitors))
	index := map[string]int{}
	for _, m := range snap.Monitors {
		t := TargetState{ID: m.ID, Name: m.Name, Volatile: m.Volatile}
		if m.State == StateActive {
			if m.Bounds == nil || m.Resolution == nil || m.Orientation == nil {
				return Plan{}, invalid("active monitor %s is missing position, resolution or orientation; cannot plan safely", m.ID)
			}
			t.Enabled, t.WasEnabled, t.Primary = true, true, m.Primary
			t.Position = Point{m.Bounds.X, m.Bounds.Y}
			t.Resolution = *m.Resolution
			t.Orientation = *m.Orientation
			if m.Refresh != nil {
				r := *m.Refresh
				t.Refresh = &r
			}
		} else if m.NativeResolution != nil {
			t.Resolution = *m.NativeResolution
		}
		index[m.ID] = len(targets)
		targets = append(targets, t)
	}

	if len(d.Monitors) == 0 {
		return Plan{}, invalid("no monitor changes requested")
	}
	var items []Change
	touched := map[string]bool{}
	explicitPos := map[string]bool{}
	resized := map[string]Rect{} // id -> bounds before the change
	newPrimary := ""

	for _, c := range d.Monitors {
		m, err := FindIn(snap.Monitors, c.ID)
		if err != nil {
			return Plan{}, err
		}
		if m.Ambiguous {
			return Plan{}, invalid("monitor %s has an ambiguous identity; ScreenOps will not guess which physical monitor it is", m.ID)
		}
		if touched[m.ID] {
			return Plan{}, invalid("monitor %s is listed more than once", m.ID)
		}
		touched[m.ID] = true
		t := &targets[index[m.ID]]
		before := t.Bounds()
		oldRefresh := t.Refresh // for the summary; a resolution change clears t.Refresh
		label := fmt.Sprintf("%s (%s)", t.Name, t.ID)
		add := func(c Change) {
			c.MonitorID, c.Monitor = t.ID, t.Name
			items = append(items, c)
		}

		if c.Enabled != nil && *c.Enabled != t.Enabled {
			t.Enabled = *c.Enabled
			if t.Enabled {
				if t.Resolution.Width == 0 && c.Resolution == nil {
					return Plan{}, invalid("%s: native resolution unknown; pass a resolution to enable it", label)
				}
				add(Change{Kind: ChangeEnable})
			} else {
				add(Change{Kind: ChangeDisable})
			}
		}
		if c.Primary {
			if !t.Enabled {
				return Plan{}, invalid("%s: a disabled monitor cannot be primary", label)
			}
			if newPrimary != "" {
				return Plan{}, invalid("more than one monitor requested as primary")
			}
			newPrimary = m.ID
			if !t.Primary {
				add(Change{Kind: ChangePrimary})
			}
		}
		if c.Resolution != nil && *c.Resolution != t.Resolution {
			if t.WasEnabled && len(m.AvailableModes) > 0 && !hasResolution(m.AvailableModes, *c.Resolution) {
				return Plan{}, invalid("%s: %dx%d is not in the monitor's mode list", label, c.Resolution.Width, c.Resolution.Height)
			}
			from, to := t.Resolution, *c.Resolution
			add(Change{Kind: ChangeResolution, FromSize: &from, ToSize: &to})
			t.Resolution = *c.Resolution
			t.Refresh = nil // the old rate may not exist at the new size; set below if requested
			t.ModeChanged = true
		}
		if c.RefreshHz != nil {
			hz := *c.RefreshHz
			if hz <= 0 || hz > 1000 {
				return Plan{}, invalid("%s: refresh rate %g Hz is out of range", label, hz)
			}
			if len(m.AvailableModes) > 0 && !hasRefresh(m.AvailableModes, t.Resolution, hz) {
				return Plan{}, invalid("%s: %g Hz is not available at %dx%d", label, hz, t.Resolution.Width, t.Resolution.Height)
			}
			if t.Refresh == nil || math.Abs(t.Refresh.Hz()-hz) >= 0.5 {
				r := Rational{Numerator: uint32(math.Round(hz * 1000)), Denominator: 1000}
				ch := Change{Kind: ChangeRefresh, ToHz: &hz}
				if oldRefresh != nil && oldRefresh.Denominator != 0 {
					from := oldRefresh.Hz()
					ch.FromHz = &from
				}
				add(ch)
				t.Refresh = &r
				t.ModeChanged = true
			}
		}
		if c.Orientation != nil && *c.Orientation != t.Orientation {
			switch *c.Orientation {
			case 0, 90, 180, 270:
			default:
				return Plan{}, invalid("%s: orientation must be 0, 90, 180 or 270", label)
			}
			from, to := t.Orientation, *c.Orientation
			add(Change{Kind: ChangeOrientation, FromOrientation: &from, ToOrientation: &to})
			t.Orientation = *c.Orientation
			t.ModeChanged = true
		}
		if c.Position != nil {
			if *c.Position != t.Position || !t.WasEnabled {
				to := *c.Position
				add(Change{Kind: ChangePosition, ToPosition: &to})
			}
			t.Position = *c.Position
			explicitPos[m.ID] = true
		}
		if b := t.Bounds(); t.WasEnabled && t.Enabled && !explicitPos[m.ID] && (b.Width != before.Width || b.Height != before.Height) {
			resized[m.ID] = before
		}
	}

	// Primary: exactly one enabled primary.
	if newPrimary != "" {
		for i := range targets {
			targets[i].Primary = targets[i].ID == newPrimary
		}
	}
	enabled := 0
	for i := range targets {
		t := &targets[i]
		if !t.Enabled {
			if t.Primary {
				return Plan{}, invalid("%s is the primary monitor; make another monitor primary before disabling it", t.Name)
			}
			continue
		}
		enabled++
	}
	if enabled == 0 {
		return Plan{}, invalid("at least one monitor must stay enabled")
	}

	// Keep shared edges when a monitor changes size.
	for id, old := range resized {
		t := &targets[index[id]]
		b := t.Bounds()
		var others []Rect
		for _, o := range targets {
			if o.Enabled && o.ID != id {
				others = append(others, o.Bounds())
			}
		}
		t.Position = resizeAnchored(old, others, b.Width, b.Height)
	}

	// Place newly enabled monitors without an explicit position.
	var placed []Rect
	for _, t := range targets {
		if t.Enabled && (t.WasEnabled || explicitPos[t.ID]) {
			placed = append(placed, t.Bounds())
		}
	}
	for i := range targets {
		t := &targets[i]
		if !t.Enabled || t.WasEnabled || explicitPos[t.ID] {
			continue
		}
		b := t.Bounds()
		p, ok := placeAdjacent(placed, b.Width, b.Height)
		if !ok {
			return Plan{}, invalid("%s: no free position next to the other monitors; pass a position", t.Name)
		}
		t.Position = p
		placed = append(placed, t.Bounds())
	}

	// Normalize: primary at (0,0).
	var origin Point
	primaries := 0
	for _, t := range targets {
		if t.Enabled && t.Primary {
			origin = t.Position
			primaries++
		}
	}
	if primaries != 1 {
		return Plan{}, invalid("exactly one enabled primary monitor is required, found %d", primaries)
	}
	for i := range targets {
		if targets[i].Enabled {
			targets[i].Position.X -= origin.X
			targets[i].Position.Y -= origin.Y
		}
	}

	// No overlaps, no gaps.
	var rects []Rect
	var names []string
	for _, t := range targets {
		if t.Enabled {
			rects = append(rects, t.Bounds())
			names = append(names, t.Name)
		}
	}
	if err := CheckLayout(rects, names); err != nil {
		return Plan{}, fmt.Errorf("%w; pass explicit positions", err)
	}

	if len(items) == 0 {
		return Plan{}, invalid("nothing to change: the requested state is already active")
	}
	changes := make([]string, len(items))
	for i, c := range items {
		changes[i] = c.String()
	}
	return Plan{Targets: targets, Items: items, Changes: changes}, nil
}

// CheckLayout reports whether desktop rectangles form a valid Windows layout:
// no two overlap and all share edges into one connected group. names labels
// the rectangles in the error (same order).
func CheckLayout(rects []Rect, names []string) error {
	for i := range rects {
		for j := i + 1; j < len(rects); j++ {
			if overlaps(rects[i], rects[j]) {
				return invalid("%s and %s would overlap", names[i], names[j])
			}
		}
	}
	if !connected(rects) {
		return invalid("the monitors would not form one connected desktop (gap between them)")
	}
	return nil
}

// Verify compares the state read back after applying with the plan. It returns one line per mismatch.
func Verify(p Plan, snap Snapshot) []string {
	byID := map[string]Monitor{}
	for _, m := range snap.Monitors {
		byID[m.ID] = m
	}
	var out []string
	for _, t := range p.Targets {
		m, ok := byID[t.ID]
		if !ok {
			if t.Enabled {
				out = append(out, fmt.Sprintf("%s: not reported after apply", t.Name))
			}
			continue
		}
		active := m.State == StateActive
		if active != t.Enabled {
			out = append(out, fmt.Sprintf("%s: expected enabled=%v, got state %s", t.Name, t.Enabled, m.State))
			continue
		}
		if !t.Enabled {
			continue
		}
		if m.Primary != t.Primary {
			out = append(out, fmt.Sprintf("%s: expected primary=%v", t.Name, t.Primary))
		}
		if m.Bounds == nil || (Point{m.Bounds.X, m.Bounds.Y}) != t.Position {
			out = append(out, fmt.Sprintf("%s: expected position %d,%d, got %s", t.Name, t.Position.X, t.Position.Y, rectLabel(m.Bounds)))
		}
		if m.Resolution == nil || *m.Resolution != t.Resolution {
			out = append(out, fmt.Sprintf("%s: expected resolution %dx%d", t.Name, t.Resolution.Width, t.Resolution.Height))
		}
		if m.Orientation == nil || *m.Orientation != t.Orientation {
			out = append(out, fmt.Sprintf("%s: expected orientation %d°", t.Name, t.Orientation))
		}
		if t.ModeChanged && t.Refresh != nil && (m.Refresh == nil || math.Abs(m.Refresh.Hz()-t.Refresh.Hz()) >= 0.5) {
			out = append(out, fmt.Sprintf("%s: expected refresh %s, got %s", t.Name, refreshLabel(t.Refresh), refreshLabel(m.Refresh)))
		}
	}
	return out
}

func hasResolution(modes []Mode, s Size) bool {
	for _, m := range modes {
		if m.Width == s.Width && m.Height == s.Height {
			return true
		}
	}
	return false
}

// hasRefresh accepts integer mode rates within 0.5 Hz (EnumDisplaySettings
// reports 144 for a 143.98 Hz timing).
func hasRefresh(modes []Mode, s Size, hz float64) bool {
	for _, m := range modes {
		if m.Width == s.Width && m.Height == s.Height && math.Abs(float64(m.RefreshHz)-hz) < 0.5 {
			return true
		}
	}
	return false
}

func refreshLabel(r *Rational) string {
	if r == nil {
		return "unknown"
	}
	return r.String()
}

func rectLabel(r *Rect) string {
	if r == nil {
		return "no position"
	}
	return fmt.Sprintf("%d,%d", r.X, r.Y)
}

// Summary joins the plan's changes for logs and prompts.
func (p Plan) Summary() string { return strings.Join(p.Changes, "; ") }

// SupportsMode reports whether modes (unrotated, as listed for the monitor)
// contain the resolution, and the refresh rate at that resolution within
// 0.5 Hz. An empty list means "unknown" and is reported as supported; the
// platform still validates before applying.
func SupportsMode(modes []Mode, s Size, hz float64) (resolution, refresh bool) {
	if len(modes) == 0 {
		return true, true
	}
	return hasResolution(modes, s), hz <= 0 || hasRefresh(modes, s, hz)
}
