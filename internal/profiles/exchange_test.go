package profiles

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func seed(t *testing.T, s Store, names ...string) []Profile {
	t.Helper()
	var out []Profile
	for _, n := range names {
		p, err := FromSnapshot(refSnap(), n, nil, t0)
		if err != nil {
			t.Fatal(err)
		}
		if err := s.Save(p); err != nil {
			t.Fatal(err)
		}
		out = append(out, p)
	}
	return out
}

// Export → delete → import restores identical profiles.
func TestExportDeleteImportRoundTrip(t *testing.T) {
	s := Store{Dir: t.TempDir()}
	ps := seed(t, s, "Desktop", "Work")
	reg, _ := s.LoadRegistry()
	reg.Observe(refSnap(), t0)
	if _, err := reg.Rename(ps[0].Displays[1].Monitor.ID, "Vertical"); err != nil {
		t.Fatal(err)
	}
	if err := s.SaveRegistry(reg); err != nil {
		t.Fatal(err)
	}
	before := map[string][]byte{}
	for _, p := range ps {
		before[p.ID], _ = os.ReadFile(s.profilePath(p.ID))
	}

	file := filepath.Join(t.TempDir(), "export.json")
	if err := WriteExport(file, BuildExport(ps, reg, t0)); err != nil {
		t.Fatal(err)
	}
	for _, p := range ps {
		if err := s.Delete(p.ID); err != nil {
			t.Fatal(err)
		}
	}
	os.Remove(s.registryPath())

	ex, err := ReadExport(file)
	if err != nil {
		t.Fatal(err)
	}
	res, err := s.Import(ex, ConflictFail, t0)
	if err != nil || len(res) != 2 || res[0].Action != "added" {
		t.Fatalf("import: %+v %v", res, err)
	}
	for id, want := range before {
		if got, _ := os.ReadFile(s.profilePath(id)); string(got) != string(want) {
			t.Fatalf("profile %s differs after round trip:\n%s\nwant:\n%s", id, got, want)
		}
	}
	reg2, _ := s.LoadRegistry()
	if k, err := reg2.Find("Vertical"); err != nil || k.Ref.ID != ps[0].Displays[1].Monitor.ID {
		t.Fatalf("nickname must come back with the export: %v", err)
	}
}

func TestImportConflicts(t *testing.T) {
	s := Store{Dir: t.TempDir()}
	ps := seed(t, s, "Desktop")
	ex := BuildExport(ps, Registry{}, t0)

	if _, err := s.Import(ex, ConflictFail, t0); !errors.Is(err, ErrConflict) {
		t.Fatalf("want ErrConflict, got %v", err)
	}
	if res, err := s.Import(ex, ConflictSkip, t0); err != nil || res[0].Action != "skipped" {
		t.Fatalf("skip: %+v %v", res, err)
	}
	res, err := s.Import(ex, ConflictRename, t0)
	if err != nil || res[0].Action != "renamed" || res[0].Name != "Desktop (2)" || res[0].ID == ps[0].ID {
		t.Fatalf("rename: %+v %v", res, err)
	}

	// Same name, different id → replace deletes the old one.
	other := ps[0]
	other.ID = NewID()
	other.Description = "imported"
	res, err = s.Import(BuildExport([]Profile{other}, Registry{}, t0), ConflictReplace, t0)
	if err != nil || res[0].Action != "replaced" {
		t.Fatalf("replace: %+v %v", res, err)
	}
	all, _, _ := s.List()
	if len(all) != 2 { // "Desktop" (replaced) + "Desktop (2)"
		t.Fatalf("want 2 profiles, got %d", len(all))
	}
	if e, err := s.Find("Desktop"); err != nil || e.Profile.ID != other.ID || e.Profile.Description != "imported" {
		t.Fatalf("replaced profile: %+v %v", e.Profile, err)
	}
}

func TestReadExportRejectsOtherFiles(t *testing.T) {
	dir := t.TempDir()
	bad := filepath.Join(dir, "x.json")
	os.WriteFile(bad, []byte(`{"schemaVersion":1,"kind":"something-else","profiles":[]}`), 0o600)
	if _, err := ReadExport(bad); !errors.Is(err, ErrInvalidProfile) {
		t.Fatalf("wrong kind: %v", err)
	}
	future := filepath.Join(dir, "f.json")
	os.WriteFile(future, []byte(`{"schemaVersion":9,"kind":"screenops-profiles","profiles":[]}`), 0o600)
	if _, err := ReadExport(future); !errors.Is(err, ErrReadOnly) {
		t.Fatalf("newer schema: %v", err)
	}
	invalid := filepath.Join(dir, "i.json")
	os.WriteFile(invalid, []byte(`{"schemaVersion":1,"kind":"screenops-profiles","profiles":[{"name":"x"}]}`), 0o600)
	if _, err := ReadExport(invalid); !errors.Is(err, ErrInvalidProfile) {
		t.Fatalf("invalid profile: %v", err)
	}
}
