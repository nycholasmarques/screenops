import { describe, expect, it } from "vitest";
import { actionsFor } from "./actions";
import { State, type Monitor } from "../../bindings/github.com/nycholasmarques/screenops/internal/display/models";

const mon = (over: Partial<Monitor>): Monitor => ({ id: "X", state: State.StateActive, primary: false, ambiguous: false, ...over }) as Monitor;

describe("actionsFor", () => {
  const primary = mon({ id: "A", primary: true });
  const second = mon({ id: "B" });
  const off = mon({ id: "C", state: State.StateDetectedDisabled });

  it("offers enable for a disabled monitor", () => {
    expect(actionsFor(off, [primary, off])).toEqual([{ kind: "enable", label: "Enable", disabledReason: undefined }]);
  });

  it("blocks disabling the primary with a reason", () => {
    const [disable, ...rest] = actionsFor(primary, [primary, second]);
    expect(disable?.kind).toBe("disable");
    expect(disable?.disabledReason).toMatch(/primary/);
    expect(rest).toHaveLength(0);
  });

  it("blocks disabling the last active monitor", () => {
    expect(actionsFor(primary, [primary, off])[0]?.disabledReason).toMatch(/only active/);
  });

  it("allows disable and make-primary on a secondary", () => {
    expect(actionsFor(second, [primary, second]).map((a) => [a.kind, a.disabledReason])).toEqual([
      ["disable", undefined],
      ["primary", undefined],
    ]);
  });

  it("blocks everything for an ambiguous monitor", () => {
    expect(actionsFor(mon({ id: "D", ambiguous: true }), [primary, second]).every((a) => a.disabledReason)).toBe(true);
  });

  it("blocks every action with the process-wide reason", () => {
    const acts = actionsFor(second, [primary, second], "other account");
    expect(acts.map((a) => a.disabledReason)).toEqual(["other account", "other account"]);
  });
});
