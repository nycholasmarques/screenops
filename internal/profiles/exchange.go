package profiles

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/nycholasmarques/screenops/internal/jsonfile"
)

// ExportKind identifies a ScreenOps export file.
const ExportKind = "screenops-profiles"

// Export is the file written by `profile export`: the profiles and
// the known monitors they refer to (with nicknames).
type Export struct {
	SchemaVersion int            `json:"schemaVersion"`
	Kind          string         `json:"kind"`
	ExportedAt    time.Time      `json:"exportedAt"`
	Profiles      []Profile      `json:"profiles"`
	Monitors      []KnownMonitor `json:"monitors,omitempty"`
}

// BuildExport packs ps with the registry entries they reference.
func BuildExport(ps []Profile, reg Registry, now time.Time) Export {
	ids := map[string]bool{}
	for _, p := range ps {
		for _, d := range p.Displays {
			ids[d.Monitor.ID] = true
		}
	}
	ex := Export{SchemaVersion: SchemaVersion, Kind: ExportKind, ExportedAt: now.UTC(), Profiles: ps}
	for _, k := range reg.Monitors {
		if ids[k.Ref.ID] {
			ex.Monitors = append(ex.Monitors, k)
		}
	}
	return ex
}

// WriteExport writes an export file (atomic, .bak of an existing file).
func WriteExport(path string, ex Export) error { return jsonfile.Write(path, ex) }

// ReadExport reads and validates an export file. Every profile must be valid;
// a newer schema is refused (an import writes files, so it must understand them).
func ReadExport(path string) (Export, error) {
	data, err := jsonfile.ReadFile(path)
	if err != nil {
		return Export{}, err
	}
	var ex Export
	if err := json.Unmarshal(data, &ex); err != nil {
		return Export{}, fmt.Errorf("%s is not valid JSON: %w", path, err)
	}
	if ex.Kind != ExportKind {
		return Export{}, fmt.Errorf("%w: %s is not a ScreenOps profile export", ErrInvalidProfile, path)
	}
	if ex.SchemaVersion > SchemaVersion {
		return Export{}, fmt.Errorf("%w: %s was exported by a newer ScreenOps (schema %d, this build understands %d)", ErrReadOnly, path, ex.SchemaVersion, SchemaVersion)
	}
	if ex.SchemaVersion < SchemaVersion {
		return Export{}, fmt.Errorf("%w: %s has unsupported schema version %d", ErrInvalidProfile, path, ex.SchemaVersion)
	}
	for i, p := range ex.Profiles {
		if err := p.Validate(); err != nil {
			return Export{}, fmt.Errorf("profile %d (%q) in %s: %w", i+1, p.Name, path, err)
		}
	}
	return ex, nil
}

// ConflictPolicy says what Import does when a profile's id or name already exists.
type ConflictPolicy string

const (
	// ConflictFail stops before writing anything and lists the conflicts.
	ConflictFail ConflictPolicy = ""
	// ConflictRename imports the profile as a new one ("Name (2)", new id).
	ConflictRename ConflictPolicy = "rename"
	// ConflictReplace overwrites the existing profile with the same id or name.
	ConflictReplace ConflictPolicy = "replace"
	// ConflictSkip leaves the existing profile and drops the imported one.
	ConflictSkip ConflictPolicy = "skip"
)

// ErrConflict: Import found profiles that already exist (ConflictFail).
var ErrConflict = errors.New("profiles already exist")

// ImportResult says what happened to each imported profile.
type ImportResult struct {
	Name   string `json:"name"`
	ID     string `json:"id"`
	Action string `json:"action"` // added | renamed | replaced | skipped
}

