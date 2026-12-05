import { describe, expect, it } from "vitest";
import { expandPages, parseRanges } from "./ranges";

const ok = (s: string, total?: number) => {
  const r = parseRanges(s, total);
  if (!r.ok) throw new Error(`${s}: ${r.error}`);
  return r.ranges;
};
const err = (s: string, total?: number) => {
  const r = parseRanges(s, total);
  return r.ok ? "ok" : r.error;
};

describe("parseRanges", () => {
  it("parses the documented syntax", () => {
    expect(ok("1-3,5,8-", 10)).toEqual([
      { from: 1, to: 3 },
      { from: 5, to: 5 },
      { from: 8, to: 10 },
    ]);
    expect(ok("-3", 9)).toEqual([{ from: 1, to: 3 }]);
    expect(ok("3-", 3)).toEqual([{ from: 3, to: 3 }]);
  });
  it("accepts whitespace, full-width separators and dashes", () => {
    expect(ok(" 2 - 4 ; 7 ", 9)).toEqual([{ from: 2, to: 4 }, { from: 7, to: 7 }]);
    expect(ok("1，3、5", 9).map((r) => r.from)).toEqual([1, 3, 5]);
    expect(ok("2–4", 9)).toEqual([{ from: 2, to: 4 }]);
    expect(ok("1,,2,", 3)).toHaveLength(2);
  });
  it("keeps typed order and allows overlaps", () => {
    expect(ok("5,1-2,1", 9).map((r) => r.from)).toEqual([5, 1, 1]);
  });
  it("reports errors", () => {
    expect(err("")).toBe("empty");
    expect(err(" , ")).toBe("empty");
    expect(err("0")).toBe("zero");
    expect(err("0-3")).toBe("zero");
    expect(err("5-3")).toBe("backwards");
    expect(err("a")).toBe("invalid");
    expect(err("1-2-3")).toBe("invalid");
    expect(err("-")).toBe("invalid");
    expect(err("1.5")).toBe("invalid");
    expect(err("-5-")).toBe("invalid");
    expect(err("11", 10)).toBe("beyond");
    expect(err("3-12", 10)).toBe("beyond");
  });
  it("checks syntax only without a page count", () => {
    expect(err("1-3,5,8-")).toBe("ok");
    expect(err("999")).toBe("ok");
    expect(err("5-3")).toBe("backwards");
  });
  it("names the offending token", () => {
    const r = parseRanges("1, x ,3");
    expect(r).toEqual({ ok: false, error: "invalid", token: "x" });
  });
});

describe("expandPages", () => {
  it("lists pages in order once each", () => {
    expect(expandPages([{ from: 3, to: 4 }, { from: 1, to: 1 }, { from: 4, to: 5 }], 9)).toEqual([3, 4, 1, 5]);
  });
  it("clips open-ended ranges to the page count", () => {
    expect(expandPages([{ from: 8, to: Number.POSITIVE_INFINITY }], 10)).toEqual([8, 9, 10]);
  });
});
