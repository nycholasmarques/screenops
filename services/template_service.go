package services

import (
	"context"
	"fmt"
	"log/slog"
	"unicode/utf8"

	"github.com/nycholasmarques/screenops/internal/profiles"
	"github.com/nycholasmarques/screenops/internal/templates"
)

// TemplateService exposes profile templates to the new-profile
// wizard. Templates are read from disk on every call: the user may drop a
// file into the folder at any time.
type TemplateService struct {
	dir   string
	store profiles.Store
	prefs *SettingsService // may be nil
	log   *slog.Logger
}

// NewTemplateService reads user templates from dir.
func NewTemplateService(dir string, store profiles.Store, prefs *SettingsService, log *slog.Logger) *TemplateService {
	return &TemplateService{dir: dir, store: store, prefs: prefs, log: log}
}

// TemplateSlotView is one role of a template.
type TemplateSlotView struct {
	Role    string `json:"role"`
	Label   string `json:"label"`
	Enabled bool   `json:"enabled"`
	Primary bool   `json:"primary"`
	// Device is what the monitor shows; ThisPC is true for this PC.
	Device string `json:"device"`
	// DeviceOriginal is the template's own (English) device name when
	// Device is a translation, so a named input matches either.
	DeviceOriginal string `json:"deviceOriginal,omitempty"`
	ThisPC         bool   `json:"thisPC"`
}

// TemplateView is a template of the catalog.
type TemplateView struct {
	ID             string             `json:"id"`
	Name           string             `json:"name"`
	Description    string             `json:"description,omitempty"`
	Icon           string             `json:"icon,omitempty"`
	Source         string             `json:"source"` // builtin | user
	UnlistedPolicy string             `json:"unlistedPolicy"`
	Slots          []TemplateSlotView `json:"slots"`
}

// TemplateProblem is a user template file that cannot be used.
type TemplateProblem struct {
	Path   string `json:"path"`
	Reason string `json:"reason"`
}

// TemplateCatalogView is what the wizard offers.
type TemplateCatalogView struct {
	Templates []TemplateView    `json:"templates"`
	Problems  []TemplateProblem `json:"problems"`
	Folder    string            `json:"folder"` // where the user's templates go
}

// language is the UI language (en | pt-BR); English without settings.
func (s *TemplateService) language() string {
	if s.prefs == nil {
		return "en"
	}
	return s.prefs.Language().Effective
}

// Catalog lists the templates, those for monitors monitors first, with the
// built-in ones in the UI language (a profile created from one is named in
// that language).
func (s *TemplateService) Catalog(monitors int) (TemplateCatalogView, error) {
	c, err := templates.Load(s.dir)
	if err != nil {
		return TemplateCatalogView{}, err
	}
	lang := s.language()
	out := TemplateCatalogView{Templates: []TemplateView{}, Problems: []TemplateProblem{}, Folder: s.dir}
	for _, e := range templates.SortFor(c.Templates, monitors) {
		l := e.Localized(lang)
		v := TemplateView{ID: l.ID, Name: l.Name, Description: l.Description, Icon: l.Icon, Source: string(e.Source), UnlistedPolicy: l.UnlistedPolicy}
		for i, sl := range l.Slots {
			sv := TemplateSlotView{Role: sl.Role, Label: sl.Label, Enabled: sl.Enabled, Primary: sl.Primary, Device: sl.Device, ThisPC: sl.ShowsThisPC()}
			if orig := e.Slots[i].Device; orig != sl.Device {
				sv.DeviceOriginal = orig
			}
			v.Slots = append(v.Slots, sv)
		}
		out.Templates = append(out.Templates, v)
	}
	for _, p := range c.Problems {
		s.log.Warn("template not used", "path", p.Path, "reason", p.Reason)
		out.Problems = append(out.Problems, TemplateProblem(p))
	}
	return out, nil
}

