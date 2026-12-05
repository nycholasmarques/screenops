package services

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"time"

	"github.com/nycholasmarques/screenops/internal/display"
	"github.com/nycholasmarques/screenops/internal/profiles"
)

// ProfileService exposes profiles to the UI. Applying goes through
// ChangeService, so the confirmation countdown and rollback are the same as
// for any other change.
type ProfileService struct {
	store    profiles.Store
	mgr      *display.Manager
	changes  *ChangeService
	log      *slog.Logger
	pickSave func(defaultName string) (string, error) // "" = cancelled
	pickOpen func() (string, error)                   // "" = cancelled
	settings *SettingsService                         // favorites; may be nil
	inputs   *InputService                            // profile input switches; may be nil
}

// LinkInputs lets profiles switch monitor inputs over DDC/CI. A function, not a method: Wails would expose a method to the UI.
func LinkInputs(p *ProfileService, in *InputService) { p.inputs = in }

// NewProfileService wires the service; pickSave/pickOpen show file dialogs.
func NewProfileService(store profiles.Store, mgr *display.Manager, changes *ChangeService, settings *SettingsService, log *slog.Logger,
	pickSave func(string) (string, error), pickOpen func() (string, error)) *ProfileService {
	return &ProfileService{store: store, mgr: mgr, changes: changes, settings: settings, log: log, pickSave: pickSave, pickOpen: pickOpen}
}

// Candidate is a connected monitor a saved display could be.
type Candidate struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	State      string `json:"state"`
	DevicePath string `json:"devicePath,omitempty"`
}

// DisplayView is one saved monitor and how it matches now.
type DisplayView struct {
	MonitorID string `json:"monitorId"`
	Label     string `json:"label"`
	Enabled   bool   `json:"enabled"`
	Primary   bool   `json:"primary"`
	// Resolution and RefreshHz are the saved mode (when the profile sets one).
	Resolution  *display.Size `json:"resolution,omitempty"`
	RefreshHz   *float64      `json:"refreshHz,omitempty"`
	Orientation *int          `json:"orientation,omitempty"`
	Position    string        `json:"position,omitempty"`
	// Bounds is the saved desktop rectangle (position + rotated size), for
	// drawing the layout preview; nil when off or incomplete.
	Bounds *display.Rect `json:"bounds,omitempty"`
	Status string        `json:"status"` // exact | probable | ambiguous | missing
	// Why is set for a match that is not exact.
	Why *profiles.MatchReason `json:"why,omitempty"`
	// InputSource is the input the profile switches the monitor to.
	InputSource *uint8      `json:"inputSource,omitempty"`
	InputName   string      `json:"inputName,omitempty"` // name given on the Displays screen
	PresentID   string      `json:"presentId,omitempty"`
	Candidates  []Candidate `json:"candidates,omitempty"`
}

// ProfileView is a profile with its compatibility against the connected monitors.
type ProfileView struct {
	ID             string                 `json:"id"`
	Name           string                 `json:"name"`
	Description    string                 `json:"description,omitempty"`
	UnlistedPolicy string                 `json:"unlistedPolicy"`
	UpdatedAt      time.Time              `json:"updatedAt"`
	ReadOnly       bool                   `json:"readOnly"`
	Warning        string                 `json:"warning,omitempty"` // English detail of ReadOnly
	Current        bool                   `json:"current"`
	Favorite       bool                   `json:"favorite"`
	Displays       []DisplayView          `json:"displays"`
	MissingEnabled []string               `json:"missingEnabled,omitempty"`
	MissingPrimary bool                   `json:"missingPrimary"`
	NeedsChoice    bool                   `json:"needsChoice"`
	Unlisted       []string               `json:"unlisted,omitempty"`
	Problems       []profiles.ModeProblem `json:"problems,omitempty"`
	Differences    []profiles.Difference  `json:"differences,omitempty"`
}

// ProfilesView is the Profiles screen.
type ProfilesView struct {
	Profiles   []ProfileView `json:"profiles"`
	Unreadable []string      `json:"unreadable,omitempty"`
}

func (s *ProfileService) snapshot(ctx context.Context) (display.Snapshot, error) {
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	return s.mgr.Snapshot(ctx)
}

