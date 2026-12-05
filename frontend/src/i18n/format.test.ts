import { describe, expect, it } from "vitest";
import { formatDateTime, formatHz, formatNumber, formatTime } from "./format";

describe("format", () => {
  it("writes numbers and rates in the UI language", () => {
    expect(formatHz(144, "en")).toBe("144 Hz");
    expect(formatHz(144, "pt-BR")).toBe("144 Hz");
    expect(formatHz(59.94, "en")).toBe("59.94 Hz");
    expect(formatHz(59.94, "pt-BR")).toBe("59,94 Hz");
    expect(formatHz(239.757, "pt-BR")).toBe("239,76 Hz");
    expect(formatNumber(2560, 0, "pt-BR")).toBe("2560"); // no grouping: pixel values read as written
  });

  it("writes times in the UI language", () => {
    const d = new Date(2026, 11, 5, 14, 5, 9);
    expect(formatTime(d, "pt-BR")).toBe("14:05:09");
    expect(formatTime(d, "en")).toMatch(/^2:05:09\sPM$/);
    expect(formatDateTime(d, "pt-BR")).toMatch(/^05\/12\/2026,? 14:05:09$/);
  });
});
