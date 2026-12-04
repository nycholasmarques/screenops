package display

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
)

// Provider reads display information from the operating system.
// The Windows implementation lives in internal/platform/windows; tests use
// internal/display/displaytest. Providers fill everything except ID, Strength
// and Ambiguous, which are business rules applied by the Manager.
type Provider interface {
	Monitors(ctx context.Context) (Snapshot, error)
	Topology(ctx context.Context, allPaths bool) (RawTopology, error)
}

// Manager is the entry point used by the CLI and the GUI services.
type Manager struct {
	provider Provider
}

// NewManager returns a Manager backed by p.
func NewManager(p Provider) *Manager { return &Manager{provider: p} }

var (
	// ErrNotFound: no monitor matches the query.
	ErrNotFound = errors.New("monitor not found")
	// ErrAmbiguousQuery: the query matches more than one monitor.
	ErrAmbiguousQuery = errors.New("query matches more than one monitor")
)

// Snapshot returns the current monitors with stable IDs, ordered: active
// first, primary first, then left-to-right / top-to-bottom, then by name.
func (m *Manager) Snapshot(ctx context.Context) (Snapshot, error) {
	s, err := m.provider.Monitors(ctx)
	if err != nil {
		return Snapshot{}, err
	}
	s.SchemaVersion = SchemaVersion
	AssignIDs(s.Monitors)
	SortMonitors(s.Monitors)
	return s, nil
}

// Topology returns the raw CCD topology for diagnostics.
func (m *Manager) Topology(ctx context.Context, allPaths bool) (RawTopology, error) {
	t, err := m.provider.Topology(ctx, allPaths)
	if err != nil {
		return RawTopology{}, err
	}
	t.SchemaVersion = SchemaVersion
	return t, nil
}

// Find returns the monitor whose ID equals query or uniquely starts with it
// (case-insensitive).
func (m *Manager) Find(ctx context.Context, query string) (Monitor, error) {
	s, err := m.Snapshot(ctx)
	if err != nil {
		return Monitor{}, err
	}
	return FindIn(s.Monitors, query)
}

// FindIn is the lookup rule used by Find: exact ID, else unique ID prefix,
// else unique monitor-name prefix (case-insensitive, e.g. "ex" for
// "Example 27Q"). Several matches are an error, never a guess.
func FindIn(ms []Monitor, query string) (Monitor, error) {
	q := strings.ToUpper(strings.TrimSpace(query))
	if q == "" {
		return Monitor{}, fmt.Errorf("%w: empty query", ErrNotFound)
	}
	var matches []Monitor
	for _, mon := range ms {
		id := strings.ToUpper(mon.ID)
		if id == q {
			return mon, nil
		}
		if strings.HasPrefix(id, q) {
			matches = append(matches, mon)
		}
	}
	if len(matches) == 0 {
		for _, mon := range ms {
			if mon.Name != "" && strings.HasPrefix(strings.ToUpper(mon.Name), q) {
				matches = append(matches, mon)
			}
		}
	}
	switch len(matches) {
	case 0:
		return Monitor{}, fmt.Errorf("%w: %q", ErrNotFound, query)
	case 1:
		return matches[0], nil
	default:
		ids := make([]string, len(matches))
		for i, mm := range matches {
			ids[i] = mm.ID
		}
		return Monitor{}, fmt.Errorf("%w: %q matches %s", ErrAmbiguousQuery, query, strings.Join(ids, ", "))
	}
}

// SortMonitors orders monitors for presentation.
func SortMonitors(ms []Monitor) {
	sort.SliceStable(ms, func(i, j int) bool {
		a, b := ms[i], ms[j]
		if (a.State == StateActive) != (b.State == StateActive) {
			return a.State == StateActive
		}
		if a.Primary != b.Primary {
			return a.Primary
		}
		if a.Bounds != nil && b.Bounds != nil {
			if a.Bounds.X != b.Bounds.X {
				return a.Bounds.X < b.Bounds.X
			}
			if a.Bounds.Y != b.Bounds.Y {
				return a.Bounds.Y < b.Bounds.Y
			}
		}
		if a.Name != b.Name {
			return a.Name < b.Name
		}
		return a.ID < b.ID
	})
}
