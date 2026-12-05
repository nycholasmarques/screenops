/** A translated message: plain text with {placeholders}, or plural forms chosen by {count}. */
export type Message = string | { zero?: string; one: string; other: string };

/** The languages the UI is translated into. */
export type Language = "en" | "pt-BR";

/** Names of the languages, each in its own language (shown in Settings in any UI language). */
export const LANGUAGE_NAMES: Record<Language, string> = {
  en: "English",
  "pt-BR": "Português (Brasil)",
};
