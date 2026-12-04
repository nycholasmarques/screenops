// Package profiles implements display profiles: the model, local
// JSON storage and the registry of known monitors. It is
// OS-neutral.
package profiles

import (
	"crypto/rand"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/nycholasmarques/screenops/internal/display"
)

// SchemaVersion of profile files. Bump it with a migration in migrate.go on
// any breaking change; it is independent from the app version.
const SchemaVersion = 1

// UnlistedPolicy says what happens to present monitors the profile does not list.
type UnlistedPolicy string

const (
	// UnlistedPreserve leaves them as they are (default).
	UnlistedPreserve UnlistedPolicy = "preserve"
	// UnlistedDisable detaches them from the desktop.
	UnlistedDisable UnlistedPolicy = "disable"
)

// MonitorRef is the stored fingerprint of a monitor. Profiles keep
// it inline so they stay meaningful when exported or when the monitor is
// absent. Volatile identifiers (LUID, source/target IDs) are never stored.
type MonitorRef struct {
	ID               string                   `json:"id"`
	Strength         display.IdentityStrength `json:"identityStrength"`
	Name             string                   `json:"name,omitempty"`
	NativeResolution *display.Size            `json:"nativeResolution,omitempty"`
	Identity         display.Identity         `json:"identity"`
}

// RefOf builds the fingerprint of a present monitor.
func RefOf(m display.Monitor) MonitorRef {
	return MonitorRef{ID: m.ID, Strength: m.Strength, Name: m.Name, NativeResolution: m.NativeResolution, Identity: m.Identity}
}

// Mode is a display mode: unrotated resolution and exact refresh rate.
type Mode struct {
	Width   int              `json:"width"`
	Height  int              `json:"height"`
	Refresh display.Rational `json:"refresh"`
}

// Display is one monitor's desired state in a profile. Mode, orientation and
// position are only meaningful when Enabled.
type Display struct {
	Monitor     MonitorRef           `json:"monitor"`
	Label       string               `json:"label,omitempty"` // nickname at the time the profile was saved
	Enabled     bool                 `json:"enabled"`
	Primary     bool                 `json:"primary,omitempty"`
	Mode        *Mode                `json:"mode,omitempty"`
	Orientation *display.Orientation `json:"orientation,omitempty"`
	// Position is absolute, with the primary at (0,0).
	Position *display.Point `json:"position,omitempty"`
	// InputSource is the MCCS input (VCP 0x60 value) to switch the monitor
	// to over DDC/CI when the profile is applied; nil leaves the input alone
	// (experimental). Optional: schema 1 is unchanged.
	InputSource *uint8 `json:"inputSource,omitempty"`
}

// Profile is a saved display configuration.
type Profile struct {
	SchemaVersion  int            `json:"schemaVersion"`
	ID             string         `json:"id"`
	Name           string         `json:"name"`
	Description    string         `json:"description,omitempty"`
	CreatedAt      time.Time      `json:"createdAt"`
	UpdatedAt      time.Time      `json:"updatedAt"`
	UnlistedPolicy UnlistedPolicy `json:"unlistedPolicy"`
	Displays       []Display      `json:"displays"`
}

// ErrInvalidProfile wraps every validation failure.
var ErrInvalidProfile = errors.New("invalid profile")

func invalid(format string, a ...any) error {
	return fmt.Errorf("%w: %s", ErrInvalidProfile, fmt.Sprintf(format, a...))
}

// Validate checks the profile on its own (no hardware involved).
func (p *Profile) Validate() error {
	if strings.TrimSpace(p.Name) == "" {
		return invalid("name is empty")
	}
	if !validID(p.ID) {
		return invalid("id %q is not a UUID", p.ID)
	}
	switch p.UnlistedPolicy {
	case UnlistedPreserve, UnlistedDisable:
	default:
		return invalid("unlistedPolicy must be %q or %q", UnlistedPreserve, UnlistedDisable)
	}
	if len(p.Displays) == 0 {
		return invalid("no displays")
	}
	seen := map[string]bool{}
	primaries, enabled := 0, 0
	for _, d := range p.Displays {
		if d.Monitor.ID == "" {
			return invalid("a display has no monitor id")
		}
		if seen[d.Monitor.ID] {
			return invalid("monitor %s is listed more than once", d.Monitor.ID)
		}
		seen[d.Monitor.ID] = true
		if !d.Enabled {
			if d.Primary {
				return invalid("monitor %s is disabled and primary", d.Monitor.ID)
			}
			continue
		}
		enabled++
		if d.Primary {
			primaries++
		}
		if d.Mode != nil && (d.Mode.Width <= 0 || d.Mode.Height <= 0) {
			return invalid("monitor %s has an invalid mode", d.Monitor.ID)
		}
		if o := d.Orientation; o != nil && *o != 0 && *o != 90 && *o != 180 && *o != 270 {
			return invalid("monitor %s: orientation must be 0, 90, 180 or 270", d.Monitor.ID)
		}
	}
	if enabled == 0 {
		return invalid("no enabled display")
	}
	if primaries != 1 {
		return invalid("exactly one enabled display must be primary (found %d)", primaries)
	}
	return nil
}

