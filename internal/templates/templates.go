// Package templates implements profile templates: role-based
// descriptions of a display setup ("Work: the second monitor shows the work
// computer and is off in Windows") that hold no monitor identity, mode or
// position. The user binds each role to one of their monitors to create a
// profile. Built-in templates are embedded; the user's own live as JSON files
// in a folder. It is OS-neutral.
package templates

import (
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"unicode/utf8"
)

// Kind marks a template file.
const Kind = "screenops-template"

// SchemaVersion of template files; independent from the profile schema.
const SchemaVersion = 1

// DeviceThisPC: the monitor shows this PC.
const DeviceThisPC = "this-pc"

// Limits of a template file.
const (
	MaxFileSize    = 64 << 10
	MaxSlots       = 16
	MaxIDLen       = 40
	MaxNameLen     = 40
	MaxDescription = 200
)

// Unlisted policies (same values as profiles.UnlistedPolicy).
const (
	UnlistedPreserve = "preserve"
	UnlistedDisable  = "disable"
)

// Slot is one monitor role in a template.
type Slot struct {
	Role    string `json:"role"`  // stable id within the template, e.g. "main"
	Label   string `json:"label"` // shown to the user, e.g. "Main monitor"
	Enabled bool   `json:"enabled"`
	Primary bool   `json:"primary,omitempty"`
	// Device is what the monitor shows: DeviceThisPC, or a free name of
	// another device ("Console", "Work computer"). A monitor that shows
	// another device is off in Windows.
	Device string `json:"device"`
}

// ShowsThisPC reports whether the slot's monitor shows this PC.
func (s Slot) ShowsThisPC() bool { return s.Device == DeviceThisPC }

// Template is a profile template.
type Template struct {
	Kind           string `json:"kind"`
	SchemaVersion  int    `json:"schemaVersion"`
	ID             string `json:"id"`
	Name           string `json:"name"`
	Description    string `json:"description,omitempty"`
	Icon           string `json:"icon,omitempty"` // desktop | work | console | hybrid | "" (generic)
	UnlistedPolicy string `json:"unlistedPolicy"`
	Slots          []Slot `json:"slots"`
	// Translations hold the text in other UI languages (key: "pt-BR").
	// Only built-in templates have them: a user file with translations is
	// refused, so files written by this version stay readable by 1.0.
	Translations map[string]Translation `json:"translations,omitempty"`
}

// Translation is a template's text in another language.
type Translation struct {
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
	// Labels maps every role to its label.
	Labels map[string]string `json:"labels"`
	// Devices maps the English device names the slots use to the
	// translated ones.
	Devices map[string]string `json:"devices,omitempty"`
}

// Localized returns t with its text in lang when it has a translation,
// else t unchanged. The result has no Translations.
func (t Template) Localized(lang string) Template {
	tr, ok := t.Translations[lang]
	out := t
	out.Translations = nil
	if !ok {
		return out
	}
	out.Name, out.Description = tr.Name, tr.Description
	out.Slots = slices.Clone(t.Slots)
	for i := range out.Slots {
		s := &out.Slots[i]
		s.Label = tr.Labels[s.Role]
		if d, ok := tr.Devices[s.Device]; ok {
			s.Device = d
		}
	}
	return out
}

// Monitors is the number of monitors the template describes.
func (t Template) Monitors() int { return len(t.Slots) }

// ErrInvalid wraps every validation failure.
var ErrInvalid = errors.New("invalid template")

// ErrNewerSchema: the file was written by a newer ScreenOps.
var ErrNewerSchema = errors.New("template written by a newer ScreenOps")

func invalid(format string, a ...any) error {
	return fmt.Errorf("%w: %s", ErrInvalid, fmt.Sprintf(format, a...))
}

var icons = []string{"", "desktop", "work", "console", "hybrid"}

