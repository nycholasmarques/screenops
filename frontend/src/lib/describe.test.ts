import { afterEach, describe, expect, it } from "vitest";
import { setLanguage } from "@/i18n";
import { ChangeKind } from "../../bindings/github.com/nycholasmarques/screenops/internal/display/models";
import { DifferenceKind, InputSkip, InputWhen, MatchStatus, ReasonKind } from "../../bindings/github.com/nycholasmarques/screenops/internal/profiles/models";
import { describeChange, describeChanges, describeDifference, describeInputNote, describeProblem, describeReason, modeText } from "./describe";

const m = { monitorId: "ID", monitor: "Alpha" };

describe("describeChange", () => {
  afterEach(() => setLanguage("en"));
  it("words every kind in Portuguese", () => {
    setLanguage("pt-BR");
    const lines = [
      describeChange({ ...m, kind: ChangeKind.ChangeEnable }),
      describeChange({ ...m, kind: ChangeKind.ChangeDisable }),
      describeChange({ ...m, kind: ChangeKind.ChangePrimary }),
      describeChange({ ...m, kind: ChangeKind.ChangeResolution, fromSize: { width: 1920, height: 1080 }, toSize: { width: 2560, height: 1440 } }),
      describeChange({ ...m, kind: ChangeKind.ChangeRefresh, fromHz: 143.98, toHz: 60 }),
      describeChange({ ...m, kind: ChangeKind.ChangeRefresh, toHz: 60 }),
      describeChange({ ...m, kind: ChangeKind.ChangeOrientation, fromOrientation: 0, toOrientation: 90 }),
      describeChange({ ...m, kind: ChangeKind.ChangePosition, toPosition: { x: -1440, y: 0 } }),
    ];
    expect(lines).toEqual([
      "Alpha: ligar",
      "Alpha: desligar",
      "Alpha: tornar principal",
      "Alpha: resolução 1920 × 1080 → 2560 × 1440",
      "Alpha: taxa de atualização 143,98 Hz → 60 Hz",
      "Alpha: taxa de atualização desconhecida → 60 Hz",
      "Alpha: rotação Paisagem · 0° → Retrato · 90°",
      "Alpha: posição → -1440, 0",
    ]);
  });
  it("lists input steps after the layout changes", () => {
    const lines = describeChanges(
      [{ ...m, kind: ChangeKind.ChangeDisable }],
      [
        { monitor: "TV", input: "Console", value: 0x11, when: InputWhen.InputBeforeApply },
        { monitor: "Side", value: 0x0f, skip: InputSkip.SkipNotConnected },
      ],
    );
    expect(lines).toEqual(["Alpha: turn off", "TV: input → Console (0x11), before Windows turns it off", "Side: input 0x0F not switched — not connected"]);
    expect(describeInputNote({ value: 0, skip: InputSkip.SkipInputsOff })).toMatch(/input switching is off/);
  });
});

describe("profile matching", () => {
  afterEach(() => setLanguage("en"));
  it("words differences, reasons and problems", () => {
    setLanguage("pt-BR");
    expect(describeDifference({ ...m, kind: DifferenceKind.DiffEnabled, now: true })).toBe("Alpha está ligado; o perfil o deixa desligado");
    expect(describeDifference({ ...m, kind: DifferenceKind.DiffUnconfirmed, status: MatchStatus.MatchAmbiguous })).toBe(
      "Alpha não pode ser diferenciado de outro monitor",
    );
    expect(describeDifference({ ...m, kind: DifferenceKind.DiffRefresh, hz: 59.94 })).toBe("Alpha está em outra taxa de atualização; o perfil usa 59,94 Hz");
    expect(describeDifference({ ...m, kind: DifferenceKind.DiffPosition, at: { x: 0, y: 0 }, want: { x: 2560, y: 0 } })).toBe(
      "Alpha está em 0, 0; o perfil o coloca em 2560, 0",
    );
    expect(describeReason({ kind: ReasonKind.ReasonCandidates, count: 2 })).toBe("2 monitores conectados do mesmo modelo podem ser este");
    expect(describeReason({ kind: ReasonKind.ReasonSameModel, savedNative: { width: 2560, height: 1440 }, nowNative: { width: 1920, height: 1080 } })).toBe(
      "mesmo modelo, outro ID; a resolução nativa é outra (2560 × 1440 salva, 1920 × 1080 agora)",
    );
    expect(describeReason(undefined)).toBeUndefined();
    expect(describeProblem({ ...m, size: { width: 2560, height: 1440 }, hz: 240 })).toBe("Alpha: 240 Hz não está disponível em 2560 × 1440");
    expect(modeText({ width: 2560, height: 1440 }, 143.98)).toBe("2560 × 1440 @ 143,98 Hz");
  });
});
