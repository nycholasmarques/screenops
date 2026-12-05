import { createElement, Fragment, useSyncExternalStore, type ReactNode } from "react";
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

/** The text of m for lang: the plural form chosen by params.count, placeholders still in. */
function pick(lang: Language, m: Message, params?: Params | RichParams): string {
  if (typeof m === "string") return m;
  const count = Number(params?.count);
  if (!Number.isFinite(count)) throw new Error("plural message needs a numeric {count} parameter");
  return count === 0 && m.zero !== undefined ? m.zero : new Intl.PluralRules(lang).select(count) === "one" ? m.one : m.other;
}

/** Formats message m in lang: picks the plural form by params.count and fills {placeholders}. */
export function format(lang: Language, m: Message, params?: Params): string {
  const text = pick(lang, m, params);
  if (!params) return text;
  return text.replace(/\{(\w+)\}/g, (whole, name: string) => (name in params ? String(params[name]) : whole));
}

export type RichParams = Record<string, ReactNode>;

/** Like format, but placeholders may be elements (a bold number, a <kbd>), so word order stays the translator's. */
export function formatRich(lang: Language, m: Message, params: RichParams): ReactNode[] {
  return pick(lang, m, params)
    .split(/(\{\w+\})/)
    .filter((part) => part !== "")
    .map((part, i) => {
      const name = /^\{(\w+)\}$/.exec(part)?.[1];
      return createElement(Fragment, { key: i }, name !== undefined && name in params ? params[name] : part);
    });
}

/** Translates key with element placeholders; see formatRich. */
export function rich(key: Key, params: RichParams): ReactNode[] {
  return formatRich(current, catalogs[current][key], params);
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

/** The current language, re-rendering the component when it changes (for Intl formatting). */
export function useLanguageCode(): Language {
  return useSyncExternalStore(subscribe, language, language);
}

/** Exposed for tests. */
export const _catalogs = catalogs;
