package main

import "testing"

func TestNativeTextsParity(t *testing.T) {
	en := nativeTexts["en"]
	for lang, texts := range nativeTexts {
		if len(texts) != len(en) {
			t.Errorf("%s has %d texts, en has %d", lang, len(texts), len(en))
		}
		for k := range en {
			if texts[k] == "" {
				t.Errorf("%s: text %d missing", lang, k)
			}
		}
	}
	if len(en) != int(textSwitcherTitle)+1 {
		t.Errorf("en has %d texts, want one per key", len(en))
	}
}

func TestTextFollowsLanguage(t *testing.T) {
	defer func(f func() string) { uiLanguage = f }(uiLanguage)
	uiLanguage = func() string { return "pt-BR" }
	if got := text(textSwitcherTitle); got != "ScreenOps — trocar de perfil" {
		t.Fatalf("pt-BR: %q", got)
	}
	uiLanguage = func() string { return "en" }
	if got := text(textSwitcherTitle); got != "ScreenOps — switch profile" {
		t.Fatalf("en: %q", got)
	}
}
