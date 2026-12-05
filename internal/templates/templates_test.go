package templates

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestBuiltinCatalog(t *testing.T) {
	b, err := Builtin()
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, e := range b {
		got = append(got, e.ID)
		if e.Source != SourceBuiltin || e.Path != "" {
			t.Fatalf("%s: %+v", e.ID, e)
		}
		// Nothing that identifies a monitor or a person.
		for _, s := range e.Slots {
			for _, word := range []string{"Alpha", "Beta", "Gamma", "ALP", "BTA", "GMA"} {
				if strings.Contains(s.Label+s.Device+e.Name+e.Description, word) {
					t.Fatalf("%s mentions %q", e.ID, word)
				}
			}
		}
	}
	want := "desktop-2 work-2 console-2 desktop-3 work-3 console-3 hybrid-3"
	if strings.Join(got, " ") != want {
		t.Fatalf("got %v", got)
	}
	// A three-monitor desk with a shared console and work laptop maps onto the 3-monitor templates.
	hybrid := b[6]
	if hybrid.Slots[0].Enabled || hybrid.Slots[1].Enabled || !hybrid.Slots[2].Primary {
		t.Fatalf("hybrid: %+v", hybrid.Slots)
	}
}

func TestSortForMonitorCount(t *testing.T) {
	b, _ := Builtin()
	s := SortFor(b, 3)
	if s[0].ID != "desktop-3" || s[3].ID != "hybrid-3" || s[4].ID != "desktop-2" {
		t.Fatalf("%v", ids(s))
	}
	if b[0].ID != "desktop-2" {
		t.Fatal("SortFor must not change its input")
	}
}

func ids(es []Entry) []string {
	var out []string
	for _, e := range es {
		out = append(out, e.ID)
	}
	return out
}

const good = `{"kind":"screenops-template","schemaVersion":1,"id":"gaming-1","name":"Gaming","unlistedPolicy":"disable",
 "slots":[{"role":"main","label":"Main","enabled":true,"primary":true,"device":"this-pc"}]}`

func TestValidate(t *testing.T) {
	if _, err := Parse([]byte(good)); err != nil {
		t.Fatal(err)
	}
	bad := map[string]string{
		"kind":          `"kind":"screenops-template"`,
		"id":            `"id":"gaming-1"`,
		"primary off":   `"enabled":true,"primary":true`,
		"device on":     `"device":"this-pc"`,
		"policy":        `"unlistedPolicy":"disable"`,
		"unknown field": `"name":"Gaming"`,
	}
	repl := map[string]string{
		"kind":          `"kind":"screenops-profiles"`,
		"id":            `"id":"Gaming 1"`,
		"primary off":   `"enabled":false,"primary":true`,
		"device on":     `"device":"Console"`,
		"policy":        `"unlistedPolicy":"keep"`,
		"unknown field": `"name":"Gaming","colour":"red"`,
	}
	for name, from := range bad {
		_, err := Parse([]byte(strings.Replace(good, from, repl[name], 1)))
		if !errors.Is(err, ErrInvalid) {
			t.Errorf("%s: %v", name, err)
		}
	}
	two := strings.Replace(good, `]}`, `,{"role":"main","label":"Again","enabled":true,"device":"this-pc"}]}`, 1)
	if _, err := Parse([]byte(two)); !errors.Is(err, ErrInvalid) {
		t.Errorf("duplicate role: %v", err)
	}
	newer := strings.Replace(good, `"schemaVersion":1`, `"schemaVersion":2,"future":true`, 1)
	if _, err := Parse([]byte(newer)); !errors.Is(err, ErrNewerSchema) {
		t.Errorf("newer: %v", err)
	}
	if _, err := Parse([]byte(`{"kind":` + strings.Repeat(" ", MaxFileSize) + `}`)); !errors.Is(err, ErrInvalid) {
		t.Errorf("too large: %v", err)
	}
}

