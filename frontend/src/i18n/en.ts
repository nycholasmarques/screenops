import type { Message } from "./message";

/**
 * English, the source language. Every key used in the UI is defined here
 * first; pt-BR.ts must have the same keys (checked by the compiler) with the
 * same {placeholders} and plural shape (checked by i18n.test.ts).
 *
 * Keys are grouped by screen: "nav.", "settings.", and so on. A message is a
 * string with optional {name} placeholders, or, for text that depends on a
 * number, { one, other } (and optionally zero), chosen with Intl.PluralRules
 * from the {count} parameter.
 */
export const en = {
  "nav.dashboard": "Dashboard",
  "nav.displays": "Displays",
  "nav.profiles": "Profiles",
  "nav.settings": "Settings",

  "settings.theme.title": "Theme",
  "settings.theme.dark": "Dark",
  "settings.theme.light": "Light",
  "settings.theme.system": "Use Windows setting",

  "settings.language.title": "Language",
  "settings.language.description": "The language of ScreenOps. Automatic follows the Windows display language: Portuguese when Windows is in Portuguese, English otherwise.",
  "settings.language.system": "Automatic ({language})",
  "settings.language.changed": "Language changed.",
} as const satisfies Record<string, Message>;

export type Key = keyof typeof en;
