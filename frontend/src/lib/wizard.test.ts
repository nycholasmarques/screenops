import { describe, expect, it } from "vitest";
import { State, type Monitor } from "../../bindings/github.com/nycholasmarques/screenops/internal/display/models";
import type { TemplateSlotView, TemplateView } from "../../bindings/github.com/nycholasmarques/screenops/services/models";
import type { EditMonitor } from "./editor";
import { assignmentProblems, buildLayout, defaultAssignment, defaultDevices, monitorSentence, slotSummary, templateBlock, unassigned, uniqueName, wizardMonitors } from "./wizard";

const mon = (id: string, state: State, primary = false, ambiguous = false) => ({ id, name: id.toUpperCase(), state, primary, ambiguous }) as unknown as Monitor;

// The test setup with the Gamma off in Windows.
const snapshot = [mon("beta", State.StateActive), mon("alpha", State.StateActive, true), mon("gamma", State.StateDetectedDisabled), mon("old", "unavailable" as State)];

const slot = (role: string, enabled: boolean, device = "this-pc", primary = false): TemplateSlotView => ({
  role,
  label: role,
  enabled,
  primary,
  device,
  thisPC: device === "this-pc",
});
const hybrid: TemplateView = {
  id: "hybrid-3",
  name: "Hybrid",
  source: "builtin",
  unlistedPolicy: "preserve",
  slots: [slot("main", false, "Console"), slot("second", false, "Work computer"), slot("third", true, "this-pc", true)],
};

