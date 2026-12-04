import { describe, expect, it } from "vitest";
import { fitToViewport, type DesktopRect } from "./geometry";

// Reference layout: a portrait ultrawide left of the primary, its top far above.
const reference: DesktopRect[] = [
  { id: "alpha", x: 0, y: 0, width: 2560, height: 1440 },
  { id: "beta", x: -1440, y: -1165, width: 1440, height: 3440 },
];

describe("fitToViewport", () => {
  it("keeps every tile inside the viewport (with padding)", () => {
    const { tiles } = fitToViewport(reference, 800, 400, 24);
    for (const t of tiles) {
      expect(t.left).toBeGreaterThanOrEqual(24 - 1e-9);
      expect(t.top).toBeGreaterThanOrEqual(24 - 1e-9);
      expect(t.left + t.width).toBeLessThanOrEqual(800 - 24 + 1e-9);
      expect(t.top + t.height).toBeLessThanOrEqual(400 - 24 + 1e-9);
    }
  });

  it("preserves aspect ratios (portrait stays tall, ultrawide stays wide)", () => {
    const { tiles } = fitToViewport(reference, 800, 400);
    const beta = tiles.find((t) => t.id === "beta")!;
    const alpha = tiles.find((t) => t.id === "alpha")!;
    expect(beta.height / beta.width).toBeCloseTo(3440 / 1440, 6);
    expect(alpha.width / alpha.height).toBeCloseTo(2560 / 1440, 6);
  });

  it("preserves relative positions and adjacency", () => {
    const { tiles, scale } = fitToViewport(reference, 1000, 600);
    const beta = tiles.find((t) => t.id === "beta")!;
    const alpha = tiles.find((t) => t.id === "alpha")!;
    // Beta's right edge touches Alpha's left edge (x = 0 on the desktop).
    expect(beta.left + beta.width).toBeCloseTo(alpha.left, 6);
    expect(alpha.top - beta.top).toBeCloseTo(1165 * scale, 6);
  });

  it("centers the bounding box", () => {
    const { tiles } = fitToViewport([{ id: "a", x: 0, y: 0, width: 100, height: 100 }], 300, 200, 0);
    expect(tiles[0]).toEqual({ id: "a", left: 50, top: 0, width: 200, height: 200 });
  });

  it("handles empty input", () => {
    expect(fitToViewport([], 100, 100)).toEqual({ tiles: [], scale: 0 });
  });
});
