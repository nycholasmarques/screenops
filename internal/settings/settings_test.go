package settings

import (
	"errors"
	"os"
	"testing"
)

func TestLoadMissingIsDefault(t *testing.T) {
	s := Store{Dir: t.TempDir()}
	v, err := s.Load()
	if err != nil {
		t.Fatal(err)
	}
	if v.Theme != ThemeDark || v.ConfirmTimeoutSeconds != 15 || v.Favorites == nil {
		t.Fatalf("defaults: %+v", v)
	}
}

func TestSaveLoadRoundTrip(t *testing.T) {
	s := Store{Dir: t.TempDir()}
	in := Settings{Theme: ThemeSystem, ConfirmTimeoutSeconds: 30, Favorites: []string{"a", "b"}}
	if err := s.Save(in); err != nil {
		t.Fatal(err)
	}
	out, err := s.Load()
	if err != nil {
		t.Fatal(err)
	}
	if out.Theme != ThemeSystem || out.ConfirmTimeoutSeconds != 30 || len(out.Favorites) != 2 || out.SchemaVersion != SchemaVersion {
		t.Fatalf("round trip: %+v", out)
	}
}

func TestValidateRejects(t *testing.T) {
	cases := []Settings{
		{Theme: "blue", Language: LanguageSystem, ConfirmTimeoutSeconds: 15},
		{Theme: ThemeDark, Language: LanguageSystem, ConfirmTimeoutSeconds: 4},
		{Theme: ThemeDark, Language: LanguageSystem, ConfirmTimeoutSeconds: 61},
		{Theme: ThemeDark, Language: LanguageSystem, ConfirmTimeoutSeconds: 15, Favorites: []string{"a", "a"}},
		{Theme: ThemeDark, Language: "pt-PT", ConfirmTimeoutSeconds: 15},
		{Theme: ThemeDark, Language: "", ConfirmTimeoutSeconds: 15},
	}
	for _, c := range cases {
		if err := c.Validate(); !errors.Is(err, ErrInvalid) {
			t.Errorf("%+v: want ErrInvalid, got %v", c, err)
		}
	}
	if err := (Store{Dir: t.TempDir()}).Save(cases[1]); !errors.Is(err, ErrInvalid) {
		t.Fatalf("Save must validate: %v", err)
	}
}

func TestLoadReportsBadFiles(t *testing.T) {
	s := Store{Dir: t.TempDir()}
	for _, body := range []string{"{", `{"schemaVersion":2,"theme":"dark","confirmTimeoutSeconds":15}`, `{"schemaVersion":1,"theme":"dark","confirmTimeoutSeconds":1}`, `{"schemaVersion":1,"theme":"dark","language":"fr","confirmTimeoutSeconds":15}`} {
		os.WriteFile(s.Path(), []byte(body), 0o600)
		if _, err := s.Load(); err == nil {
			t.Errorf("%s: want an error, not silent defaults", body)
		}
	}
}

func TestWithoutMissing(t *testing.T) {
	v := Settings{Favorites: []string{"a", "gone", "b"}}
	if !v.WithoutMissing(func(id string) bool { return id != "gone" }) || len(v.Favorites) != 2 {
		t.Fatalf("got %v", v.Favorites)
	}
}

func TestQuitOnCloseDefaultsToTray(t *testing.T) {
	if Default().QuitOnClose {
		t.Fatal("closing the window must hide it to the tray by default")
	}
}

// A settings.json written by v1.0 has no language field; it must load, as
// automatic, and v1.0 must still read a file that has one (it ignores unknown
// fields, see internal/compat).
func TestLanguageMissingReadsAsSystem(t *testing.T) {
	s := Store{Dir: t.TempDir()}
	if err := os.WriteFile(s.Path(), []byte(`{"schemaVersion":1,"theme":"light","confirmTimeoutSeconds":20,"favorites":[]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	v, err := s.Load()
	if err != nil {
		t.Fatal(err)
	}
	if v.Language != LanguageSystem || v.Theme != ThemeLight {
		t.Fatalf("got %+v", v)
	}
	if Default().Language != LanguageSystem {
		t.Fatal("default language must be automatic")
	}
}

func TestLanguageRoundTrip(t *testing.T) {
	s := Store{Dir: t.TempDir()}
	in := Default()
	in.Language = LanguagePortugueseBR
	if err := s.Save(in); err != nil {
		t.Fatal(err)
	}
	out, err := s.Load()
	if err != nil || out.Language != LanguagePortugueseBR {
		t.Fatalf("got %q, %v", out.Language, err)
	}
}

func TestResolveLanguage(t *testing.T) {
	cases := []struct {
		setting Language
		display string
		want    Language
	}{
		{LanguageSystem, "pt-BR", LanguagePortugueseBR},
		{LanguageSystem, "pt-PT", LanguagePortugueseBR},
		{LanguageSystem, "PT", LanguagePortugueseBR},
		{LanguageSystem, "en-US", LanguageEnglish},
		{LanguageSystem, "es-ES", LanguageEnglish},
		{LanguageSystem, "", LanguageEnglish},
		{LanguageEnglish, "pt-BR", LanguageEnglish},
		{LanguagePortugueseBR, "en-US", LanguagePortugueseBR},
	}
	for _, c := range cases {
		if got := ResolveLanguage(c.setting, c.display); got != c.want {
			t.Errorf("ResolveLanguage(%q, %q) = %q, want %q", c.setting, c.display, got, c.want)
		}
	}
}
