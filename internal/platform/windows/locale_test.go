//go:build windows

package windows

import "testing"

// Read-only: asks Windows for the user's display language.
func TestDisplayLanguage(t *testing.T) {
	lang, err := DisplayLanguage()
	if err != nil {
		t.Fatal(err)
	}
	if len(lang) < 2 {
		t.Fatalf("display language %q is not a BCP 47 name", lang)
	}
	t.Logf("display language: %s", lang)
}