// Validate checks the template on its own.
func (t Template) Validate() error {
	if t.Kind != Kind {
		return invalid("kind must be %q", Kind)
	}
	switch {
	case t.SchemaVersion > SchemaVersion:
		return fmt.Errorf("%w (schema %d, this version reads %d)", ErrNewerSchema, t.SchemaVersion, SchemaVersion)
	case t.SchemaVersion < 1:
		return invalid("schemaVersion must be 1")
	}
	if !validSlug(t.ID, MaxIDLen) {
		return invalid("id %q must be 1–%d characters of a-z, 0-9 and -", t.ID, MaxIDLen)
	}
	if err := text("name", t.Name, MaxNameLen, true); err != nil {
		return err
	}
	if err := text("description", t.Description, MaxDescription, false); err != nil {
		return err
	}
	if !slices.Contains(icons, t.Icon) {
		return invalid("icon %q is not one of desktop, work, console, hybrid", t.Icon)
	}
	if t.UnlistedPolicy != UnlistedPreserve && t.UnlistedPolicy != UnlistedDisable {
		return invalid("unlistedPolicy must be %q or %q", UnlistedPreserve, UnlistedDisable)
	}
	if len(t.Slots) == 0 || len(t.Slots) > MaxSlots {
		return invalid("a template has 1 to %d monitors (found %d)", MaxSlots, len(t.Slots))
	}
	roles := map[string]bool{}
	enabled, primaries := 0, 0
	for _, s := range t.Slots {
		if !validSlug(s.Role, MaxIDLen) {
			return invalid("role %q must be 1–%d characters of a-z, 0-9 and -", s.Role, MaxIDLen)
		}
		if roles[s.Role] {
			return invalid("role %q is used twice", s.Role)
		}
		roles[s.Role] = true
		if err := text("label of "+s.Role, s.Label, MaxNameLen, true); err != nil {
			return err
		}
		if err := text("device of "+s.Role, s.Device, MaxNameLen, true); err != nil {
			return err
		}
		if s.Enabled {
			enabled++
			// The PC would extend its desktop onto a screen that shows
			// something else.
			if !s.ShowsThisPC() {
				return invalid("%s shows %q but is on in Windows; a monitor that shows another device must be off", s.Role, s.Device)
			}
		}
		if s.Primary {
			if !s.Enabled {
				return invalid("%s is primary but off", s.Role)
			}
			primaries++
		}
	}
	if enabled == 0 {
		return invalid("no monitor is on")
	}
	for lang, tr := range t.Translations {
		if err := tr.validate(lang, t.Slots); err != nil {
			return err
		}
	}
	if primaries != 1 {
		return invalid("exactly one monitor must be primary (found %d)", primaries)
	}
	return nil
}

func (tr Translation) validate(lang string, slots []Slot) error {
	if err := text(lang+" name", tr.Name, MaxNameLen, true); err != nil {
		return err
	}
	if err := text(lang+" description", tr.Description, MaxDescription, false); err != nil {
		return err
	}
	if len(tr.Labels) != len(slots) {
		return invalid("%s labels must name every role exactly once", lang)
	}
	devices := map[string]bool{}
	for _, s := range slots {
		if err := text(lang+" label of "+s.Role, tr.Labels[s.Role], MaxNameLen, true); err != nil {
			return err
		}
		devices[s.Device] = true
	}
	for from, to := range tr.Devices {
		if !devices[from] || from == DeviceThisPC {
			return invalid("%s device %q is not a device of this template", lang, from)
		}
		if err := text(lang+" device "+from, to, MaxNameLen, true); err != nil {
			return err
		}
	}
	return nil
}

func validSlug(s string, max int) bool {
	if s == "" || len(s) > max || s[0] == '-' || s[len(s)-1] == '-' {
		return false
	}
	for _, c := range s {
		if !(c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '-') {
			return false
		}
	}
	return true
}

