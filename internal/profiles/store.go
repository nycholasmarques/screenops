package profiles

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/nycholasmarques/screenops/internal/jsonfile"
)

var (
	// ErrNotFound: no profile matches the query.
	ErrNotFound = errors.New("profile not found")
	// ErrAmbiguous: the query matches more than one profile.
	ErrAmbiguous = errors.New("more than one profile matches")
	// ErrReadOnly: the file was written by a newer ScreenOps and is never overwritten.
	ErrReadOnly = errors.New("profile was written by a newer ScreenOps version and is read-only")
)

// Store keeps profiles under <Dir>/profiles/<id>.json and the known-monitor
// registry in <Dir>/monitors.json.
type Store struct{ Dir string }

// DefaultDir is %APPDATA%\ScreenOps on Windows (os.UserConfigDir).
func DefaultDir() (string, error) {
	base, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(base, "ScreenOps"), nil
}

func (s Store) profilesDir() string          { return filepath.Join(s.Dir, "profiles") }
func (s Store) profilePath(id string) string { return filepath.Join(s.profilesDir(), id+".json") }

// Entry is a profile read from disk.
type Entry struct {
	Profile  Profile
	Path     string
	ReadOnly bool   // newer schema than this build understands
	Warning  string // why it is read-only
}

// FileError is a profile file that could not be read; the others still load
// .
type FileError struct {
	Path string
	Err  error
}

func (e FileError) Error() string { return fmt.Sprintf("%s: %v", e.Path, e.Err) }

// List reads every profile, sorted by name. Unreadable files are returned
// separately and never hide the readable ones.
func (s Store) List() ([]Entry, []FileError, error) {
	matches, err := filepath.Glob(filepath.Join(s.profilesDir(), "*.json"))
	if err != nil {
		return nil, nil, err
	}
	var out []Entry
	var bad []FileError
	for _, path := range matches {
		e, err := readProfile(path)
		if err != nil {
			bad = append(bad, FileError{Path: path, Err: err})
			continue
		}
		out = append(out, e)
	}
	sort.Slice(out, func(i, j int) bool {
		a, b := strings.ToLower(out[i].Profile.Name), strings.ToLower(out[j].Profile.Name)
		if a != b {
			return a < b
		}
		return out[i].Profile.ID < out[j].Profile.ID
	})
	return out, bad, nil
}

func readProfile(path string) (Entry, error) {
	data, err := jsonfile.ReadFile(path)
	if err != nil {
		return Entry{}, err
	}
	var head struct {
		SchemaVersion int `json:"schemaVersion"`
	}
	if err := json.Unmarshal(data, &head); err != nil {
		return Entry{}, fmt.Errorf("not valid JSON: %w", err)
	}
	e := Entry{Path: path}
	switch {
	case head.SchemaVersion <= 0:
		return Entry{}, fmt.Errorf("missing or invalid schemaVersion")
	case head.SchemaVersion > SchemaVersion:
		e.ReadOnly = true
		e.Warning = fmt.Sprintf("schema version %d is newer than %d; shown read-only, never overwritten", head.SchemaVersion, SchemaVersion)
	case head.SchemaVersion < SchemaVersion:
		if data, err = migrate(data, head.SchemaVersion); err != nil {
			return Entry{}, err
		}
	}
	if err := json.Unmarshal(data, &e.Profile); err != nil {
		return Entry{}, fmt.Errorf("not a valid profile: %w", err)
	}
	if !e.ReadOnly {
		if err := e.Profile.Validate(); err != nil {
			return Entry{}, err
		}
		if want := filepath.Base(path); want != e.Profile.ID+".json" {
			return Entry{}, fmt.Errorf("file name does not match profile id %s", e.Profile.ID)
		}
	}
	return e, nil
}

// Find resolves a profile by exact id, unique id prefix or name (case-insensitive).
func (s Store) Find(query string) (Entry, error) {
	all, _, err := s.List()
	if err != nil {
		return Entry{}, err
	}
	return findIn(all, query)
}

func findIn(all []Entry, query string) (Entry, error) {
	q := strings.ToLower(strings.TrimSpace(query))
	if q == "" {
		return Entry{}, fmt.Errorf("%w: empty name", ErrNotFound)
	}
	var byName, byPrefix []Entry
	for _, e := range all {
		switch {
		case e.Profile.ID == q:
			return e, nil
		case strings.ToLower(e.Profile.Name) == q:
			byName = append(byName, e)
		case strings.HasPrefix(e.Profile.ID, q):
			byPrefix = append(byPrefix, e)
		}
	}
	for _, set := range [][]Entry{byName, byPrefix} {
		switch len(set) {
		case 0:
			continue
		case 1:
			return set[0], nil
		default:
			return Entry{}, fmt.Errorf("%w %q; use the id", ErrAmbiguous, query)
		}
	}
	return Entry{}, fmt.Errorf("%w: %q", ErrNotFound, query)
}

// Save validates and writes p. Names are unique (case-insensitive); a
// read-only (newer schema) file is never overwritten. The previous version
// of the file is kept as .bak.
func (s Store) Save(p Profile) error {
	p.SchemaVersion = SchemaVersion
	if err := p.Validate(); err != nil {
		return err
	}
	all, _, err := s.List()
	if err != nil {
		return err
	}
	for _, e := range all {
		if e.Profile.ID == p.ID {
			if e.ReadOnly {
				return fmt.Errorf("%w: %s", ErrReadOnly, e.Path)
			}
			continue
		}
		if strings.EqualFold(strings.TrimSpace(e.Profile.Name), strings.TrimSpace(p.Name)) {
			return invalid("a profile named %q already exists", e.Profile.Name)
		}
	}
	return jsonfile.Write(s.profilePath(p.ID), p)
}

// Delete removes a profile file and its .bak.
func (s Store) Delete(id string) error {
	if !validID(id) {
		return invalid("id %q is not a UUID", id)
	}
	if _, err := os.Stat(s.profilePath(id)); err != nil {
		return fmt.Errorf("%w: %s", ErrNotFound, id)
	}
	return jsonfile.Remove(s.profilePath(id))
}
