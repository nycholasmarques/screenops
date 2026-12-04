package profiles

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/nycholasmarques/screenops/internal/display"
	"github.com/nycholasmarques/screenops/internal/display/displaytest"
)

var t0 = time.Date(2026, 12, 2, 15, 0, 0, 0, time.UTC)

func refSnap() display.Snapshot {
	prov := &displaytest.Provider{Snap: display.Snapshot{Monitors: displaytest.ReferenceSetup()}}
	s, err := display.NewManager(prov).Snapshot(context.Background())
	if err != nil {
		panic(err)
	}
	return s
}

func byMfg(t *testing.T, p Profile, mfg string) Display {
	t.Helper()
	for _, d := range p.Displays {
		if d.Monitor.Identity.ManufacturerID == mfg {
			return d
		}
	}
	t.Fatalf("%s not in profile", mfg)
	return Display{}
}

func TestFromSnapshot(t *testing.T) {
	p, err := FromSnapshot(refSnap(), " Desktop ", map[string]string{}, t0)
	if err != nil {
		t.Fatal(err)
	}
	if p.Name != "Desktop" || p.UnlistedPolicy != UnlistedPreserve || !validID(p.ID) || p.SchemaVersion != SchemaVersion {
		t.Fatalf("header: %+v", p)
	}
	alpha, beta, gamma := byMfg(t, p, "ALP"), byMfg(t, p, "BTA"), byMfg(t, p, "GMA")
	if !alpha.Primary || *alpha.Position != (display.Point{}) {
		t.Fatalf("primary must be at 0,0: %+v", alpha)
	}
	if !beta.Enabled || *beta.Orientation != 90 || beta.Mode.Width != 3440 || beta.Mode.Height != 1440 || *beta.Position != (display.Point{X: -1440, Y: -1165}) {
		t.Fatalf("Beta: %+v %+v", beta, beta.Mode)
	}
	if gamma.Enabled || gamma.Mode != nil || gamma.Position != nil {
		t.Fatalf("detected-disabled Gamma must be stored as disabled without a mode: %+v", gamma)
	}
	if beta.Monitor.Identity.SerialString == "" && beta.Monitor.Identity.SerialNumber == 0 && beta.Monitor.Identity.DevicePath == "" {
		t.Fatal("fingerprint missing")
	}
}

func TestFromSnapshotRefusesAmbiguous(t *testing.T) {
	s := refSnap()
	s.Monitors[1].Ambiguous = true
	if _, err := FromSnapshot(s, "x", nil, t0); !errors.Is(err, ErrInvalidProfile) {
		t.Fatalf("want ErrInvalidProfile, got %v", err)
	}
}

func TestValidate(t *testing.T) {
	good, err := FromSnapshot(refSnap(), "ok", nil, t0)
	if err != nil {
		t.Fatal(err)
	}
	o45 := display.Orientation(45)
	cases := map[string]func(p *Profile){
		"empty name":      func(p *Profile) { p.Name = "  " },
		"bad id":          func(p *Profile) { p.ID = "nope" },
		"bad policy":      func(p *Profile) { p.UnlistedPolicy = "drop" },
		"no displays":     func(p *Profile) { p.Displays = nil },
		"duplicate":       func(p *Profile) { p.Displays = append(p.Displays, p.Displays[0]) },
		"no primary":      func(p *Profile) { p.Displays[0].Primary = false },
		"two primaries":   func(p *Profile) { p.Displays[1].Primary = true },
		"bad orientation": func(p *Profile) { p.Displays[1].Orientation = &o45 },
		"disabled primary": func(p *Profile) {
			p.Displays[0].Enabled = false
		},
	}
	for name, mutate := range cases {
		p := good
		p.Displays = append([]Display(nil), good.Displays...)
		mutate(&p)
		if err := p.Validate(); !errors.Is(err, ErrInvalidProfile) {
			t.Errorf("%s: want ErrInvalidProfile, got %v", name, err)
		}
	}
}