// ListProfiles returns every profile with its compatibility.
func (s *ProfileService) ListProfiles(ctx context.Context) (ProfilesView, error) {
	all, bad, err := s.store.List()
	if err != nil {
		return ProfilesView{}, err
	}
	snap, err := s.snapshot(ctx)
	if err != nil {
		return ProfilesView{}, err
	}
	out := ProfilesView{Profiles: []ProfileView{}}
	for _, b := range bad {
		out.Unreadable = append(out.Unreadable, b.Error())
	}
	var favorites []string
	if s.settings != nil {
		favorites = s.settings.Current().Favorites
	}
	reg, err := s.store.LoadRegistry()
	if err != nil {
		return ProfilesView{}, err
	}
	for _, e := range all {
		v := view(e, snap)
		v.Favorite = slices.Contains(favorites, v.ID)
		nameInputs(&v, &reg)
		out.Profiles = append(out.Profiles, v)
	}
	return out, nil
}

// nameInputs fills the names of the inputs a profile switches to.
func nameInputs(v *ProfileView, reg *profiles.Registry) {
	for i := range v.Displays {
		d := &v.Displays[i]
		if d.InputSource == nil {
			continue
		}
		if k, ok := reg.Known(d.MonitorID); ok {
			for _, in := range k.Inputs {
				if in.Value == *d.InputSource {
					d.InputName = in.Name
				}
			}
		}
	}
}

func view(e profiles.Entry, snap display.Snapshot) ProfileView {
	p := e.Profile
	r := profiles.MatchProfile(p, snap)
	diffs := profiles.Differences(p, r)
	v := ProfileView{ID: p.ID, Name: p.Name, Description: p.Description, UnlistedPolicy: string(p.UnlistedPolicy), UpdatedAt: p.UpdatedAt,
		ReadOnly: e.ReadOnly, Warning: e.Warning, Current: len(diffs) == 0, NeedsChoice: r.NeedsChoice(), Problems: r.Problems, Differences: diffs}
	for _, mt := range r.Matches {
		d := mt.Display
		dv := DisplayView{MonitorID: d.Monitor.ID, Label: displayName(d), Enabled: d.Enabled, Primary: d.Primary, Status: string(mt.Status), InputSource: d.InputSource}
		if mt.Why.Kind != "" {
			why := mt.Why
			dv.Why = &why
		}
		if d.Enabled {
			if d.Mode != nil {
				dv.Resolution = &display.Size{Width: d.Mode.Width, Height: d.Mode.Height}
				if d.Mode.Refresh.Denominator != 0 {
					hz := d.Mode.Refresh.Hz()
					dv.RefreshHz = &hz
				}
			}
			if d.Orientation != nil {
				o := int(*d.Orientation)
				dv.Orientation = &o
			}
			if d.Position != nil {
				dv.Position = fmt.Sprintf("%d, %d", d.Position.X, d.Position.Y)
				if d.Mode != nil {
					w, h := d.Mode.Width, d.Mode.Height
					if d.Orientation != nil && d.Orientation.Portrait() {
						w, h = h, w
					}
					dv.Bounds = &display.Rect{X: d.Position.X, Y: d.Position.Y, Width: w, Height: h}
				}
			}
		}
		if mt.Monitor != nil {
			dv.PresentID = mt.Monitor.ID
		}
		for _, c := range mt.Candidates {
			dv.Candidates = append(dv.Candidates, Candidate{ID: c.ID, Name: c.Name, State: string(c.State), DevicePath: c.Identity.DevicePath})
		}
		if mt.Status == profiles.MatchMissing && d.Enabled {
			v.MissingEnabled = append(v.MissingEnabled, dv.Label)
			v.MissingPrimary = v.MissingPrimary || d.Primary
		}
		v.Displays = append(v.Displays, dv)
	}
	for _, m := range r.Unlisted {
		v.Unlisted = append(v.Unlisted, m.Name)
	}
	return v
}

func displayName(d profiles.Display) string {
	if d.Label != "" {
		return d.Label
	}
	if d.Monitor.Name != "" {
		return d.Monitor.Name
	}
	return d.Monitor.ID
}

