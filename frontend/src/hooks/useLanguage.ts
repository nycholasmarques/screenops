import { useEffect } from "react";
import { Events } from "@wailsio/runtime";
import { SettingsService } from "../../bindings/github.com/nycholasmarques/screenops/services";
import type { LanguageState } from "../../bindings/github.com/nycholasmarques/screenops/services/models";
import { setLanguage, type Language } from "@/i18n";

/** The language a LanguageState resolves to; anything unknown is English, the source language. */
export const effectiveLanguage = (s: LanguageState): Language => (s.effective === "pt-BR" ? "pt-BR" : "en");

/**
 * Loads the UI language before the first render, so a window does not flash
 * English text first. A failure leaves English and is logged to the console.
 */
export function loadLanguage(): Promise<void> {
  return SettingsService.Language()
    .then((s) => setLanguage(effectiveLanguage(s)))
    .catch((err: unknown) => {
      console.error("could not read the language setting; showing English", err);
      setLanguage("en");
    });
}

/** Follows "language:changed", which Go emits to every window when the setting changes. */
export function useLanguage() {
  useEffect(() => Events.On("language:changed", (ev) => setLanguage(effectiveLanguage(ev.data as LanguageState))), []);
}
