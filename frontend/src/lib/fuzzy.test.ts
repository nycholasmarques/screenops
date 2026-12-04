import { describe, expect, it } from "vitest";
import { fuzzyFilter, fuzzyScore } from "./fuzzy";

describe("fuzzyScore", () => {
  it("matches characters in order, ignoring case and accents", () => {
    expect(fuzzyScore("dsk", "Desktop")).not.toBeNull();
    expect(fuzzyScore("CONS", "console")).not.toBeNull();
    expect(fuzzyScore("hibrido", "Híbrido")).not.toBeNull();
    expect(fuzzyScore("kd", "Desktop")).toBeNull();
    expect(fuzzyScore("", "anything")).toBe(0);
  });

  it("prefers prefixes and word starts", () => {
    expect(fuzzyScore("wo", "Work")!).toBeGreaterThan(fuzzyScore("wo", "Two windows")!);
    expect(fuzzyScore("g", "Game Game")!).toBeGreaterThan(fuzzyScore("g", "Hanging")!);
  });
});

describe("fuzzyFilter", () => {
  const names = ["Desktop", "Work", "Console", "Hybrid"];
  it("keeps the original order for an empty query", () => {
    expect(fuzzyFilter(names, "", (n) => n)).toEqual(names);
  });
  it("drops non-matches and sorts by score", () => {
    expect(fuzzyFilter(names, "o", (n) => n)).toEqual(["Work", "Desktop", "Console"]); // tie keeps the list order
    expect(fuzzyFilter(names, "hy", (n) => n)).toEqual(["Hybrid"]);
  });
});