// CurrentProfile returns the name of the profile matching the current
// configuration, or "" (several matches are joined with ", ").
func (s *ProfileService) CurrentProfile(ctx context.Context) (string, error) {
	v, err := s.ListProfiles(ctx)
	if err != nil {
		return "", err
	}
	var names []string
	for _, p := range v.Profiles {
		if p.Current {
			names = append(names, p.Name)
		}
	}
	return strings.Join(names, ", "), nil
}

// CreateFromCurrent saves the current configuration as a new profile.
func (s *ProfileService) CreateFromCurrent(ctx context.Context, name, description, unlisted string) (ProfileView, error) {
	snap, err := s.snapshot(ctx)
	if err != nil {
		return ProfileView{}, err
	}
	reg, err := s.store.LoadRegistry()
	if err != nil {
		return ProfileView{}, err
	}
	reg.Observe(snap, time.Now())
	if err := s.store.SaveRegistry(reg); err != nil {
		return ProfileView{}, err
	}
	p, err := profiles.FromSnapshot(snap, name, reg.Labels(), time.Now())
	if err != nil {
		return ProfileView{}, err
	}
	p.Description = strings.TrimSpace(description)
	if unlisted != "" {
		p.UnlistedPolicy = profiles.UnlistedPolicy(unlisted)
	}
	if err := s.store.Save(p); err != nil {
		return ProfileView{}, err
	}
	s.log.Info("profile created", "name", p.Name, "id", p.ID)
	return view(profiles.Entry{Profile: p}, snap), nil
}

func (s *ProfileService) byID(id string) (profiles.Entry, error) {
	e, err := s.store.Find(id)
	if err != nil {
		return profiles.Entry{}, err
	}
	if e.Profile.ID != id {
		return profiles.Entry{}, fmt.Errorf("%w: %s", profiles.ErrNotFound, id)
	}
	return e, nil
}

// RenameProfile changes a profile's name.
func (s *ProfileService) RenameProfile(id, name string) error {
	e, err := s.byID(id)
	if err != nil {
		return err
	}
	p := e.Profile
	p.Name, p.UpdatedAt = strings.TrimSpace(name), time.Now().UTC()
	return s.store.Save(p)
}

// DuplicateProfile copies a profile under a new name.
func (s *ProfileService) DuplicateProfile(id, name string) error {
	e, err := s.byID(id)
	if err != nil {
		return err
	}
	p := e.Profile
	now := time.Now().UTC()
	p.ID, p.Name, p.CreatedAt, p.UpdatedAt = profiles.NewID(), strings.TrimSpace(name), now, now
	p.Displays = append([]profiles.Display(nil), p.Displays...)
	return s.store.Save(p)
}

// DeleteProfile removes a profile (the UI confirms first).
func (s *ProfileService) DeleteProfile(id string) error {
	if _, err := s.byID(id); err != nil {
		return err
	}
	if err := s.store.Delete(id); err != nil {
		return err
	}
	s.log.Info("profile deleted", "id", id)
	if s.settings != nil {
		s.settings.forgetProfile(id)
	}
	return nil
}

// ErrAlreadyCurrent is returned when applying the profile that is already in effect.
var ErrAlreadyCurrent = errors.New("this profile is already the current configuration")

// ErrNeedsProfilesScreen is returned by QuickApply when the profile needs a
// choice that only the Profiles screen offers (monitor confirmation, partial
// apply).
var ErrNeedsProfilesScreen = errors.New("this profile needs your input on the Profiles screen")

