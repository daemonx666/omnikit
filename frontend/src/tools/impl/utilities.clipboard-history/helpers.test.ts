import { describe, expect, it } from "vitest";
import { ago, clampInt, clipDisplay, fileName, moveIndex, quickPickIndex } from "./helpers";

const key = (k: string, o: Partial<Record<"metaKey" | "ctrlKey" | "altKey" | "shiftKey", boolean>> = {}) => ({
  key: k,
  metaKey: false,
  ctrlKey: false,
  altKey: false,
  shiftKey: false,
  ...o,
});

describe("ago", () => {
  const now = 1_000_000_000_000;
  it("buckets by age", () => {
    expect(ago(now - 5_000, now).unit).toBe("now");
    expect(ago(now + 5_000, now).unit).toBe("now"); // clock skew
    expect(ago(now - 90_000, now)).toEqual({ unit: "minutes", n: 2 });
    expect(ago(now - 3 * 3600_000, now)).toEqual({ unit: "hours", n: 3 });
    expect(ago(now - 2 * 86400_000, now)).toEqual({ unit: "days", n: 2 });
    expect(ago(now - 30 * 86400_000, now).unit).toBe("date");
  });
});

describe("moveIndex", () => {
  it("wraps and handles empty lists", () => {
    expect(moveIndex(0, 1, 3)).toBe(1);
    expect(moveIndex(2, 1, 3)).toBe(0);
    expect(moveIndex(0, -1, 3)).toBe(2);
    expect(moveIndex(-1, 1, 3)).toBe(0);
    expect(moveIndex(-1, -1, 3)).toBe(2);
    expect(moveIndex(0, 1, 0)).toBe(-1);
  });
});

describe("quickPickIndex", () => {
  it("needs Cmd on macOS and Ctrl elsewhere", () => {
    expect(quickPickIndex(key("1", { metaKey: true }), true)).toBe(0);
    expect(quickPickIndex(key("9", { metaKey: true }), true)).toBe(8);
    expect(quickPickIndex(key("1", { ctrlKey: true }), true)).toBeNull();
    expect(quickPickIndex(key("3", { ctrlKey: true }), false)).toBe(2);
    expect(quickPickIndex(key("3", { metaKey: true }), false)).toBeNull();
  });
  it("ignores 0, letters and extra modifiers", () => {
    expect(quickPickIndex(key("0", { metaKey: true }), true)).toBeNull();
    expect(quickPickIndex(key("a", { metaKey: true }), true)).toBeNull();
    expect(quickPickIndex(key("1", { metaKey: true, shiftKey: true }), true)).toBeNull();
    expect(quickPickIndex(key("1", { metaKey: true, altKey: true }), true)).toBeNull();
    expect(quickPickIndex(key("1"), true)).toBeNull();
  });
});

describe("clampInt", () => {
  it("clamps, rounds and falls back", () => {
    expect(clampInt("20", 10, 5000, 500)).toBe(20);
    expect(clampInt(5, 10, 5000, 500)).toBe(10);
    expect(clampInt(99999, 10, 5000, 500)).toBe(5000);
    expect(clampInt(12.6, 10, 5000, 500)).toBe(13);
    expect(clampInt("", 0, 10, 7)).toBe(0);
    expect(clampInt("abc", 10, 5000, 500)).toBe(500);
    expect(clampInt(undefined, 10, 5000, 500)).toBe(500);
  });
});

describe("fileName / clipDisplay", () => {
  it("handles both separators", () => {
    expect(fileName("/Users/a/b.txt")).toBe("b.txt");
    expect(fileName("C:\\Users\\a\\报告.pdf")).toBe("报告.pdf");
    expect(fileName("/tmp/dir/")).toBe("dir");
  });
  it("cuts long text", () => {
    expect(clipDisplay("abc", 5)).toEqual({ text: "abc", cut: false });
    expect(clipDisplay("abcdef", 3)).toEqual({ text: "abc", cut: true });
  });
});
