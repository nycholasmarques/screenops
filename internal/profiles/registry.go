package profiles

import (
	"errors"
	"fmt"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/nycholasmarques/screenops/internal/display"
	"github.com/nycholasmarques/screenops/internal/jsonfile"
)

// RegistrySchemaVersion versions monitors.json.
const RegistrySchemaVersion = 1

// KnownMonitor is a monitor ScreenOps has seen.
type KnownMonitor struct {
	Ref       MonitorRef `json:"monitor"`
	Nickname  string     `json:"nickname,omitempty"`
	FirstSeen time.Time  `json:"firstSeen"`
	LastSeen  time.Time  `json:"lastSeen"`
	// Inputs are the names the user gave to the monitor's input-source
	// values (DDC/CI VCP 0x60). InputsUnsupported hides
	// input switching for a monitor that did not switch when tested.
	// Both are optional additions to schema 1: an older build
	// reads the file and drops them when it rewrites it.
	Inputs            []InputName `json:"inputs,omitempty"`
	InputsUnsupported bool        `json:"inputsUnsupported,omitempty"`
}

// InputName is the user's name for one input-source value ("Console").
type InputName struct {
	Value uint8  `json:"value"`
	Name  string `json:"name"`
}

// MaxInputNameLen bounds an input name (characters).
const MaxInputNameLen = 40

// SetInputName names an input of the monitor with exact id ("" removes the
// name). Names are unique per monitor, case-insensitively.
func (r *Registry) SetInputName(id string, value uint8, name string) error {
	k := r.find(id)
	if k == nil {
		return fmt.Errorf("%w: %q", display.ErrNotFound, id)
	}
	name = strings.TrimSpace(name)
	if len([]rune(name)) > MaxInputNameLen {
		return fmt.Errorf("%w: input name longer than %d characters", ErrInvalidProfile, MaxInputNameLen)
	}
	out := k.Inputs[:0:0]
	for _, in := range k.Inputs {
		if in.Value == value {
			continue
		}
		if name != "" && strings.EqualFold(in.Name, name) {
			return fmt.Errorf("%w: another input of this monitor is already called %q", ErrInvalidProfile, in.Name)
		}
		out = append(out, in)
	}
	if name != "" {
		out = append(out, InputName{Value: value, Name: name})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Value < out[j].Value })
	k.Inputs = out
	return nil
}

// SetInputsUnsupported marks or unmarks the monitor with exact id.
func (r *Registry) SetInputsUnsupported(id string, unsupported bool) error {
	k := r.find(id)
	if k == nil {
		return fmt.Errorf("%w: %q", display.ErrNotFound, id)
	}
	k.InputsUnsupported = unsupported
	return nil
}

// Known returns a copy of the monitor with exact id, if seen.
func (r *Registry) Known(id string) (KnownMonitor, bool) {
	if k := r.find(id); k != nil {
		return *k, true
	}
	return KnownMonitor{}, false
}

// Registry is the content of monitors.json.
type Registry struct {
	SchemaVersion int            `json:"schemaVersion"`
	Monitors      []KnownMonitor `json:"monitors"`
}

func (s Store) registryPath() string { return filepath.Join(s.Dir, "monitors.json") }

// LoadRegistry reads monitors.json; a missing file is an empty registry.
func (s Store) LoadRegistry() (Registry, error) {
	var r Registry
	err := jsonfile.Read(s.registryPath(), &r)
	if errors.Is(err, jsonfile.ErrNotExist) {
		return Registry{SchemaVersion: RegistrySchemaVersion}, nil
	}
	if err != nil {
		return Registry{}, err
	}
	if r.SchemaVersion != RegistrySchemaVersion {
		return Registry{}, fmt.Errorf("%s has schema version %d, this build understands %d", s.registryPath(), r.SchemaVersion, RegistrySchemaVersion)
	}
	return r, nil
}

// SaveRegistry writes monitors.json (sorted by id for clean diffs).
func (s Store) SaveRegistry(r Registry) error {
	r.SchemaVersion = RegistrySchemaVersion
	sort.Slice(r.Monitors, func(i, j int) bool { return r.Monitors[i].Ref.ID < r.Monitors[j].Ref.ID })
	return jsonfile.Write(s.registryPath(), r)
}

// Observe records the connected monitors of snap: new ones are added, known
// ones get a fresh fingerprint and LastSeen. Unavailable and ambiguous
// monitors are skipped. It reports whether anything changed.
func (r *Registry) Observe(snap display.Snapshot, now time.Time) bool {
	now = now.UTC()
	changed := false
	for _, m := range snap.Monitors {
		if m.Ambiguous || (m.State != display.StateActive && m.State != display.StateDetectedDisabled) {
			continue
		}
		if k := r.find(m.ID); k != nil {
			k.Ref = RefOf(m)
			k.LastSeen = now
		} else {
			r.Monitors = append(r.Monitors, KnownMonitor{Ref: RefOf(m), FirstSeen: now, LastSeen: now})
		}
		changed = true
	}
	return changed
}

// Rename sets a monitor's nickname ("" clears it). The monitor is found by
// exact id, unique id prefix or nickname (case-insensitive).
func (r *Registry) Rename(query, nickname string) (*KnownMonitor, error) {
	k, err := r.Find(query)
	if err != nil {
		return nil, err
	}
	nickname = strings.TrimSpace(nickname)
	for i := range r.Monitors {
		o := &r.Monitors[i]
		if o != k && nickname != "" && strings.EqualFold(o.Nickname, nickname) {
			return nil, fmt.Errorf("monitor %s is already called %q", o.Ref.ID, o.Nickname)
		}
	}
	k.Nickname = nickname
	return k, nil
}

// Find resolves a known monitor by exact id, nickname or unique id prefix.
func (r *Registry) Find(query string) (*KnownMonitor, error) {
	q := strings.ToLower(strings.TrimSpace(query))
	var hits []*KnownMonitor
	for i := range r.Monitors {
		k := &r.Monitors[i]
		if strings.ToLower(k.Ref.ID) == q {
			return k, nil
		}
		if k.Nickname != "" && strings.ToLower(k.Nickname) == q {
			return k, nil
		}
		if strings.HasPrefix(strings.ToLower(k.Ref.ID), q) {
			hits = append(hits, k)
		}
	}
	switch {
	case q == "" || len(hits) == 0:
		return nil, fmt.Errorf("%w: %q", display.ErrNotFound, query)
	case len(hits) > 1:
		return nil, fmt.Errorf("%w: %q", display.ErrAmbiguousQuery, query)
	}
	return hits[0], nil
}

// Labels maps monitor id → nickname for monitors that have one.
func (r *Registry) Labels() map[string]string {
	out := map[string]string{}
	for _, k := range r.Monitors {
		if k.Nickname != "" {
			out[k.Ref.ID] = k.Nickname
		}
	}
	return out
}

func (r *Registry) find(id string) *KnownMonitor {
	for i := range r.Monitors {
		if r.Monitors[i].Ref.ID == id {
			return &r.Monitors[i]
		}
	}
	return nil
}