describe("new-profile wizard", () => {
  it("lists connected monitors with the Dashboard numbers, off ones included", () => {
    const ms = wizardMonitors(snapshot, { gamma: "Top" });
    expect(ms.map((m) => [m.number, m.name, m.active])).toEqual([
      [1, "BETA", true],
      [2, "ALPHA", true],
      [3, "Top", false],
    ]);
  });

  it("guesses main = current primary, the rest in order, and reports problems", () => {
    const ms = wizardMonitors(snapshot);
    const a = defaultAssignment(hybrid.slots!, ms);
    expect(a).toEqual({ main: "alpha", second: "beta", third: "gamma" });
    expect(assignmentProblems(hybrid.slots!, a, ms)).toEqual([]);
    expect(assignmentProblems(hybrid.slots!, { ...a, third: "alpha" }, ms)).toEqual(["“main” and “third” use the same monitor."]);
    expect(assignmentProblems(hybrid.slots!, { ...a, second: "" }, ms)[0]).toContain("Choose the monitor");
    expect(unassigned({ main: "alpha" }, ms).map((m) => m.id)).toEqual(["beta", "gamma"]);
  });

  it("blocks a template with more roles than distinguishable monitors", () => {
    const twins = [mon("a", State.StateActive, true), mon("b", State.StateActive, false, true), mon("c", State.StateActive, false, true)];
    expect(templateBlock(hybrid, wizardMonitors(twins))).toContain("Needs 3 monitors; 1 connected that ScreenOps can tell apart");
    expect(templateBlock(hybrid, wizardMonitors(snapshot))).toBeUndefined();
    expect(defaultAssignment(hybrid.slots!, wizardMonitors(twins))).toEqual({ main: "a", second: "", third: "" });
  });

  it("describes roles and pre-selects only an input whose name matches the device", () => {
    expect(slotSummary(hybrid.slots![0]!)).toBe("Off in Windows · shows the console");
    expect(slotSummary(hybrid.slots![2]!)).toBe("On · primary monitor · this PC");
    const a = { main: "alpha", second: "gamma", third: "beta" };
    const d = defaultDevices(hybrid.slots!, a, { alpha: [{ value: 0x11, name: "Game" }], gamma: [{ value: 0x12, name: "Work" }] });
    expect(d).toEqual({ main: null, second: 0x12 });
    // Translated device: the input named in English still matches, and so does one named in Portuguese.
    const pt = hybrid.slots!.map((s) => (s.device === "Work computer" ? { ...s, device: "Computador do trabalho", deviceOriginal: "Work computer" } : s));
    expect(defaultDevices(pt, a, { gamma: [{ value: 0x12, name: "Work" }] })).toEqual({ main: null, second: 0x12 });
    expect(defaultDevices(pt, a, { gamma: [{ value: 0x13, name: "Trabalho" }] })).toEqual({ main: null, second: 0x13 });
  });

  it("describes each monitor of a profile in one sentence", () => {
    const base = { id: "a", name: "Alpha", index: 1, ambiguous: false, orientation: 0, x: 0, y: 0, modes: [] };
    const on = { ...base, enabled: true, primary: true, resolution: { width: 2560, height: 1440 }, refreshHz: 143.9 };
    expect(monitorSentence(on)).toBe("On · primary monitor · 2560×1440 @ 144 Hz");
    const off = { ...base, enabled: false, primary: false, inputSource: 0x11, inputOptions: [{ value: 0x11, name: "Game" }] };
    expect(monitorSentence(off, "Console")).toBe("Off in Windows · ScreenOps switches its input to Game (0x11) for the console");
    expect(monitorSentence({ ...off, inputSource: undefined }, "Console")).toBe("Off in Windows · you switch it to the console with the monitor's buttons");
    expect(monitorSentence({ ...on, primary: false, orientation: 90 })).toBe("On · 2560×1440 @ 144 Hz · portrait");
  });

  it("suggests a profile name not taken yet", () => {
    expect(uniqueName("Hybrid", ["Desktop"])).toBe("Hybrid");
    expect(uniqueName("Hybrid", ["hybrid", "Hybrid 2"])).toBe("Hybrid 3");
  });

  describe("buildLayout", () => {
    const modes = (w: number, h: number) => [{ width: w, height: h, refreshHz: 60 }] as EditMonitor["modes"];
    const em = (id: string, enabled: boolean, primary: boolean, x: number, w: number, h: number): EditMonitor => ({
      id,
      name: id.toUpperCase(),
      index: 1,
      ambiguous: false,
      enabled,
      primary,
      resolution: { width: w, height: h },
      refreshHz: enabled ? 60 : undefined,
      orientation: 0,
      x,
      y: 0,
      modes: modes(w, h),
    });
    // Beta left of the Alpha (primary); Gamma off.
    const now = [
      em("beta", true, false, -1000, 1000, 800),
      em("alpha", true, true, 0, 2560, 1440),
      em("gamma", false, false, 0, 1920, 1080),
      em("other", true, false, 2560, 800, 600),
    ];
    const desktop: TemplateView = { ...hybrid, slots: [slot("main", true, "this-pc", true), slot("second", true), slot("third", true)] };
    const a = { main: "alpha", second: "beta", third: "gamma" };

    it("keeps only the chosen monitors and places an off one from a saved profile", () => {
      const saved = [
        {
          profile: "Desktop",
          monitors: [
            { monitorId: "alpha", x: 0, y: 0, width: 2560, height: 1440, refreshHz: 60, orientation: 0 },
            { monitorId: "gamma", x: 320, y: -1080, width: 1920, height: 1080, refreshHz: 60, orientation: 0 },
          ],
        },
      ];
      const b = buildLayout(now, desktop.slots!, a, {}, saved);
      expect(b.monitors.map((m) => m.id)).toEqual(["beta", "alpha", "gamma"]);
      const gamma = b.monitors.find((m) => m.id === "gamma")!;
      expect([gamma.enabled, gamma.x, gamma.y, gamma.refreshHz]).toEqual([true, 320, -1080, 60]);
      expect(b.notes[0]).toContain("“Desktop”");
    });

    it("falls back to the right of the others without a saved place", () => {
      const b = buildLayout(now, desktop.slots!, a, {}, []);
      const gamma = b.monitors.find((m) => m.id === "gamma")!;
      expect([gamma.enabled, gamma.x, gamma.y]).toEqual([true, 2560, 0]);
      expect(b.notes[0]).toContain("to the right");
    });

    it("turns device roles off with their input and moves the primary", () => {
      const b = buildLayout(now, hybrid.slots!, { main: "alpha", second: "gamma", third: "beta" }, { main: 0x11, second: null }, []);
      const by = new Map(b.monitors.map((m) => [m.id, m]));
      expect([by.get("alpha")!.enabled, by.get("alpha")!.inputSource]).toEqual([false, 0x11]);
      expect([by.get("gamma")!.enabled, by.get("gamma")!.inputSource]).toEqual([false, undefined]);
      expect([by.get("beta")!.primary, by.get("beta")!.x, by.get("beta")!.y]).toEqual([true, 0, 0]);
      expect(b.notes).toEqual([]);
    });
  });
});
