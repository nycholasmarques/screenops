import { describe, expect, it } from "vitest";
import { hotkeyFromEvent } from "./HotkeyInput";

const ev = (code: string, mods: { ctrl?: boolean; alt?: boolean; shift?: boolean; win?: boolean } = {}) => ({
  code,
  ctrlKey: !!mods.ctrl,
  altKey: !!mods.alt,
  shiftKey: !!mods.shift,
  metaKey: !!mods.win,
});

describe("hotkeyFromEvent", () => {
  it("builds the canonical form", () => {
    expect(hotkeyFromEvent(ev("KeyM", { ctrl: true, alt: true }))).toBe("Ctrl+Alt+M");
    expect(hotkeyFromEvent(ev("Digit1", { alt: true, shift: true }))).toBe("Alt+Shift+1");
    expect(hotkeyFromEvent(ev("F12", { win: true }))).toBe("Win+F12");
  });
  it("waits for a real key and needs Ctrl, Alt or Win", () => {
    expect(hotkeyFromEvent(ev("ControlLeft", { ctrl: true }))).toBeUndefined();
    expect(hotkeyFromEvent(ev("KeyM", { shift: true }))).toBeUndefined();
    expect(hotkeyFromEvent(ev("KeyM"))).toBeUndefined();
    expect(hotkeyFromEvent(ev("Space", { ctrl: true }))).toBeUndefined();
    expect(hotkeyFromEvent(ev("F25", { ctrl: true }))).toBeUndefined();
  });
});