func text(field, s string, max int, required bool) error {
	switch {
	case required && strings.TrimSpace(s) == "":
		return invalid("%s is empty", field)
	case !utf8.ValidString(s):
		return invalid("%s is not valid UTF-8", field)
	case utf8.RuneCountInString(s) > max:
		return invalid("%s is longer than %d characters", field, max)
	case strings.ContainsFunc(s, func(r rune) bool { return r < 32 }):
		return invalid("%s contains control characters", field)
	}
	return nil
}

// Parse reads and validates one template file's content. Unknown fields are
// refused: a typo must not silently change what a template means.
func Parse(data []byte) (Template, error) {
	if len(data) > MaxFileSize {
		return Template{}, invalid("file is larger than %d KiB", MaxFileSize>>10)
	}
	// Read the schema first so a newer file reports that, not its new fields.
	var head struct {
		Kind          string `json:"kind"`
		SchemaVersion int    `json:"schemaVersion"`
	}
	if err := json.Unmarshal(data, &head); err != nil {
		return Template{}, invalid("not valid JSON: %v", err)
	}
	if head.Kind == Kind && head.SchemaVersion > SchemaVersion {
		return Template{}, fmt.Errorf("%w (schema %d, this version reads %d)", ErrNewerSchema, head.SchemaVersion, SchemaVersion)
	}
	dec := json.NewDecoder(strings.NewReader(string(data)))
	dec.DisallowUnknownFields()
	var t Template
	if err := dec.Decode(&t); err != nil {
		return Template{}, invalid("%v", err)
	}
	if dec.More() {
		return Template{}, invalid("extra data after the template")
	}
	return t, t.Validate()
}

// Source says where a template comes from.
type Source string

const (
	SourceBuiltin Source = "builtin"
	SourceUser    Source = "user"
)

// Entry is a template of the catalog.
type Entry struct {
	Template
	Source Source `json:"source"`
	Path   string `json:"path,omitempty"` // user templates only
}

// Problem is a user template file that could not be used.
type Problem struct {
	Path   string `json:"path"`
	Reason string `json:"reason"`
}

// Catalog is every usable template plus the files that could not be used.
type Catalog struct {
	Templates []Entry   `json:"templates"`
	Problems  []Problem `json:"problems,omitempty"`
}

//go:embed builtin/*.json
var builtinFS embed.FS

// Builtin returns the embedded templates in catalog order. A broken embedded
// file is a programming error caught by the tests; it is returned as error.
func Builtin() ([]Entry, error) {
	names, err := fs.Glob(builtinFS, "builtin/*.json")
	if err != nil {
		return nil, err
	}
	slices.Sort(names)
	var out []Entry
	for _, n := range names {
		data, err := builtinFS.ReadFile(n)
		if err != nil {
			return nil, err
		}
		t, err := Parse(data)
		if err != nil {
			return nil, fmt.Errorf("built-in template %s: %w", n, err)
		}
		out = append(out, Entry{Template: t, Source: SourceBuiltin})
	}
	return out, nil
}

// DirName is the user template folder under the ScreenOps data folder
// (%APPDATA%\ScreenOps\templates).
const DirName = "templates"

// Load returns the built-in templates followed by the user's from dir. A
// missing dir is not an error. A user file that is unreadable, invalid,
// newer, or reuses an id is reported in Problems and never hides the others.
func Load(dir string) (Catalog, error) {
	b, err := Builtin()
	if err != nil {
		return Catalog{}, err
	}
	c := Catalog{Templates: b}
	ids := map[string]bool{}
	for _, e := range b {
		ids[e.ID] = true
	}
	paths, err := filepath.Glob(filepath.Join(dir, "*.json"))
	if err != nil {
		return c, err
	}
	slices.Sort(paths)
	for _, p := range paths {
		t, err := readFile(p)
		switch {
		case err != nil:
			c.Problems = append(c.Problems, Problem{Path: p, Reason: err.Error()})
		case len(t.Translations) > 0:
			c.Problems = append(c.Problems, Problem{Path: p, Reason: "translations are only for built-in templates"})
		case ids[t.ID]:
			c.Problems = append(c.Problems, Problem{Path: p, Reason: fmt.Sprintf("id %q is already used by another template", t.ID)})
		default:
			ids[t.ID] = true
			c.Templates = append(c.Templates, Entry{Template: t, Source: SourceUser, Path: p})
		}
	}
	return c, nil
}

