import { describe, expect, it } from "vitest";
import { describeError } from "./errors";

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