// Import adds the profiles of ex to the store and merges its monitors into
// the registry (existing nicknames win). With ConflictFail nothing is
// written when any id or name already exists.
func (s Store) Import(ex Export, policy ConflictPolicy, now time.Time) ([]ImportResult, error) {
	all, _, err := s.List()
	if err != nil {
		return nil, err
	}
	byID := map[string]Entry{}
	byName := map[string]Entry{}
	for _, e := range all {
		byID[e.Profile.ID] = e
		byName[strings.ToLower(strings.TrimSpace(e.Profile.Name))] = e
	}
	existing := func(p Profile) (Entry, bool) {
		if e, ok := byID[p.ID]; ok {
			return e, true
		}
		e, ok := byName[strings.ToLower(strings.TrimSpace(p.Name))]
		return e, ok
	}

	if policy == ConflictFail {
		if names := conflicts(ex, existing); len(names) > 0 {
			return nil, fmt.Errorf("%w: %s; choose rename, replace or skip", ErrConflict, strings.Join(names, ", "))
		}
	}

	var out []ImportResult
	for _, p := range ex.Profiles {
		action := "added"
		if e, ok := existing(p); ok {
			switch policy {
			case ConflictSkip:
				out = append(out, ImportResult{Name: p.Name, ID: e.Profile.ID, Action: "skipped"})
				continue
			case ConflictReplace:
				if e.ReadOnly {
					return out, fmt.Errorf("%w: %s", ErrReadOnly, e.Path)
				}
				if e.Profile.ID != p.ID {
					if err := s.Delete(e.Profile.ID); err != nil {
						return out, err
					}
					delete(byID, e.Profile.ID)
				}
				action = "replaced"
			case ConflictRename:
				p.ID, p.CreatedAt, p.UpdatedAt = NewID(), now.UTC(), now.UTC()
				p.Name = freeName(p.Name, byName)
				action = "renamed"
			default:
				return out, fmt.Errorf("unknown conflict policy %q", policy)
			}
		}
		if err := s.Save(p); err != nil {
			return out, err
		}
		byID[p.ID] = Entry{Profile: p}
		byName[strings.ToLower(strings.TrimSpace(p.Name))] = Entry{Profile: p}
		out = append(out, ImportResult{Name: p.Name, ID: p.ID, Action: action})
	}

	if len(ex.Monitors) > 0 {
		reg, err := s.LoadRegistry()
		if err != nil {
			return out, err
		}
		for _, k := range ex.Monitors {
			if cur := reg.find(k.Ref.ID); cur == nil {
				if _, err := reg.Find(k.Nickname); k.Nickname != "" && err == nil {
					k.Nickname = "" // already used by another monitor
				}
				reg.Monitors = append(reg.Monitors, k)
			} else if cur.Nickname == "" && k.Nickname != "" {
				if _, err := reg.Find(k.Nickname); err != nil { // nickname not taken
					cur.Nickname = k.Nickname
				}
			}
		}
		if err := s.SaveRegistry(reg); err != nil {
			return out, err
		}
	}
	return out, nil
}

// Conflicts lists the profiles of ex whose id or name already exists.
func (s Store) Conflicts(ex Export) ([]string, error) {
	all, _, err := s.List()
	if err != nil {
		return nil, err
	}
	return conflicts(ex, func(p Profile) (Entry, bool) {
		for _, e := range all {
			if e.Profile.ID == p.ID || strings.EqualFold(strings.TrimSpace(e.Profile.Name), strings.TrimSpace(p.Name)) {
				return e, true
			}
		}
		return Entry{}, false
	}), nil
}

func conflicts(ex Export, existing func(Profile) (Entry, bool)) []string {
	var names []string
	for _, p := range ex.Profiles {
		if e, ok := existing(p); ok {
			names = append(names, fmt.Sprintf("%q (exists as %q)", p.Name, e.Profile.Name))
		}
	}
	return names
}

func freeName(name string, taken map[string]Entry) string {
	base := strings.TrimSpace(name)
	for n := 2; ; n++ {
		cand := fmt.Sprintf("%s (%d)", base, n)
		if _, ok := taken[strings.ToLower(cand)]; !ok {
			return cand
		}
	}
}
