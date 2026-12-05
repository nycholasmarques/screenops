package services

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"testing"

	"github.com/nycholasmarques/screenops/internal/display"
	"github.com/nycholasmarques/screenops/internal/recovery"
)

type fakeAPIError struct{}

func (fakeAPIError) Error() string { return "SetDisplayConfig failed: ERROR_INVALID_PARAMETER (87)" }
func (fakeAPIError) APICall() (api, code string) {
	return "SetDisplayConfig", "ERROR_INVALID_PARAMETER (87)"
}

func TestDescribe(t *testing.T) {
	win := fmt.Errorf("windows rejected the configuration: %w", fakeAPIError{})
	d := Describe(win)
	if d.API != "SetDisplayConfig" || d.Kind != KindWindowsRefused || d.Code == "" || d.Action == "" || d.What == "" {
		t.Fatalf("win32 error: %+v", d)
	}
	d = Describe(fmt.Errorf("%w: gap", display.ErrInvalidChange))
	if d.API != "" || d.Action == "" || d.Kind != "invalid-change" {
		t.Fatalf("rule error: %+v", d)
	}
	if d := Describe(recovery.ErrBusy); d.Action == "" {
		t.Fatalf("busy: %+v", d)
	}
	if d := Describe(fmt.Errorf("plain")); d.Action != "" || d.What != "plain" || d.Kind != KindOther {
		t.Fatalf("unknown: %+v", d)
	}
	// Kinds are unique: the GUI keys its translations on them.
	seen := map[string]bool{KindWindowsRefused: true, KindOther: true}
	for _, a := range actions {
		if a.kind == "" || seen[a.kind] {
			t.Fatalf("kind %q missing or repeated", a.kind)
		}
		seen[a.kind] = true
	}
	var back ErrorInfo
	if err := json.Unmarshal(MarshalError(win), &back); err != nil || back.API != "SetDisplayConfig" {
		t.Fatalf("marshal: %+v %v", back, err)
	}
}

// The GUI translates errors by kind (frontend/src/lib/errors.ts); a kind
// missing there would show Go's English text as the message.
func TestFrontendTranslatesEveryErrorKind(t *testing.T) {
	src, err := os.ReadFile(filepath.Join("..", "frontend", "src", "lib", "errors.ts"))
	if err != nil {
		t.Fatal(err)
	}
	kinds := []string{KindWindowsRefused}
	for _, a := range actions {
		kinds = append(kinds, a.kind)
	}
	for _, k := range kinds {
		quoted := regexp.MustCompile(`(?m)^\s*"?` + regexp.QuoteMeta(k) + `"?: \{ title:`)
		if !quoted.Match(src) {
			t.Errorf("frontend/src/lib/errors.ts has no translation for kind %q", k)
		}
	}
}