// NamedInputs maps monitor ID → the inputs the user named on the Displays
// screen, for the wizard's "what each monitor shows" step. It is
// empty while input switching is off in Settings, and leaves out monitors
// whose input switching is hidden. No DDC/CI traffic.
func (s *TemplateService) NamedInputs(ctx context.Context) (map[string][]InputOption, error) {
	out := map[string][]InputOption{}
	if s.prefs == nil || !s.prefs.Current().ExperimentalInputSwitching {
		return out, nil
	}
	reg, err := s.store.LoadRegistry()
	if err != nil {
		return nil, err
	}
	for _, k := range reg.Monitors {
		if k.InputsUnsupported || len(k.Inputs) == 0 {
			continue
		}
		for _, in := range k.Inputs {
			out[k.Ref.ID] = append(out[k.Ref.ID], InputOption{Value: in.Value, Name: in.Name})
		}
	}
	return out, nil
}

// SavedTemplate is a template written by "Save as template".
type SavedTemplate struct {
	Name string `json:"name"`
	Path string `json:"path"`
}

// SaveFromProfile writes a user template from a saved profile: which monitors are on, which is primary, and what the monitors
// that are off show. Monitor identity, modes and positions are left out, so
// the file can be shared. The template then appears in the new-profile
// wizard.
func (s *TemplateService) SaveFromProfile(profileID, name, description string) (SavedTemplate, error) {
	e, err := s.store.Find(profileID)
	if err != nil {
		return SavedTemplate{}, err
	}
	if e.Profile.ID != profileID {
		return SavedTemplate{}, fmt.Errorf("%w: %s", profiles.ErrNotFound, profileID)
	}
	reg, err := s.store.LoadRegistry()
	if err != nil {
		return SavedTemplate{}, err
	}
	t := templateFromProfile(e.Profile, s.language(), func(monitorID string, v uint8) string {
		if k, ok := reg.Known(monitorID); ok {
			for _, in := range k.Inputs {
				if in.Value == v {
					return in.Name
				}
			}
		}
		return ""
	})
	t.Name, t.Description = name, description
	path, err := templates.SaveUser(s.dir, t)
	if err != nil {
		return SavedTemplate{}, err
	}
	s.log.Info("template saved", "path", path, "from", profileID)
	return SavedTemplate{Name: name, Path: path}, nil
}

var roleNames = []string{"main", "second", "third", "fourth"}

// slotTexts are the labels "Save as template" writes, in the UI language:
// the file keeps the text as the user saw it (user templates have no
// translations).
var slotTexts = map[string]struct {
	labels      []string
	numbered    string // label of the fifth monitor on
	otherDevice string
}{
	"en":    {[]string{"Main monitor", "Second monitor", "Third monitor", "Fourth monitor"}, "Monitor %d", "Other device"},
	"pt-BR": {[]string{"Monitor principal", "Segundo monitor", "Terceiro monitor", "Quarto monitor"}, "Monitor %d", "Outro dispositivo"},
}

// templateFromProfile keeps only the role of each display: the primary
// becomes "main" (the wizard binds it to the current primary first), the
// others follow in profile order. A display that is off and switches to an
// input shows the device that input is named after.
func templateFromProfile(p profiles.Profile, lang string, inputName func(monitorID string, v uint8) string) templates.Template {
	texts, ok := slotTexts[lang]
	if !ok {
		texts = slotTexts["en"]
	}
	t := templates.Template{UnlistedPolicy: string(p.UnlistedPolicy)}
	if t.UnlistedPolicy == "" {
		t.UnlistedPolicy = templates.UnlistedPreserve
	}
	ds := make([]profiles.Display, 0, len(p.Displays))
	for _, d := range p.Displays {
		if d.Enabled && d.Primary {
			ds = append([]profiles.Display{d}, ds...)
		} else {
			ds = append(ds, d)
		}
	}
	for i, d := range ds {
		role, label := fmt.Sprintf("monitor-%d", i+1), fmt.Sprintf(texts.numbered, i+1)
		if i < len(roleNames) {
			role, label = roleNames[i], texts.labels[i]
		}
		sl := templates.Slot{Role: role, Label: label, Enabled: d.Enabled, Primary: d.Enabled && d.Primary, Device: templates.DeviceThisPC}
		if !d.Enabled && d.InputSource != nil {
			sl.Device = texts.otherDevice
			if n := inputName(d.Monitor.ID, *d.InputSource); n != "" {
				sl.Device = truncateRunes(n, templates.MaxNameLen)
			}
		}
		t.Slots = append(t.Slots, sl)
	}
	return t
}

func truncateRunes(s string, n int) string {
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	return string([]rune(s)[:n])
}