func TestStoreRoundTripFindDelete(t *testing.T) {
	s := Store{Dir: t.TempDir()}
	p, _ := FromSnapshot(refSnap(), "Desktop", nil, t0)
	if err := s.Save(p); err != nil {
		t.Fatal(err)
	}
	w, _ := FromSnapshot(refSnap(), "Work", nil, t0)
	if err := s.Save(w); err != nil {
		t.Fatal(err)
	}
	dup, _ := FromSnapshot(refSnap(), "desktop", nil, t0)
	if err := s.Save(dup); !errors.Is(err, ErrInvalidProfile) {
		t.Fatalf("duplicate name (case-insensitive) must be refused, got %v", err)
	}

	all, bad, err := s.List()
	if err != nil || len(bad) != 0 || len(all) != 2 || all[0].Profile.Name != "Desktop" {
		t.Fatalf("list: %v %v %v", all, bad, err)
	}
	got, err := s.Find("DESKTOP")
	if err != nil || got.Profile.ID != p.ID {
		t.Fatalf("find by name: %v", err)
	}
	if got, err := s.Find(w.ID[:8]); err != nil || got.Profile.ID != w.ID {
		t.Fatalf("find by id prefix: %v", err)
	}
	if _, err := s.Find("nothing"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("want ErrNotFound, got %v", err)
	}
	if got.Profile.Displays[1].Mode.Refresh != p.Displays[1].Mode.Refresh {
		t.Fatal("refresh must round-trip exactly")
	}

	if err := s.Delete(p.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Find("Desktop"); !errors.Is(err, ErrNotFound) {
		t.Fatal("deleted profile still found")
	}
	if err := s.Delete(p.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("second delete: %v", err)
	}
}

// A corrupt file is reported, the others still load, .bak stays.
func TestCorruptProfileKeepsOthersAndBackup(t *testing.T) {
	s := Store{Dir: t.TempDir()}
	a, _ := FromSnapshot(refSnap(), "A", nil, t0)
	b, _ := FromSnapshot(refSnap(), "B", nil, t0)
	if err := s.Save(a); err != nil {
		t.Fatal(err)
	}
	a.Description = "edited"
	if err := s.Save(a); err != nil { // creates a.json.bak
		t.Fatal(err)
	}
	if err := s.Save(b); err != nil {
		t.Fatal(err)
	}
	path := s.profilePath(a.ID)
	bak, _ := os.ReadFile(path + ".bak")
	if err := os.WriteFile(path, []byte(`{"schemaVersion":1,"id":`), 0o600); err != nil {
		t.Fatal(err)
	}
	all, bad, err := s.List()
	if err != nil || len(all) != 1 || all[0].Profile.Name != "B" || len(bad) != 1 || bad[0].Path != path {
		t.Fatalf("list after corruption: %v %v %v", all, bad, err)
	}
	if now, _ := os.ReadFile(path + ".bak"); string(now) != string(bak) || !strings.Contains(string(bak), `"name": "A"`) {
		t.Fatal(".bak must stay intact")
	}
}

func TestNewerSchemaIsReadOnly(t *testing.T) {
	s := Store{Dir: t.TempDir()}
	p, _ := FromSnapshot(refSnap(), "Future", nil, t0)
	if err := s.Save(p); err != nil {
		t.Fatal(err)
	}
	path := s.profilePath(p.ID)
	data, _ := os.ReadFile(path)
	future := strings.Replace(string(data), `"schemaVersion": 1`, `"schemaVersion": 99`, 1)
	future = strings.Replace(future, `"name": "Future"`, `"name": "Future", "newField": [1, 2]`, 1)
	if err := os.WriteFile(path, []byte(future), 0o600); err != nil {
		t.Fatal(err)
	}
	e, err := s.Find("Future")
	if err != nil || !e.ReadOnly || e.Warning == "" {
		t.Fatalf("want a read-only entry: %+v %v", e, err)
	}
	p.Description = "overwrite attempt"
	if err := s.Save(p); !errors.Is(err, ErrReadOnly) {
		t.Fatalf("want ErrReadOnly, got %v", err)
	}
	if now, _ := os.ReadFile(path); string(now) != future {
		t.Fatal("a newer-schema file must never be overwritten")
	}
}

func TestOlderOrMissingSchema(t *testing.T) {
	s := Store{Dir: t.TempDir()}
	dir := s.profilesDir()
	os.MkdirAll(dir, 0o700)
	id := NewID()
	os.WriteFile(filepath.Join(dir, id+".json"), []byte(`{"id":"`+id+`","name":"x"}`), 0o600)
	_, bad, err := s.List()
	if err != nil || len(bad) != 1 || !strings.Contains(bad[0].Err.Error(), "schemaVersion") {
		t.Fatalf("missing schemaVersion must be reported: %v %v", bad, err)
	}
	if _, err := migrate(nil, 0); err == nil {
		t.Fatal("unknown migration must fail")
	}
}

func TestRegistry(t *testing.T) {
	s := Store{Dir: t.TempDir()}
	r, err := s.LoadRegistry()
	if err != nil || len(r.Monitors) != 0 {
		t.Fatalf("empty registry: %v %v", r, err)
	}
	if !r.Observe(refSnap(), t0) || len(r.Monitors) != 3 {
		t.Fatalf("observe: %+v", r.Monitors)
	}
	beta := byMfg(t, Profile{Displays: []Display{{Monitor: r.Monitors[0].Ref}, {Monitor: r.Monitors[1].Ref}, {Monitor: r.Monitors[2].Ref}}}, "BTA")
	if _, err := r.Rename(beta.Monitor.ID, "Vertical"); err != nil {
		t.Fatal(err)
	}
	if _, err := r.Rename("GMA", "vertical"); err == nil {
		t.Fatal("duplicate nickname must be refused")
	}
	if k, err := r.Find("VERTICAL"); err != nil || k.Ref.ID != beta.Monitor.ID {
		t.Fatalf("find by nickname: %v", err)
	}
	if err := s.SaveRegistry(r); err != nil {
		t.Fatal(err)
	}
	later := t0.Add(time.Hour)
	r2, err := s.LoadRegistry()
	if err != nil {
		t.Fatal(err)
	}
	r2.Observe(refSnap(), later)
	k, _ := r2.Find("Vertical")
	if k.Nickname != "Vertical" || !k.FirstSeen.Equal(t0) || !k.LastSeen.Equal(later) {
		t.Fatalf("nickname/first seen must survive, last seen must move: %+v", k)
	}
	if r2.Labels()[beta.Monitor.ID] != "Vertical" {
		t.Fatal("labels")
	}
}
