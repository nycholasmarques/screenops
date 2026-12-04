// Package display holds the platform-independent domain model for monitors and
// display topology, plus the business rules that operate on it (identity,
// lookup, ordering). It never calls operating-system APIs; a Provider does.
package display

import (
	"fmt"
	"math"
	"time"
)

// SchemaVersion of the JSON produced by Snapshot/Monitor (CLI `--json`, GUI bindings).
// Bump on breaking changes and document in docs/architecture.md.
const SchemaVersion = 1

// State is what Windows reports about a monitor right now.
type State string

const (
	// StateActive: connected and part of the desktop.
	StateActive State = "active"
	// StateDetectedDisabled: connected (target available) but not part of the desktop.
	StateDetectedDisabled State = "detected-disabled"
)

// IdentityStrength tells how much a monitor ID can be trusted across changes.
type IdentityStrength string

const (
	// IdentityStrong: derived from EDID manufacturer + product + a plausible serial.
	IdentityStrong IdentityStrength = "strong"
	// IdentityWeak: no usable serial; bound to the device instance (port). Changes if
	// the monitor moves to another connector.
	IdentityWeak IdentityStrength = "weak"
)

// Orientation in degrees clockwise: 0, 90, 180 or 270.
type Orientation int

// Portrait reports whether the orientation swaps width and height.
func (o Orientation) Portrait() bool { return o == 90 || o == 270 }

// Rational is a refresh rate expressed exactly, as Windows does (e.g. 59940/1000).
type Rational struct {
	Numerator   uint32 `json:"numerator"`
	Denominator uint32 `json:"denominator"`
}

// Hz returns the rate rounded to 3 decimals, or 0 if the denominator is 0.
func (r Rational) Hz() float64 {
	if r.Denominator == 0 {
		return 0
	}
	return math.Round(float64(r.Numerator)/float64(r.Denominator)*1000) / 1000
}

func (r Rational) String() string {
	if r.Denominator == 0 {
		return "unknown"
	}
	return fmt.Sprintf("%g Hz", r.Hz())
}

// Rect is a rectangle in virtual-desktop physical pixels.
type Rect struct {
	X      int `json:"x"`
	Y      int `json:"y"`
	Width  int `json:"width"`
	Height int `json:"height"`
}

// Size in pixels.
type Size struct {
	Width  int `json:"width"`
	Height int `json:"height"`
}

// Mode is a display mode reported by the driver, always in the unrotated
// (native-orientation) size, matching Monitor.Resolution and Windows Settings.
type Mode struct {
	Width        int `json:"width"`
	Height       int `json:"height"`
	RefreshHz    int `json:"refreshHz"`
	BitsPerPixel int `json:"bitsPerPixel"`
}

// Identity is the raw fingerprint used to derive a stable monitor ID.
type Identity struct {
	ManufacturerID    string `json:"manufacturerId,omitempty"` // PNP ID, e.g. "AUS"
	ProductCode       string `json:"productCode,omitempty"`    // 4 hex digits, e.g. "27AF"
	SerialNumber      uint32 `json:"serialNumber,omitempty"`
	SerialString      string `json:"serialString,omitempty"`
	EDIDName          string `json:"edidName,omitempty"`
	ManufactureYear   int    `json:"manufactureYear,omitempty"`
	DevicePath        string `json:"devicePath,omitempty"`
	DeviceInstance    string `json:"deviceInstance,omitempty"`
	ConnectorInstance uint32 `json:"connectorInstance"`
	AdapterDevicePath string `json:"adapterDevicePath,omitempty"`
	EDIDAvailable     bool   `json:"edidAvailable"`
}

// Volatile identifiers are only valid for the topology they were read from.
// Never persist them as identity (they change across boots and topology changes).
type Volatile struct {
	AdapterLUID string `json:"adapterLuid"`
	SourceID    uint32 `json:"sourceId"`
	TargetID    uint32 `json:"targetId"`
}

// FieldIssue explains why a field has no value.
type FieldIssue struct {
	Field  string `json:"field"`
	Reason string `json:"reason"`
}

// Monitor is one physical display target as currently reported by Windows.
type Monitor struct {
	ID        string           `json:"id"`
	Strength  IdentityStrength `json:"identityStrength"`
	Ambiguous bool             `json:"ambiguous"`

	Name       string `json:"name"`       // friendly name (EDID name or driver name)
	Connection string `json:"connection"` // HDMI, DisplayPort, ...
	State      State  `json:"state"`
	Primary    bool   `json:"primary"`

	// Present only when State == StateActive.
	Bounds        *Rect        `json:"bounds,omitempty"`     // desktop position + size (after rotation)
	WorkArea      *Rect        `json:"workArea,omitempty"`   // bounds minus taskbar etc.
	Resolution    *Size        `json:"resolution,omitempty"` // display mode, unrotated (as in Windows Settings)
	Refresh       *Rational    `json:"refresh,omitempty"`
	RefreshHz     float64      `json:"refreshHz,omitempty"`
	Orientation   *Orientation `json:"orientation,omitempty"`
	GDIDeviceName string       `json:"gdiDeviceName,omitempty"` // \\.\DISPLAYn — volatile

	NativeResolution *Size   `json:"nativeResolution,omitempty"`
	DiagonalInches   float64 `json:"diagonalInches,omitempty"`
	AvailableModes   []Mode  `json:"availableModes,omitempty"`

	Identity    Identity     `json:"identity"`
	Volatile    Volatile     `json:"volatile"`
	Unavailable []FieldIssue `json:"unavailable,omitempty"`
}

// Note records a missing field and its reason.
func (m *Monitor) Note(field, reason string) {
	m.Unavailable = append(m.Unavailable, FieldIssue{Field: field, Reason: reason})
}

// Snapshot is the set of monitors read at one point in time.
type Snapshot struct {
	SchemaVersion int       `json:"schemaVersion"`
	CapturedAt    time.Time `json:"capturedAt"`
	Monitors      []Monitor `json:"monitors"`
	Warnings      []string  `json:"warnings,omitempty"`
}