func readFile(path string) (Template, error) {
	f, err := os.Open(path)
	if err != nil {
		return Template{}, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return Template{}, err
	}
	if !info.Mode().IsRegular() {
		return Template{}, invalid("not a regular file")
	}
	data, err := io.ReadAll(io.LimitReader(f, MaxFileSize+1))
	if err != nil {
		return Template{}, err
	}
	return Parse(data)
}

// SortFor orders entries so the templates for n monitors come first; the
// order is otherwise kept (stable).
func SortFor(entries []Entry, n int) []Entry {
	out := slices.Clone(entries)
	slices.SortStableFunc(out, func(a, b Entry) int {
		am, bm := a.Monitors() == n, b.Monitors() == n
		switch {
		case am && !bm:
			return -1
		case bm && !am:
			return 1
		}
		return 0
	})
	return out
}

// ErrNameTaken: another template already has that name.
var ErrNameTaken = errors.New("a template with this name already exists")

// IDFor derives a template id from a name: lower-case ASCII letters and
// digits, any other run of characters becomes "-". It never returns an
// invalid id ("template" when nothing is left).
func IDFor(name string) string {
	var b strings.Builder
	dash := false
	for _, r := range strings.ToLower(name) {
		if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' {
			if dash && b.Len() > 0 {
				b.WriteByte('-')
			}
			b.WriteRune(r)
			dash = false
		} else {
			dash = true
		}
		if b.Len() >= MaxIDLen-4 { // room for a "-NN" suffix
			break
		}
	}
	if b.Len() == 0 {
		return "template"
	}
	return strings.TrimRight(b.String(), "-")
}

// SaveUser writes t to dir as a new user template file and returns its path.
// The id is derived from the name and made unique ("work-2"); a name already
// used by a template (case ignored) is refused with ErrNameTaken. An
// existing file is never overwritten. t is validated before writing.
func SaveUser(dir string, t Template) (string, error) {
	c, err := Load(dir)
	if err != nil {
		return "", err
	}
	ids := map[string]bool{}
	same := func(name string) bool { return strings.EqualFold(strings.TrimSpace(name), strings.TrimSpace(t.Name)) }
	for _, e := range c.Templates {
		if same(e.Name) {
			return "", fmt.Errorf("%w: %q", ErrNameTaken, e.Name)
		}
		// A built-in's translated name is taken too: the wizard shows it.
		for _, tr := range e.Translations {
			if same(tr.Name) {
				return "", fmt.Errorf("%w: %q", ErrNameTaken, tr.Name)
			}
		}
		ids[e.ID] = true
	}
	t.Translations = nil
	// Files that could not be read still own their file name.
	taken := func(id string) bool {
		if ids[id] {
			return true
		}
		_, err := os.Lstat(filepath.Join(dir, id+".json"))
		return err == nil
	}
	t.Kind, t.SchemaVersion = Kind, SchemaVersion
	base := IDFor(t.Name)
	t.ID = base
	for i := 2; taken(t.ID); i++ {
		t.ID = fmt.Sprintf("%s-%d", base, i)
	}
	if err := t.Validate(); err != nil {
		return "", err
	}
	data, err := json.MarshalIndent(t, "", "  ")
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	path := filepath.Join(dir, t.ID+".json")
	// O_EXCL: never replace a file that appeared meanwhile.
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return "", err
	}
	if _, err := f.Write(append(data, '\n')); err != nil {
		f.Close()
		os.Remove(path)
		return "", err
	}
	if err := f.Close(); err != nil {
		os.Remove(path)
		return "", err
	}
	return path, nil
}