// ApplyProfile applies a profile through the safe pipeline. assignments maps
// a saved monitor ID to the connected monitor the user picked for probable
// or ambiguous matches; anything unanswered stops the apply. allowPartial
// leaves out missing monitors the profile enables (never the primary).
func (s *ProfileService) ApplyProfile(ctx context.Context, id string, assignments map[string]string, allowPartial bool) (PendingChange, error) {
	e, err := s.byID(id)
	if err != nil {
		return PendingChange{}, err
	}
	if e.ReadOnly {
		return PendingChange{}, fmt.Errorf("%w (%s)", profiles.ErrReadOnly, e.Warning)
	}
	snap, err := s.snapshot(ctx)
	if err != nil {
		return PendingChange{}, err
	}
	p := e.Profile
	r := profiles.MatchProfile(p, snap)
	if r.NeedsChoice() {
		err := r.Resolve(func(mt profiles.Match) (*display.Monitor, error) {
			want := assignments[mt.Display.Monitor.ID]
			for i := range mt.Candidates {
				if mt.Candidates[i].ID == want {
					return &mt.Candidates[i], nil
				}
			}
			return nil, nil
		})
		if err != nil {
			return PendingChange{}, err
		}
	}
	d, skipped, err := profiles.Desired(p, r, allowPartial)
	if err != nil {
		return PendingChange{}, err
	}
	if len(profiles.Differences(p, r)) == 0 {
		return PendingChange{}, ErrAlreadyCurrent
	}
	steps := profiles.InputSteps(p, r)
	hooks, notes, err := s.inputs.profileHooks(steps)
	if err != nil {
		return PendingChange{}, err
	}
	s.log.Info("applying profile", "name", p.Name, "skipped", skipped, "inputs", notes)
	return s.changes.startWith(ctx, d, hooks, notes, len(steps))
}

// QuickApplyBlock says why v cannot be applied in one step from the tray, a
// hotkey or the quick switcher ("" when it can). It mirrors applyPlan in
// frontend/src/lib/profiles.ts.
func QuickApplyBlock(v ProfileView) string {
	switch {
	case v.ReadOnly:
		return "it was saved by a newer ScreenOps and is read-only"
	case v.MissingPrimary:
		return "its primary monitor is not connected"
	case len(v.MissingEnabled) > 0:
		return "not connected: " + strings.Join(v.MissingEnabled, ", ")
	case v.NeedsChoice:
		return "choose which connected monitor is which"
	}
	return ""
}

// Profile returns one profile with its compatibility against the connected
// monitors.
func (s *ProfileService) Profile(ctx context.Context, id string) (ProfileView, error) {
	e, err := s.byID(id)
	if err != nil {
		return ProfileView{}, err
	}
	snap, err := s.snapshot(ctx)
	if err != nil {
		return ProfileView{}, err
	}
	v := view(e, snap)
	if s.settings != nil {
		v.Favorite = slices.Contains(s.settings.Current().Favorites, v.ID)
	}
	reg, err := s.store.LoadRegistry()
	if err != nil {
		return ProfileView{}, err
	}
	nameInputs(&v, &reg)
	return v, nil
}

// QuickApply applies a profile without asking anything (tray, hotkeys, quick
// switcher). A profile that needs a choice is not applied: the error
// wraps ErrNeedsProfilesScreen with the reason, and the caller opens the
// Profiles screen.
func (s *ProfileService) QuickApply(ctx context.Context, id string) (PendingChange, error) {
	v, err := s.Profile(ctx, id)
	if err != nil {
		return PendingChange{}, err
	}
	if v.Current {
		return PendingChange{}, ErrAlreadyCurrent
	}
	if why := QuickApplyBlock(v); why != "" {
		return PendingChange{}, fmt.Errorf("%w (%s: %s)", ErrNeedsProfilesScreen, v.Name, why)
	}
	return s.ApplyProfile(ctx, id, nil, false)
}

// ExportProfiles asks where to save and exports the given profiles (all
// when ids is empty). It returns the path, or "" if the user cancelled.
func (s *ProfileService) ExportProfiles(ids []string) (string, error) {
	var ps []profiles.Profile
	if len(ids) == 0 {
		all, _, err := s.store.List()
		if err != nil {
			return "", err
		}
		for _, e := range all {
			ps = append(ps, e.Profile)
		}
	}
	for _, id := range ids {
		e, err := s.byID(id)
		if err != nil {
			return "", err
		}
		ps = append(ps, e.Profile)
	}
	if len(ps) == 0 {
		return "", errors.New("there are no profiles to export")
	}
	name := "screenops-profiles.json"
	if len(ps) == 1 {
		name = "screenops-" + safeFileName(ps[0].Name) + ".json"
	}
	path, err := s.pickSave(name)
	if err != nil || path == "" {
		return "", err
	}
	reg, err := s.store.LoadRegistry()
	if err != nil {
		return "", err
	}
	if err := profiles.WriteExport(path, profiles.BuildExport(ps, reg, time.Now())); err != nil {
		return "", err
	}
	s.log.Info("profiles exported", "count", len(ps), "path", path)
	return path, nil
}

