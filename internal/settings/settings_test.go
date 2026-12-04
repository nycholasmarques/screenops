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
		{Theme: "blue", ConfirmTimeoutSeconds: 15},
		{Theme: ThemeDark, ConfirmTimeoutSeconds: 4},
		{Theme: ThemeDark, ConfirmTimeoutSeconds: 61},
		{Theme: ThemeDark, ConfirmTimeoutSeconds: 15, Favorites: []string{"a", "a"}},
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
	for _, body := range []string{"{", `{"schemaVersion":2,"theme":"dark","confirmTimeoutSeconds":15}`, `{"schemaVersion":1,"theme":"dark","confirmTimeoutSeconds":1}`} {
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
