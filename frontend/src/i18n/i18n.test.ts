import { afterEach, describe, expect, it } from "vitest";
import { _catalogs, format, language, setLanguage, t, type Message } from "./index";

const placeholders = (m: Message) =>
  (typeof m === "string" ? [m] : [m.zero ?? "", m.one, m.other])
    .flatMap((s) => [...s.matchAll(/\{(\w+)\}/g)].map((x) => x[1]))
    .filter((v, i, a) => a.indexOf(v) === i)
    .sort();

describe("catalogs", () => {
  const source = _catalogs.en;
  for (const [lang, catalog] of Object.entries(_catalogs)) {
    it(`${lang} has the same keys, placeholders and plural shape as English`, () => {
      expect(Object.keys(catalog).sort()).toEqual(Object.keys(source).sort());
      for (const [key, m] of Object.entries(source) as [keyof typeof source, Message][]) {
        const tr = catalog[key];
        expect(typeof tr, key).toBe(typeof m);
        expect(placeholders(tr), key).toEqual(placeholders(m));
        for (const s of typeof tr === "string" ? [tr] : [tr.one, tr.other]) expect(s.trim(), key).not.toBe("");
      }
    });
  }
});

describe("format", () => {
  it("fills placeholders and leaves unknown ones visible", () => {
    expect(format("en", "Apply {name}?", { name: "Work" })).toBe("Apply Work?");
    expect(format("en", "Apply {name}?", {})).toBe("Apply {name}?");
  });

  it("picks plural forms with the language's rules", () => {
    const m: Message = { one: "{count} monitor", other: "{count} monitors" };
    expect(format("en", m, { count: 1 })).toBe("1 monitor");
    expect(format("en", m, { count: 0 })).toBe("0 monitors");
    expect(format("en", m, { count: 3 })).toBe("3 monitors");
    const pt: Message = { zero: "nenhum monitor", one: "{count} monitor", other: "{count} monitores" };
    expect(format("pt-BR", pt, { count: 0 })).toBe("nenhum monitor");
    expect(format("pt-BR", pt, { count: 1 })).toBe("1 monitor");
    expect(format("pt-BR", pt, { count: 2 })).toBe("2 monitores");
  });

  it("refuses a plural message without a count", () => {
    expect(() => format("en", { one: "a", other: "b" })).toThrow();
  });
});

describe("t", () => {
  afterEach(() => setLanguage("en"));

  it("switches language", () => {
    expect(language()).toBe("en");
    expect(t("nav.profiles")).toBe("Profiles");
    setLanguage("pt-BR");
    expect(t("nav.profiles")).toBe("Perfis");
    expect(t("settings.language.system", { language: "Português (Brasil)" })).toBe("Automático (Português (Brasil))");
  });
});