func safeFileName(s string) string {
	return strings.Map(func(r rune) rune {
		if strings.ContainsRune(`<>:"/\|?*`, r) || r < 32 {
			return '-'
		}
		return r
	}, strings.TrimSpace(s))
}

// ImportPreview is what an import file contains and what it conflicts with.
type ImportPreview struct {
	Path      string   `json:"path"`
	Names     []string `json:"names"`
	Conflicts []string `json:"conflicts,omitempty"`
}

// PickImportFile asks for an export file and previews it; Path is "" if the
// user cancelled.
func (s *ProfileService) PickImportFile() (ImportPreview, error) {
	path, err := s.pickOpen()
	if err != nil || path == "" {
		return ImportPreview{}, err
	}
	ex, err := profiles.ReadExport(path)
	if err != nil {
		return ImportPreview{}, err
	}
	conf, err := s.store.Conflicts(ex)
	if err != nil {
		return ImportPreview{}, err
	}
	pv := ImportPreview{Path: path, Conflicts: conf}
	for _, p := range ex.Profiles {
		pv.Names = append(pv.Names, p.Name)
	}
	return pv, nil
}

// ImportFile imports a previewed file; policy is "" (fail on conflicts),
// "rename", "replace" or "skip".
func (s *ProfileService) ImportFile(path, policy string) ([]profiles.ImportResult, error) {
	ex, err := profiles.ReadExport(path)
	if err != nil {
		return nil, err
	}
	res, err := s.store.Import(ex, profiles.ConflictPolicy(policy), time.Now())
	s.log.Info("profiles imported", "path", path, "policy", policy, "results", len(res), "err", err)
	return res, err
}

// LayoutMonitor is one saved display, ready for the layout editor.
type LayoutMonitor struct {
	MonitorID   string  `json:"monitorId"`
	Label       string  `json:"label"`
	Status      string  `json:"status"` // exact | probable | ambiguous | missing
	Enabled     bool    `json:"enabled"`
	Primary     bool    `json:"primary"`
	Width       int     `json:"width"`
	Height      int     `json:"height"`
	RefreshHz   float64 `json:"refreshHz"`
	Orientation int     `json:"orientation"`
	X           int     `json:"x"`
	Y           int     `json:"y"`
	// Modes come from the connected monitor this display matches (exact, or
	// probable with one candidate); empty when it is missing or ambiguous,
	// so its mode cannot be changed in the editor.
	Modes []display.Mode `json:"modes"`
	// InputSource is the input the profile switches the monitor to; nil
	// leaves it alone. InputOptions are the inputs named on the Displays
	// screen, offered only while input switching is on.
	InputSource  *uint8        `json:"inputSource,omitempty"`
	InputOptions []InputOption `json:"inputOptions"`
}

// InputOption is a named input of a monitor.
type InputOption struct {
	Value uint8  `json:"value"`
	Name  string `json:"name"`
}

// ProfileLayout is a profile opened in the layout editor (offline: saving
// only writes the file).
type ProfileLayout struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	ReadOnly bool   `json:"readOnly"`
	// UnlistedPolicy: what happens to monitors the profile does not list.
	UnlistedPolicy string          `json:"unlistedPolicy"`
	Monitors       []LayoutMonitor `json:"monitors"`
}

