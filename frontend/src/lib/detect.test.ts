import { describe, expect, it } from "vitest";
import { detect } from "./detect";

const kind = (s: string) => detect(s)?.kind ?? null;

describe("clipboard detection", () => {
  it("detects JSON objects and arrays", () => {
    expect(kind('{"a":1}')).toBe("json");
    expect(kind("  [1, 2, 3]\n")).toBe("json");
    expect(kind("{not json}")).toBe(null);
  });
  it("detects JWTs", () => {
    const jwt =
      "eyJhbGciOiJIUzI1NiIsInR5cCI6IkpXVCJ9.eyJzdWIiOiIxMjM0NTY3ODkwIn0.dozjgNryP4J3jVmNHl0w5N_XgL0n3I9PlFUP0THsR8U";
    expect(kind(jwt)).toBe("jwt");
    expect(kind("a.b.c")).toBe(null);
  });
  it("detects plausible timestamps only", () => {
    expect(kind("1733380000")).toBe("timestamp");
    expect(kind("1733380000123")).toBe("timestamp");
    expect(kind("1234567890123456")).toBe(null);
    expect(kind("0000000001")).toBe(null);
  });
  it("detects URLs and colors", () => {
    expect(kind("https://github.com/daemonx666/omnikit")).toBe("url");
    expect(kind("#2f6bff")).toBe("color");
    expect(kind("rgb(47, 107, 255)")).toBe("color");
  });
  it("detects Base64 text but not plain words", () => {
    expect(kind(btoa("hello OmniKit, local first!"))).toBe("base64");
    expect(kind("abcdefghijklmnop")).toBe(null);
  });
  it("ignores empty input", () => {
    expect(detect("")).toBe(null);
    expect(detect(null)).toBe(null);
  });
});
