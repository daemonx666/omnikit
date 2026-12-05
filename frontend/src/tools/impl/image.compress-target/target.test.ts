import { describe, expect, it } from "vitest";
import { parseTargetData, targetBytes } from "./target";

describe("targetBytes", () => {
  it("converts KB and MB", () => {
    expect(targetBytes(500, "KB")).toBe(512000);
    expect(targetBytes("1.5", "MB")).toBe(1572864);
  });
  it("rejects empty, negative, NaN and sub-KB values", () => {
    expect(targetBytes(null, "KB")).toBe(0);
    expect(targetBytes("", "KB")).toBe(0);
    expect(targetBytes(-3, "MB")).toBe(0);
    expect(targetBytes("abc", "KB")).toBe(0);
    expect(targetBytes(0.5, "KB")).toBe(0);
  });
});

describe("parseTargetData", () => {
  it("reads the Go result", () => {
    expect(parseTargetData({ size: 10, target: 20, quality: 70, width: 5, height: 4 })).toEqual({
      size: 10,
      target: 20,
      quality: 70,
      width: 5,
      height: 4,
      keptOriginal: false,
    });
  });
  it("ignores other shapes", () => {
    expect(parseTargetData(undefined)).toBeUndefined();
    expect(parseTargetData("x")).toBeUndefined();
    expect(parseTargetData({ size: "1" })).toBeUndefined();
  });
});