// ProfileLayout opens a profile for editing.
func (s *ProfileService) ProfileLayout(ctx context.Context, id string) (ProfileLayout, error) {
	e, err := s.byID(id)
	if err != nil {
		return ProfileLayout{}, err
	}
	snap, err := s.snapshot(ctx)
	if err != nil {
		return ProfileLayout{}, err
	}
	p := e.Profile
	r := profiles.MatchProfile(p, snap)
	out := ProfileLayout{ID: p.ID, Name: p.Name, ReadOnly: e.ReadOnly, UnlistedPolicy: string(p.UnlistedPolicy), Monitors: []LayoutMonitor{}}
	var reg profiles.Registry
	inputsOn := s.settings != nil && s.settings.Current().ExperimentalInputSwitching
	if inputsOn {
		if reg, err = s.store.LoadRegistry(); err != nil {
			return ProfileLayout{}, err
		}
	}
	for _, mt := range r.Matches {
		d := mt.Display
		lm := LayoutMonitor{MonitorID: d.Monitor.ID, Label: displayName(d), Status: string(mt.Status), Enabled: d.Enabled, Primary: d.Primary, Modes: []display.Mode{},
			InputSource: d.InputSource, InputOptions: []InputOption{}}
		if k, ok := reg.Known(d.Monitor.ID); inputsOn && ok && !k.InputsUnsupported {
			for _, in := range k.Inputs {
				lm.InputOptions = append(lm.InputOptions, InputOption{Value: in.Value, Name: in.Name})
			}
		}
		present := mt.Monitor
		if present == nil && mt.Status == profiles.MatchProbable && len(mt.Candidates) == 1 {
			present = &mt.Candidates[0]
		}
		if present != nil && mt.Status != profiles.MatchAmbiguous {
			lm.Modes = present.AvailableModes
			if lm.Modes == nil {
				lm.Modes = []display.Mode{}
			}
		}
		switch {
		case d.Mode != nil:
			lm.Width, lm.Height, lm.RefreshHz = d.Mode.Width, d.Mode.Height, d.Mode.Refresh.Hz()
		case d.Monitor.NativeResolution != nil:
			lm.Width, lm.Height = d.Monitor.NativeResolution.Width, d.Monitor.NativeResolution.Height
		}
		if d.Orientation != nil {
			lm.Orientation = int(*d.Orientation)
		}
		if d.Position != nil {
			lm.X, lm.Y = d.Position.X, d.Position.Y
		}
		out.Monitors = append(out.Monitors, lm)
	}
	return out, nil
}

// SaveProfileLayout writes the edited layout into the profile. Windows is
// not touched.
func (s *ProfileService) SaveProfileLayout(id string, edits []profiles.DisplayEdit) error {
	e, err := s.byID(id)
	if err != nil {
		return err
	}
	p, err := e.Profile.WithLayout(edits, time.Now())
	if err != nil {
		return err
	}
	if err := s.store.Save(p); err != nil {
		return err
	}
	s.log.Info("profile layout edited", "name", p.Name, "id", p.ID)
	return nil
}

// CreateFromLayout saves a layout from the Displays editor (not applied yet)
// as a new profile. edits use the ids of the connected monitors.
func (s *ProfileService) CreateFromLayout(ctx context.Context, name, description, unlisted string, edits []profiles.DisplayEdit) (ProfileView, error) {
	snap, err := s.snapshot(ctx)
	if err != nil {
		return ProfileView{}, err
	}
	reg, err := s.store.LoadRegistry()
	if err != nil {
		return ProfileView{}, err
	}
	if reg.Observe(snap, time.Now()) {
		if err := s.store.SaveRegistry(reg); err != nil {
			return ProfileView{}, err
		}
	}
	base, err := profiles.FromSnapshot(snap, name, reg.Labels(), time.Now())
	if err != nil {
		return ProfileView{}, err
	}
	p, err := base.WithLayout(edits, time.Now())
	if err != nil {
		return ProfileView{}, err
	}
	p.Description = strings.TrimSpace(description)
	if unlisted != "" {
		p.UnlistedPolicy = profiles.UnlistedPolicy(unlisted)
	}
	if err := s.store.Save(p); err != nil {
		return ProfileView{}, err
	}
	s.log.Info("profile created from the editor", "name", p.Name, "id", p.ID)
	return view(profiles.Entry{Profile: p}, snap), nil
}