// FromSnapshot captures the active and detected-disabled monitors of snap as
// a new profile (`profile create --from-current`). Positions are normalized
// so the primary is at (0,0). Ambiguous monitors are refused: a profile must
// not store an identity that cannot tell two monitors apart.
func FromSnapshot(snap display.Snapshot, name string, labels map[string]string, now time.Time) (Profile, error) {
	p, err := capture(snap, nil, name, labels, now)
	if err != nil {
		return Profile{}, err
	}
	return p, p.Validate()
}

// FromMonitors captures only the monitors in ids, without validating the
// result: it is the base of a layout that WithLayout then completes and
// validates (new profile from a template). Monitors left out are
// not part of the profile, so its unlisted policy applies to them.
func FromMonitors(snap display.Snapshot, ids []string, name string, labels map[string]string, now time.Time) (Profile, error) {
	keep := map[string]bool{}
	for _, id := range ids {
		keep[id] = true
	}
	p, err := capture(snap, keep, name, labels, now)
	if err != nil {
		return Profile{}, err
	}
	if len(p.Displays) != len(keep) {
		return Profile{}, invalid("%d of the chosen monitors are not connected", len(keep)-len(p.Displays))
	}
	return p, nil
}

// capture builds the displays of snap (all connected ones, or those in keep).
func capture(snap display.Snapshot, keep map[string]bool, name string, labels map[string]string, now time.Time) (Profile, error) {
	p := Profile{SchemaVersion: SchemaVersion, ID: NewID(), Name: strings.TrimSpace(name), CreatedAt: now.UTC(), UpdatedAt: now.UTC(), UnlistedPolicy: UnlistedPreserve}
	var origin display.Point
	for _, m := range snap.Monitors {
		if m.Primary && m.Bounds != nil {
			origin = display.Point{X: m.Bounds.X, Y: m.Bounds.Y}
		}
	}
	for _, m := range snap.Monitors {
		if m.State != display.StateActive && m.State != display.StateDetectedDisabled {
			continue
		}
		if keep != nil && !keep[m.ID] {
			continue
		}
		if m.Ambiguous {
			return Profile{}, invalid("monitor %s (%s) cannot be told apart from an identical one; a profile cannot refer to it safely", m.ID, m.Name)
		}
		d := Display{Monitor: RefOf(m), Label: labels[m.ID], Enabled: m.State == display.StateActive, Primary: m.Primary}
		if d.Enabled {
			if m.Resolution == nil || m.Refresh == nil || m.Orientation == nil || m.Bounds == nil {
				return Profile{}, fmt.Errorf("monitor %s (%s) is active but its mode, orientation or position is unknown; cannot save it", m.ID, m.Name)
			}
			o := *m.Orientation
			d.Mode = &Mode{Width: m.Resolution.Width, Height: m.Resolution.Height, Refresh: *m.Refresh}
			d.Orientation = &o
			d.Position = &display.Point{X: m.Bounds.X - origin.X, Y: m.Bounds.Y - origin.Y}
		}
		p.Displays = append(p.Displays, d)
	}
	return p, nil
}

// NewID returns a random (version 4) UUID.
func NewID() string {
	var b [16]byte
	// Since Go 1.24 crypto/rand.Read never returns an error (it aborts the
	// program if the OS source fails), so the error is not checked.
	_, _ = rand.Read(b[:])
	b[6] = b[6]&0x0f | 0x40
	b[8] = b[8]&0x3f | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}

func validID(s string) bool {
	if len(s) != 36 {
		return false
	}
	for i, c := range s {
		switch i {
		case 8, 13, 18, 23:
			if c != '-' {
				return false
			}
		default:
			if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'f') {
				return false
			}
		}
	}
	return true
}
