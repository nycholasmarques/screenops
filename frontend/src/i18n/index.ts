import { useSyncExternalStore } from "react";
import { en, type Key } from "./en";
import { ptBR } from "./pt-BR";
import type { Language, Message } from "./message";

export type { Key } from "./en";
export { LANGUAGE_NAMES, type Language, type Message } from "./message";

const catalogs: Record<Language, Record<Key, Message>> = { en, "pt-BR": ptBR };

export type Params = Record<string, string | number>;

let current: Language = "en";
const listeners = new Set<() => void>();

/** The language in effect. */
export function language(): Language {
  return current;
}

/**
 * Switches the UI language: every component that called useT() renders again,
 * and <html lang> follows (screen readers pick their voice from it).
 */
export function setLanguage(lang: Language) {
  if (typeof document !== "undefined") document.documentElement.lang = lang;
  if (lang === current) return;
  current = lang;
  for (const l of listeners) l();
}

function subscribe(l: () => void) {
  listeners.add(l);
  return () => listeners.delete(l);
}

/** Formats message m in lang: picks the plural form by params.count and fills {placeholders}. */
export function format(lang: Language, m: Message, params?: Params): string {
  let text: string;
  if (typeof m === "string") {
    text = m;
  } else {
    const count = Number(params?.count);
    if (!Number.isFinite(count)) throw new Error("plural message needs a numeric {count} parameter");
    text = count === 0 && m.zero !== undefined ? m.zero : new Intl.PluralRules(lang).select(count) === "one" ? m.one : m.other;
  }
  if (!params) return text;
  return text.replace(/\{(\w+)\}/g, (whole, name: string) => (name in params ? String(params[name]) : whole));
}

/** Translates key into the current language. Components call useT() instead, so they re-render on a language change. */
export function t(key: Key, params?: Params): string {
  return format(current, catalogs[current][key], params);
}

/** Subscribes the component to language changes and returns t. */
export function useT(): typeof t {
  useSyncExternalStore(subscribe, language, language);
  return t;
}

/** Exposed for tests. */
export const _catalogs = catalogs;
