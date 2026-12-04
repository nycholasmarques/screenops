// Package ddc holds the OS-neutral part of the DDC/CI input-source work
// : what a read of the monitors returns, and parsing the MCCS
// capabilities string. The I²C calls live in internal/platform/<os>.
//
// Only VCP code 0x60 (Input Source) is in scope; no other code is read or
// written.
package ddc

import (
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"
)

// VCPInputSource is MCCS VCP code 0x60, Input Source Select.
const VCPInputSource = 0x60

// Reading is what one physical monitor answered over DDC/CI. Errors are kept
// per call: a monitor may return its capabilities but not its input, or the
// reverse.
type Reading struct {
	// GDIDeviceName is the HMONITOR's device (\\.\DISPLAYn) — volatile, used
	// only to match the reading with a monitor of the same snapshot.
	GDIDeviceName string `json:"gdiDeviceName"`
	// Description is the driver's physical-monitor description.
	Description string `json:"description"`

	Capabilities     string        `json:"capabilities,omitempty"`
	CapabilitiesErr  string        `json:"capabilitiesError,omitempty"`
	CapabilitiesTime time.Duration `json:"capabilitiesTime"`
	// CapabilitiesAttempts: reads made (a failed read is retried).
	CapabilitiesAttempts int `json:"capabilitiesAttempts"`

	// Input is the raw current value of VCP 0x60; InputMax is reported by the
	// monitor but undefined for this non-continuous code.
	Input     *uint32       `json:"input,omitempty"`
	InputMax  uint32        `json:"inputMax,omitempty"`
	InputErr  string        `json:"inputError,omitempty"`
	InputTime time.Duration `json:"inputTime"`
}

// Capabilities is the part of the MCCS capabilities string ScreenOps uses.
type Capabilities struct {
	Model   string `json:"model,omitempty"`
	MCCSVer string `json:"mccsVersion,omitempty"`
	// HasInputSource: the monitor lists VCP 0x60.
	HasInputSource bool `json:"hasInputSource"`
	// InputValues are the values the monitor declares for 0x60, in its order.
	// Nil when it lists 0x60 without values.
	InputValues []uint8 `json:"inputValues,omitempty"`
}

// ErrMalformed: the capabilities string does not have the MCCS shape.
var ErrMalformed = errors.New("malformed capabilities string")

// ParseCapabilities reads the model, MCCS version and the VCP 0x60 values
// from an MCCS capabilities string such as
//
//	(prot(monitor)type(LCD)model(VG27A)cmds(01 02 03 07 0C E3 F3)vcp(02 04 10 60(0F 11 12) D6(01 04))mccs_ver(2.2))
//
// (VESA MCCS 2.2a, capabilities string). Hex codes may come without
// spaces between them ("vcp(021060(0F11))"), which several firmwares send.
func ParseCapabilities(s string) (Capabilities, error) {
	var c Capabilities
	s = strings.TrimSpace(s)
	if !strings.HasPrefix(s, "(") {
		return c, fmt.Errorf("%w: does not start with '('", ErrMalformed)
	}
	fields, err := topLevel(s[1:])
	if err != nil {
		return c, err
	}
	c.Model = strings.TrimSpace(fields["model"])
	c.MCCSVer = strings.TrimSpace(fields["mccs_ver"])
	vcp, ok := fields["vcp"]
	if !ok {
		return c, nil
	}
	codes, err := parseVCP(vcp)
	if err != nil {
		return c, err
	}
	if v, ok := codes[VCPInputSource]; ok {
		c.HasInputSource = true
		c.InputValues = v
	}
	return c, nil
}

// topLevel splits "name(content)name(content)…)" into a map. Nested
// parentheses stay inside the content. The closing ')' of the whole string
// ends it; text after it is ignored.
func topLevel(s string) (map[string]string, error) {
	out := map[string]string{}
	i := 0
	for i < len(s) {
		if s[i] == ')' {
			return out, nil
		}
		if s[i] == ' ' {
			i++
			continue
		}
		open := strings.IndexByte(s[i:], '(')
		if open < 0 {
			return nil, fmt.Errorf("%w: %q has no value", ErrMalformed, s[i:])
		}
		name := strings.TrimSpace(s[i : i+open])
		depth, j := 0, i+open
		for ; j < len(s); j++ {
			if s[j] == '(' {
				depth++
			} else if s[j] == ')' {
				depth--
				if depth == 0 {
					break
				}
			}
		}
		if j == len(s) {
			return nil, fmt.Errorf("%w: unbalanced parentheses after %q", ErrMalformed, name)
		}
		if _, dup := out[name]; !dup {
			out[name] = s[i+open+1 : j]
		}
		i = j + 1
	}
	return nil, fmt.Errorf("%w: missing closing ')'", ErrMalformed)
}