func TestLoadUserFolder(t *testing.T) {
	dir := t.TempDir()
	write := func(name, s string) {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(s), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write("a-gaming.json", good)
	write("b-broken.json", `{not json`)
	write("c-clash.json", strings.Replace(good, "gaming-1", "work-3", 1))
	write("d-same-id.json", good)
	write("notes.txt", "ignored")
	c, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	last := c.Templates[len(c.Templates)-1]
	if last.ID != "gaming-1" || last.Source != SourceUser || last.Path == "" || len(c.Templates) != 8 {
		t.Fatalf("templates: %v", ids(c.Templates))
	}
	if len(c.Problems) != 3 {
		t.Fatalf("problems: %+v", c.Problems)
	}
	for _, p := range c.Problems {
		if p.Reason == "" || p.Path == "" {
			t.Fatalf("%+v", p)
		}
	}
	// No folder yet: only the built-in templates, no error.
	c, err = Load(filepath.Join(dir, "missing"))
	if err != nil || len(c.Templates) != 7 || len(c.Problems) != 0 {
		t.Fatalf("%+v %v", c, err)
	}
}

func TestSaveUser(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "templates") // created on first save
	tp, _ := Parse([]byte(good))
	tp.Name = "Mesa à noite!"
	p1, err := SaveUser(dir, tp)
	if err != nil || filepath.Base(p1) != "mesa-noite.json" {
		t.Fatalf("%s %v", p1, err)
	}
	if _, err := SaveUser(dir, tp); !errors.Is(err, ErrNameTaken) {
		t.Fatalf("same name: %v", err)
	}
	tp.Name = "Desktop" // built-in name
	if _, err := SaveUser(dir, tp); !errors.Is(err, ErrNameTaken) {
		t.Fatalf("built-in name: %v", err)
	}
	tp.Name = "Híbrido" // a built-in's Portuguese name
	if _, err := SaveUser(dir, tp); !errors.Is(err, ErrNameTaken) {
		t.Fatalf("translated built-in name: %v", err)
	}
	tp.Name = "Mesa-noite"
	p2, err := SaveUser(dir, tp)
	if err != nil || filepath.Base(p2) != "mesa-noite-2.json" {
		t.Fatalf("%s %v", p2, err)
	}
	c, err := Load(dir)
	if err != nil || len(c.Templates) != 9 || len(c.Problems) != 0 {
		t.Fatalf("%+v %v", c, err)
	}
	tp.Name, tp.Slots[0].Primary = "Broken", false
	if _, err := SaveUser(dir, tp); !errors.Is(err, ErrInvalid) {
		t.Fatalf("invalid: %v", err)
	}
	if IDFor("çã") != "template" || IDFor("  Work  PC ") != "work-pc" {
		t.Fatal(IDFor("çã"), IDFor("  Work  PC "))
	}
}

func TestBuiltinTranslations(t *testing.T) {
	b, err := Builtin()
	if err != nil {
		t.Fatal(err)
	}
	names := map[string]string{}
	for _, e := range b {
		if _, ok := e.Translations["pt-BR"]; !ok {
			t.Fatalf("%s has no pt-BR text", e.ID)
		}
		pt := e.Localized("pt-BR")
		if pt.Translations != nil || pt.Name == "" || pt.Description == e.Description {
			t.Fatalf("%s localized: %+v", e.ID, pt)
		}
		for i, s := range pt.Slots {
			if s.Label == e.Slots[i].Label || s.Role != e.Slots[i].Role {
				t.Fatalf("%s slot %s: %+v", e.ID, s.Role, s)
			}
			if e.Slots[i].Device == "Work computer" && s.Device != "Computador do trabalho" {
				t.Fatalf("%s device: %q", e.ID, s.Device)
			}
			if e.Slots[i].ShowsThisPC() != s.ShowsThisPC() {
				t.Fatalf("%s: this-pc must not be translated", e.ID)
			}
		}
		names[e.ID] = pt.Name
		// The English text and the original are untouched.
		if en := e.Localized("en"); en.Name != e.Name || en.Translations != nil || e.Slots[0].Label == pt.Slots[0].Label {
			t.Fatalf("%s en: %+v", e.ID, en)
		}
	}
	if names["work-3"] != "Trabalho" || names["hybrid-3"] != "Híbrido" || names["desktop-2"] != "Desktop" || names["console-3"] != "Console" {
		t.Fatalf("names: %v", names)
	}
}

func TestTranslationValidation(t *testing.T) {
	base, err := Parse([]byte(good))
	if err != nil {
		t.Fatal(err)
	}
	labels := map[string]string{}
	for _, s := range base.Slots {
		labels[s.Role] = "Monitor " + s.Role
	}
	for name, tr := range map[string]Translation{
		"missing label":  {Name: "Jogos", Labels: map[string]string{}},
		"empty name":     {Name: " ", Labels: labels},
		"unknown device": {Name: "Jogos", Labels: labels, Devices: map[string]string{"Toaster": "Torradeira"}},
		"this-pc device": {Name: "Jogos", Labels: labels, Devices: map[string]string{DeviceThisPC: "este PC"}},
	} {
		tp := base
		tp.Translations = map[string]Translation{"pt-BR": tr}
		if err := tp.Validate(); !errors.Is(err, ErrInvalid) {
			t.Errorf("%s: %v", name, err)
		}
	}
	ok := base
	ok.Translations = map[string]Translation{"pt-BR": {Name: "Jogos", Labels: labels}}
	if err := ok.Validate(); err != nil {
		t.Fatal(err)
	}

	// A user file with translations is not used (1.0 could not read it).
	dir := t.TempDir()
	withTr := strings.Replace(good, `"slots"`, `"translations": {"pt-BR": {"name": "Jogos", "labels": {"main": "Principal"}}}, "slots"`, 1)
	if err := os.WriteFile(filepath.Join(dir, "x.json"), []byte(withTr), 0o600); err != nil {
		t.Fatal(err)
	}
	c, err := Load(dir)
	if err != nil || len(c.Problems) != 1 || c.Problems[0].Reason != "translations are only for built-in templates" || len(c.Templates) != 7 {
		t.Fatalf("%+v %v", c.Problems, err)
	}
}
