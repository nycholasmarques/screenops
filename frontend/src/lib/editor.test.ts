import { describe, expect, it } from "vitest";
import {
  fromLayout,
  setInput,
  problems,
  toEdits,
  rectOf,
  refreshRates,
  resolutions,
  setEnabled,
  setOrientation,
  setPrimary,
  setResolution,
  toChanges,
  type EditMonitor,
} from "./editor";

const modes = (list: [number, number, number][]) => list.map(([width, height, refreshHz]) => ({ width, height, refreshHz, bitsPerPixel: 32 }));

const base = (): EditMonitor[] => [
  {
    id: "alpha",
    name: "Alpha",
    index: 1,
    ambiguous: false,
    enabled: true,
    primary: true,
    resolution: { width: 2560, height: 1440 },
    refreshHz: 144,
    orientation: 0,
    x: 0,
    y: 0,
    modes: modes([
      [2560, 1440, 144],
      [2560, 1440, 60],
      [1920, 1080, 60],
    ]),
  },
  {
    id: "beta",
    name: "BTA",
    index: 2,
    ambiguous: false,
    enabled: true,
    primary: false,
    resolution: { width: 3440, height: 1440 },
    refreshHz: 60,
    orientation: 90,
    x: -1440,
    y: -1165,
    modes: modes([
      [3440, 1440, 60],
      [3440, 1440, 100],
    ]),
  },
  {
    id: "gamma",
    name: "Gamma",
    index: 3,
    ambiguous: false,
    enabled: false,
    primary: false,
    resolution: { width: 1920, height: 1080 },
    orientation: 0,
    x: 0,
    y: 0,
    modes: modes([
      [1920, 1080, 144],
      [1920, 1080, 60],
    ]),
  },
];

describe("modes", () => {
  it("lists resolutions largest first and the rates of one resolution", () => {
    const m = base()[0]!.modes;
    expect(resolutions(m)).toEqual([
      { width: 2560, height: 1440 },
      { width: 1920, height: 1080 },
    ]);
    expect(refreshRates(m, { width: 2560, height: 1440 })).toEqual([144, 60]);
  });
});

describe("edits", () => {
  it("no edit, no change", () => {
    expect(toChanges(base(), base())).toEqual([]);
    expect(problems(base())).toEqual([]);
  });

  it("rotating the Beta to landscape keeps the layout valid and sends one change", () => {
    const e = setOrientation(base(), "beta", 0);
    expect(problems(e)).toEqual([]);
    const ch = toChanges(base(), e);
    expect(ch).toHaveLength(1);
    expect(ch[0]).toMatchObject({ id: "beta", orientation: 0 });
    expect(rectOf(e.find((m) => m.id === "beta")!)).toMatchObject({ width: 3440, height: 1440 });
  });

  it("changing the primary renormalizes positions to the new primary", () => {
    const e = setPrimary(base(), "beta");
    expect(e.find((m) => m.id === "beta")).toMatchObject({ x: 0, y: 0 });
    expect(e.find((m) => m.id === "alpha")).toMatchObject({ x: 1440, y: 1165 });
    const ch = toChanges(base(), e);
    expect(ch.find((c) => c.id === "beta")?.primary).toBe(true);
    expect(ch.find((c) => c.id === "alpha")?.position).toEqual({ x: 1440, y: 1165 });
  });

  it("enabling places the monitor next to the others with its full mode", () => {
    const e = setEnabled(base(), "gamma", true);
    expect(problems(e)).toEqual([]);
    const c = toChanges(base(), e).find((x) => x.id === "gamma")!;
    expect(c).toMatchObject({ enabled: true, resolution: { width: 1920, height: 1080 }, orientation: 0 });
    expect(c.position).toBeDefined();
  });

  it("the primary cannot be disabled and the last monitor cannot be removed", () => {
    expect(setEnabled(base(), "alpha", false)).toEqual(base());
    const lone = base().map((m) => (m.id === "beta" ? { ...m, enabled: false } : m));
    expect(problems(lone.map((m) => ({ ...m, enabled: false })))).toEqual(["At least one monitor must stay enabled."]);
  });

  it("a smaller resolution keeps a valid layout and picks an available rate", () => {
    const e = setResolution(base(), "alpha", { width: 1920, height: 1080 });
    expect(problems(e)).toEqual([]);
    const c = toChanges(base(), e).find((x) => x.id === "alpha")!;
    expect(c).toMatchObject({ resolution: { width: 1920, height: 1080 }, refreshHz: 60 });
  });
});

describe("profile editor", () => {
  it("enabling a monitor picks a refresh rate it supports", () => {
    const e = setEnabled(base(), "gamma", true);
    expect(e.find((m) => m.id === "gamma")?.refreshHz).toBe(144);
  });

  it("layout → edits round trip keeps every value", () => {
    const layout = [
      {
        monitorId: "a",
        label: "A",
        status: "exact",
        enabled: true,
        primary: true,
        width: 2560,
        height: 1440,
        refreshHz: 165,
        orientation: 0,
        x: 0,
        y: 0,
        modes: [],
        inputOptions: [],
      },
      {
        monitorId: "b",
        label: "B",
        status: "missing",
        enabled: false,
        primary: false,
        width: 1920,
        height: 1080,
        refreshHz: 0,
        orientation: 0,
        x: 0,
        y: 0,
        modes: [],
        inputSource: 0x11,
        inputOptions: [{ value: 0x11, name: "Game" }],
      },
    ];
    const ms = fromLayout(layout);
    expect(ms[1]).toMatchObject({ status: "missing", refreshHz: undefined, modes: [] });
    expect(toEdits(ms)).toEqual([
      { monitorId: "a", enabled: true, primary: true, width: 2560, height: 1440, refreshHz: 165, orientation: 0, x: 0, y: 0 },
      { monitorId: "b", enabled: false, primary: false, width: 1920, height: 1080, refreshHz: 0, orientation: 0, x: 0, y: 0, inputSource: 0x11 },
    ]);
    expect(toEdits(setInput(ms, "b", undefined))[1]).not.toHaveProperty("inputSource");
  });
});