// CreateFromTemplate saves the layout built by the new-profile wizard.
// Edits list only the monitors the template's roles use;
// the connected monitors left out are not part of the profile, so unlisted
// (the template's policy) applies to them. Windows is not touched.
func (s *ProfileService) CreateFromTemplate(ctx context.Context, name, description, unlisted string, edits []profiles.DisplayEdit) (ProfileView, error) {
	snap, err := s.snapshot(ctx)
	if err != nil {
		return ProfileView{}, err
	}
	reg, err := s.store.LoadRegistry()
	if err != nil {
		return ProfileView{}, err
	}
	if reg.Observe(snap, time.Now()) {
		if err := s.store.SaveRegistry(reg); err != nil {
			return ProfileView{}, err
		}
	}
	ids := make([]string, 0, len(edits))
	for _, e := range edits {
		ids = append(ids, e.MonitorID)
	}
	base, err := profiles.FromMonitors(snap, ids, name, reg.Labels(), time.Now())
	if err != nil {
		return ProfileView{}, err
	}
	if unlisted != "" {
		base.UnlistedPolicy = profiles.UnlistedPolicy(unlisted)
	}
	p, err := base.WithLayout(edits, time.Now())
	if err != nil {
		return ProfileView{}, err
	}
	p.Description = strings.TrimSpace(description)
	if err := s.store.Save(p); err != nil {
		return ProfileView{}, err
	}
	s.log.Info("profile created from a template", "name", p.Name, "id", p.ID, "monitors", len(p.Displays))
	v := view(profiles.Entry{Profile: p}, snap)
	nameInputs(&v, &reg)
	return v, nil
}

// SavedPlacement is where a saved profile puts one monitor.
type SavedPlacement struct {
	MonitorID   string  `json:"monitorId"`
	X           int     `json:"x"`
	Y           int     `json:"y"`
	Width       int     `json:"width"` // unrotated mode
	Height      int     `json:"height"`
	RefreshHz   float64 `json:"refreshHz"`
	Orientation int     `json:"orientation"`
}

// SavedLayout is the enabled monitors of one saved profile.
type SavedLayout struct {
	Profile  string           `json:"profile"`
	Monitors []SavedPlacement `json:"monitors"`
}

// SavedLayouts returns the layouts of the saved profiles, most recently
// changed first, so the wizard can place a monitor that is off in Windows
// where the user had it. Unreadable profiles are
// skipped (ListProfiles reports them).
func (s *ProfileService) SavedLayouts() ([]SavedLayout, error) {
	all, _, err := s.store.List()
	if err != nil {
		return nil, err
	}
	slices.SortStableFunc(all, func(a, b profiles.Entry) int { return b.Profile.UpdatedAt.Compare(a.Profile.UpdatedAt) })
	out := []SavedLayout{}
	for _, e := range all {
		l := SavedLayout{Profile: e.Profile.Name, Monitors: []SavedPlacement{}}
		for _, d := range e.Profile.Displays {
			if !d.Enabled || d.Mode == nil || d.Position == nil {
				continue
			}
			o := 0
			if d.Orientation != nil {
				o = int(*d.Orientation)
			}
			l.Monitors = append(l.Monitors, SavedPlacement{MonitorID: d.Monitor.ID, X: d.Position.X, Y: d.Position.Y, Width: d.Mode.Width, Height: d.Mode.Height,
				RefreshHz: d.Mode.Refresh.Hz(), Orientation: o})
		}
		if len(l.Monitors) > 0 {
			out = append(out, l)
		}
	}
	return out, nil
}

// RenameMonitor sets a connected monitor's nickname; "" clears it.
// Profiles saved earlier keep the label they were saved with.
func (s *ProfileService) RenameMonitor(ctx context.Context, monitorID, nickname string) error {
	snap, err := s.snapshot(ctx)
	if err != nil {
		return err
	}
	reg, err := s.store.LoadRegistry()
	if err != nil {
		return err
	}
	reg.Observe(snap, time.Now())
	if _, err := reg.Rename(monitorID, nickname); err != nil {
		return err
	}
	if err := s.store.SaveRegistry(reg); err != nil {
		return err
	}
	s.log.Info("monitor renamed", "monitor", monitorID, "nickname", strings.TrimSpace(nickname))
	return nil
}

// MonitorNicknames maps monitor id → nickname for the UI.
func (s *ProfileService) MonitorNicknames() (map[string]string, error) {
	reg, err := s.store.LoadRegistry()
	if err != nil {
		return nil, err
	}
	return reg.Labels(), nil
}
