package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nycholasmarques/screenops/internal/templates"
)

func TestTemplateList(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "broken.json"), []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	var b bytes.Buffer
	if err := cmdTemplate(&b, dir, false, []string{"list"}); err != nil {
		t.Fatal(err)
	}
	out := b.String()
	for _, want := range []string{"hybrid-3", "Work computer (off in Windows)", "not used: ", "broken.json"} {
		if !strings.Contains(out, want) {
			t.Fatalf("missing %q in:\n%s", want, out)
		}
	}
	b.Reset()
	if err := cmdTemplate(&b, dir, true, []string{"list"}); err != nil {
		t.Fatal(err)
	}
	var c templates.Catalog
	if err := json.Unmarshal(b.Bytes(), &c); err != nil || len(c.Templates) != 7 || len(c.Problems) != 1 {
		t.Fatalf("%+v %v", c, err)
	}
	if err := cmdTemplate(&b, dir, false, nil); !errors.Is(err, errUsage) {
		t.Fatalf("usage: %v", err)
	}
}
