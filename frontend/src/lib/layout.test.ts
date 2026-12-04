import { describe, expect, it } from "vitest";
import { connected, guidesFor, layoutProblems, nextSnap, normalize, nudge, overlaps, placeNew, snapPosition, touches, viewTransform, type Placed } from "./layout";

// Test setup: Alpha primary, Beta portrait on the left, Gamma above.
const alpha: Placed = { id: "alpha", x: 0, y: 0, width: 2560, height: 1440 };
const beta: Placed = { id: "beta", x: -1440, y: -1165, width: 1440, height: 3440 };
const gamma: Placed = { id: "gamma", x: 320, y: -1080, width: 1920, height: 1080 };

const noProblems = (rs: Placed[]) => expect(layoutProblems(rs)).toEqual([]);

describe("rules (mirror internal/display/layout.go)", () => {
  it("edge contact counts, corner contact does not", () => {
    expect(touches(alpha, { x: 2560, y: 100, width: 100, height: 100 })).toBe(true);
    expect(touches(alpha, { x: 2560, y: 1440, width: 100, height: 100 })).toBe(false);
    expect(overlaps(alpha, { x: 2559, y: 0, width: 10, height: 10 })).toBe(true);
    expect(connected([alpha, beta, gamma])).toBe(true);
  });

  it("reports overlaps and gaps", () => {
    expect(layoutProblems([alpha, { ...gamma, y: -1000 }])[0]).toMatch(/overlap/);
    expect(layoutProblems([alpha, { ...gamma, y: -1200 }])[0]).toMatch(/gap/);
    noProblems([alpha, beta, gamma]);
  });
});

describe("snapPosition", () => {
  it("drops a monitor dragged to the right of the primary against its edge", () => {
    const p = snapPosition(beta, [alpha, gamma], { x: 2700, y: -900 })!;
    expect(p.x).toBe(2560);
    noProblems([alpha, gamma, { ...beta, ...p }]);
  });

  it("never returns an overlapping or detached position", () => {
    for (const target of [
      { x: 100, y: 100 },
      { x: 9000, y: 9000 },
      { x: -5000, y: -200 },
      { x: 1000, y: -3000 },
    ]) {
      const p = snapPosition(gamma, [alpha, beta], target)!;
      expect(p).toBeDefined();
      noProblems([alpha, beta, { ...gamma, ...p }]);
    }
  });

  it("prefers an aligned position within the threshold", () => {
    const p = snapPosition(gamma, [alpha], { x: 2560, y: 30 }, 50)!;
    expect(p).toEqual({ x: 2560, y: 0 });
    const free = snapPosition(gamma, [alpha], { x: 2560, y: 110 }, 50)!;
    expect(free).toEqual({ x: 2560, y: 110 }); // the centre line (y 180) is 70 px away
  });

  it("returns undefined when moving a monitor would split the others", () => {
    const a: Placed = { id: "a", x: 0, y: 0, width: 100, height: 100 };
    const mid: Placed = { id: "m", x: 100, y: 0, width: 100, height: 100 };
    const c: Placed = { id: "c", x: 200, y: 0, width: 100, height: 100 };
    // Anywhere touching only one end leaves the other end detached; the only valid spots touch both.
    const p = snapPosition(mid, [a, c], { x: 100, y: 500 });
    if (p) noProblems([a, c, { ...mid, ...p }]);
    const far: Placed = { id: "c", x: 1000, y: 0, width: 100, height: 100 };
    expect(snapPosition(mid, [a, far], { x: 100, y: 0 })).toBeUndefined();
  });
});

describe("keyboard", () => {
  it("arrow moves along the shared edge by a step", () => {
    expect(nudge(gamma, [alpha, beta], "right", 10)).toEqual({ x: 330, y: -1080 });
  });

  it("arrow into a neighbour stays valid", () => {
    const p = nudge(gamma, [alpha, beta], "down", 10);
    noProblems([alpha, beta, { ...gamma, ...p }]);
  });

  it("shift+arrow jumps to the next aligned position", () => {
    const p = nextSnap(gamma, [alpha, beta], "right");
    expect(p.x).toBeGreaterThan(gamma.x);
    noProblems([alpha, beta, { ...gamma, ...p }]);
    expect(guidesFor({ ...gamma, ...p }, [alpha, beta]).length).toBeGreaterThan(0);
  });
});

describe("guides, normalize, placement, transform", () => {
  it("finds the centre line of a centred monitor", () => {
    const centred = { ...gamma, x: 320 }; // (2560 - 1920) / 2
    expect(guidesFor(centred, [alpha]).some((g) => g.axis === "x" && g.value === 1280)).toBe(true);
  });

  it("normalize puts the primary at 0,0 keeping relative positions", () => {
    const out = normalize([alpha, beta, gamma], "beta");
    expect(out.find((r) => r.id === "beta")).toMatchObject({ x: 0, y: 0 });
    expect(out.find((r) => r.id === "alpha")).toMatchObject({ x: 1440, y: 1165 });
  });

  it("placeNew puts an enabled monitor to the right, touching", () => {
    const p = placeNew(gamma, [alpha, beta], "alpha")!;
    expect(p).toEqual({ x: 2560, y: 0 });
  });

  it("viewTransform keeps everything inside the viewport", () => {
    const t = viewTransform([alpha, beta, gamma], 800, 400, 20);
    for (const r of [alpha, beta, gamma]) {
      expect(t.ox + r.x * t.scale).toBeGreaterThanOrEqual(20 - 1e-9);
      expect(t.oy + (r.y + r.height) * t.scale).toBeLessThanOrEqual(400 - 20 + 1e-9);
    }
  });
});