// parseVCP reads "02 04 60(0F 11 12) D6(01 04)" into code → declared values
// (nil when a code has no value list).
func parseVCP(s string) (map[uint8][]uint8, error) {
	out := map[uint8][]uint8{}
	i := 0
	var last uint8
	haveLast := false
	for i < len(s) {
		switch ch := s[i]; {
		case ch == ' ':
			i++
		case ch == '(':
			if !haveLast {
				return nil, fmt.Errorf("%w: value list without a VCP code", ErrMalformed)
			}
			end, vals, err := parseValues(s, i+1)
			if err != nil {
				return nil, err
			}
			out[last] = vals
			i = end + 1
		default:
			b, err := hexByte(s, i)
			if err != nil {
				return nil, err
			}
			last, haveLast = b, true
			if _, ok := out[b]; !ok {
				out[b] = nil
			}
			i += 2
		}
	}
	return out, nil
}

// parseValues reads hex bytes from s[i:] up to the matching ')' and returns
// its index. Nested lists (vendor extensions) are skipped.
func parseValues(s string, i int) (int, []uint8, error) {
	vals := []uint8{}
	for i < len(s) {
		switch s[i] {
		case ' ':
			i++
		case ')':
			return i, vals, nil
		case '(':
			depth := 1
			for i++; i < len(s) && depth > 0; i++ {
				if s[i] == '(' {
					depth++
				} else if s[i] == ')' {
					depth--
				}
			}
		default:
			b, err := hexByte(s, i)
			if err != nil {
				return 0, nil, err
			}
			vals = append(vals, b)
			i += 2
		}
	}
	return 0, nil, fmt.Errorf("%w: value list not closed", ErrMalformed)
}

func hexByte(s string, i int) (uint8, error) {
	if i+2 > len(s) {
		return 0, fmt.Errorf("%w: truncated hex code at %q", ErrMalformed, s[i:])
	}
	v, err := strconv.ParseUint(s[i:i+2], 16, 8)
	if err != nil {
		return 0, fmt.Errorf("%w: %q is not a hex code", ErrMalformed, s[i:i+2])
	}
	return uint8(v), nil
}

// mccsInputNames are the VCP 0x60 values of VESA MCCS 2.2a (VCP code 0x60,
// "Input Source Select"). Firmwares do not always follow them, so they are
// only a hint until the user confirms which port a value selects.
var mccsInputNames = map[uint8]string{
	0x01: "VGA-1", 0x02: "VGA-2", 0x03: "DVI-1", 0x04: "DVI-2",
	0x05: "Composite-1", 0x06: "Composite-2", 0x07: "S-Video-1", 0x08: "S-Video-2",
	0x09: "Tuner-1", 0x0A: "Tuner-2", 0x0B: "Tuner-3",
	0x0C: "Component-1", 0x0D: "Component-2", 0x0E: "Component-3",
	0x0F: "DisplayPort-1", 0x10: "DisplayPort-2", 0x11: "HDMI-1", 0x12: "HDMI-2",
}

// MCCSInputName is the standard name of a 0x60 value, or "" if the standard
// has none. Unconfirmed: see mccsInputNames.
func MCCSInputName(v uint8) string { return mccsInputNames[v] }

// Reasons an input switch is refused before anything is sent.
var (
	ErrNoInputSource = errors.New("the monitor does not list VCP 0x60 (input source) in its capabilities")
	ErrNoInputValues = errors.New("the monitor lists VCP 0x60 without values; ScreenOps does not guess them")
	ErrUndeclared    = errors.New("the monitor does not declare this input value")
)

// ValidateInput checks that v is one of the 0x60 values the monitor declares
// in its capabilities (never presume values).
func ValidateInput(c Capabilities, v uint8) error {
	switch {
	case !c.HasInputSource:
		return ErrNoInputSource
	case len(c.InputValues) == 0:
		return ErrNoInputValues
	case !slices.Contains(c.InputValues, v):
		return fmt.Errorf("%w: 0x%02X (declared: % X)", ErrUndeclared, v, c.InputValues)
	}
	return nil
}

// CheckInput is ValidateInput with an experimental escape hatch: with
// allowUndeclared, a value the monitor does
// not declare is accepted (undeclared reports it), for firmwares that switch
// with other values than they list. A monitor that does not list 0x60
// at all is still refused.
func CheckInput(c Capabilities, v uint8, allowUndeclared bool) (undeclared bool, err error) {
	err = ValidateInput(c, v)
	if err != nil && allowUndeclared && !errors.Is(err, ErrNoInputSource) {
		return true, nil
	}
	return false, err
}

// Switch is the outcome of one input switch: what was read before, and what
// the monitor answers afterwards. A monitor switched to another device may
// stop answering the PC: AfterErr is then expected, not a failure of the
// switch itself.
type Switch struct {
	GDIDeviceName string        `json:"gdiDeviceName"`
	Before        uint32        `json:"before"`
	Target        uint8         `json:"target"`
	SetTime       time.Duration `json:"setTime"`
	After         *uint32       `json:"after,omitempty"`
	AfterErr      string        `json:"afterError,omitempty"`
	AfterTime     time.Duration `json:"afterTime"` // from the set to the last read
}
