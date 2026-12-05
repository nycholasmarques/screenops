import { afterEach, describe, expect, it } from "vitest";
import { setLanguage } from "@/i18n";
import { describeError, fromInfo } from "./errors";

describe("describeError", () => {
  it("reads the ErrorInfo cause sent by Go", () => {
    const err = Object.assign(new Error("x failed"), { cause: { what: "x failed", api: "SetDisplayConfig", code: "ERROR_INVALID_PARAMETER (87)", action: "Try again" } });
    expect(describeError(err)).toEqual({ what: "x failed", api: "SetDisplayConfig", code: "ERROR_INVALID_PARAMETER (87)", action: "Try again" });
  });
  it("accepts a JSON string cause and falls back to the message", () => {
    expect(describeError(Object.assign(new Error("m"), { cause: '{"what":"w"}' })).what).toBe("w");
    expect(describeError(new Error("plain"))).toEqual({ what: "plain" });
    expect(describeError("text")).toEqual({ what: "text" });
  });
});

describe("error kinds", () => {
  afterEach(() => setLanguage("en"));
  const info = { kind: "windows-refused", what: "SetDisplayConfig failed: ERROR_GEN_FAILURE (31)", api: "SetDisplayConfig", code: "ERROR_GEN_FAILURE (31)", action: "Go action" };
  it("translates the title and the action, keeping Go's text as the technical detail", () => {
    setLanguage("pt-BR");
    const d = describeError(Object.assign(new Error("x"), { cause: info }));
    expect(d.what).toBe("O Windows recusou o pedido");
    expect(d.action).toMatch(/^Confira os cabos/);
    expect(d.technical).toBe(info.what);
    expect(d.api).toBe("SetDisplayConfig");
  });
  it("shows an unknown kind as Go sent it", () => {
    expect(fromInfo("fallback", { kind: "other", what: "", action: "" })).toEqual({ what: "fallback", api: undefined, code: undefined, action: undefined });
  });
});
