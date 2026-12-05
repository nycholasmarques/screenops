import { describe, expect, it } from "vitest";

// Every visible text goes through the catalog (t()). This check finds text
// written directly in JSX: text between tags and string attributes that people
// see or hear (aria-label, title, placeholder, alt, label, description, text).
// It cannot see strings built in plain .ts code; those are reviewed by hand.
const sources = import.meta.glob(["../**/*.tsx", "!../components/ui/**"], { query: "?raw", import: "default", eager: true }) as Record<string, string>;

/** Text that is the same in every language (names, units, symbols). */
const ALLOWED = new Set(["ScreenOps", "Hz", "×", "·", "—", "…", "Esc", "Enter", "Ctrl", "Alt", "Shift", "Win", "DDC/CI", "screenops-cli recover"]);

const letters = /\p{L}{2,}/u;

export function findLiterals(src: string): string[] {
  const found: string[] = [];
  const code = src.replace(/\/\*[\s\S]*?\*\//g, "").replace(/^\s*\/\/.*$/gm, "");
  // Text between a tag's end and the next tag or expression.
  for (const m of code.matchAll(/(?<![=>-])>([^<>{}]+)(?=<|\{)/g)) {
    const text = m[1]!.trim();
    // Skip what is code, not text: generics (Map<string, X>), object keys before an element (code: <span>),
    // comparisons in conditions (n > 0 ? a : b).
    if (text && letters.test(text) && !ALLOWED.has(text) && !/^[\w.]+\)?;?$/.test(text) && !/[;=|&]|^[),]|^[\w.]+:$|^\d+\s*\?/.test(text)) found.push(text);
  }
  for (const m of code.matchAll(/\b(aria-label|title|placeholder|alt|label|description|text)="([^"]*)"/g)) {
    if (letters.test(m[2]!) && !ALLOWED.has(m[2]!)) found.push(`${m[1]}="${m[2]}"`);
  }
  // String literals placed directly in JSX: {"text"}.
  for (const m of code.matchAll(/\{\s*"([^"]*\p{L}{2,}[^"]*)"\s*\}/gu)) {
    if (!ALLOWED.has(m[1]!)) found.push(`{"${m[1]}"}`);
  }
  return found;
}

describe("no fixed text in JSX", () => {
  it("finds the kinds of text it is meant to find", () => {
    expect(findLiterals(`<p>Hello there</p><b title="Close">{t("x")}</b><i>{"Fixed"}</i>`)).toEqual(["Hello there", 'title="Close"', '{"Fixed"}']);
    expect(findLiterals(`<p>{t("a")}</p><span>ScreenOps</span>{a > b ? <i /> : null}`)).toEqual([]);
  });

  for (const [file, src] of Object.entries(sources)) {
    it(file, () => {
      expect(findLiterals(src)).toEqual([]);
    });
  }
});
