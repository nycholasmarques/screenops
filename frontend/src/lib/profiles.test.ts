import { describe, expect, it } from "vitest";
import { applyPlan, choicesComplete, takenElsewhere } from "./profiles";
import type { DisplayView, ProfileView } from "../../bindings/github.com/nycholasmarques/screenops/services/models";

const disp = (over: Partial<DisplayView>): DisplayView => ({ monitorId: "M", label: "M", enabled: true, primary: false, status: "exact", ...over }) as DisplayView;
const prof = (over: Partial<ProfileView>): ProfileView =>
  ({ id: "p", name: "P", unlistedPolicy: "preserve", readOnly: false, current: false, missingPrimary: false, needsChoice: false, displays: [], ...over }) as ProfileView;

describe("applyPlan", () => {
  it("is ready when every monitor matches exactly", () => {
    expect(applyPlan(prof({ displays: [disp({})] }))).toEqual({ kind: "ready" });
  });
  it("does nothing for the current profile", () => {
    expect(applyPlan(prof({ current: true })).kind).toBe("current");
  });
  it("blocks read-only profiles and a missing primary", () => {
    expect(applyPlan(prof({ readOnly: true })).kind).toBe("blocked");
    expect(applyPlan(prof({ missingPrimary: true, missingEnabled: ["Alpha"] })).kind).toBe("blocked");
  });
  it("asks about missing monitors and probable/ambiguous ones", () => {
    const plan = applyPlan(prof({ missingEnabled: ["Gamma"], displays: [disp({ status: "probable", monitorId: "L" }), disp({ status: "missing", enabled: false })] }));
    expect(plan.kind).toBe("ask");
    if (plan.kind === "ask") {
      expect(plan.missing).toEqual(["Gamma"]);
      expect(plan.choices.map((d) => d.monitorId)).toEqual(["L"]);
    }
  });
});

describe("assignments", () => {
  const a = disp({
    monitorId: "A",
    status: "ambiguous",
    candidates: [
      { id: "x", name: "X", state: "active" },
      { id: "y", name: "Y", state: "active" },
    ],
  });
  const b = disp({
    monitorId: "B",
    status: "ambiguous",
    candidates: [
      { id: "x", name: "X", state: "active" },
      { id: "y", name: "Y", state: "active" },
    ],
  });
  it("needs an answer for every choice, among its candidates", () => {
    expect(choicesComplete([a, b], { A: "x" })).toBe(false);
    expect(choicesComplete([a, b], { A: "x", B: "z" })).toBe(false);
    expect(choicesComplete([a, b], { A: "x", B: "y" })).toBe(true);
  });
  it("does not let two displays take the same monitor", () => {
    expect(takenElsewhere({ A: "x" }, "B", "x")).toBe(true);
    expect(takenElsewhere({ A: "x" }, "A", "x")).toBe(false);
  });
});
