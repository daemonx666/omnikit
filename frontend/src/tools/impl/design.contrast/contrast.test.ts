import { describe, expect, it } from "vitest";
import { checks, contrastRatio, formatRatio, over, parseRgb, suggestForeground, toHex } from "./contrast";

const c = (s: string) => parseRgb(s)!;

describe("contrast ratio", () => {
  it("black on white is 21", () => {
    expect(contrastRatio(c("#000"), c("#fff"))).toBeCloseTo(21, 5);
    expect(contrastRatio(c("#fff"), c("#000"))).toBeCloseTo(21, 5);
  });
  it("same color is 1", () => {
    expect(contrastRatio(c("#abc"), c("#abc"))).toBeCloseTo(1, 8);
  });
  it("#777 on white is about 4.48", () => {
    expect(contrastRatio(c("#777"), c("#fff"))).toBeCloseTo(4.48, 2);
    expect(formatRatio(contrastRatio(c("#777"), c("#fff")))).toBe("4.48");
  });
  it("#767676 on white just passes AA (4.54)", () => {
    const r = contrastRatio(c("#767676"), c("#fff"));
    expect(r).toBeCloseTo(4.54, 2);
    expect(checks(r).aaNormal).toBe(true);
    expect(checks(r).aaaNormal).toBe(false);
  });
  it("evaluates all levels", () => {
    const k = checks(3.2);
    expect(k).toEqual({ aaNormal: false, aaLarge: true, aaaNormal: false, aaaLarge: false, nonText: true });
    expect(Object.values(checks(21)).every(Boolean)).toBe(true);
  });
  it("never displays a threshold the real value misses", () => {
    expect(formatRatio(4.499)).toBe("4.49");
    expect(formatRatio(4.5)).toBe("4.50");
    expect(formatRatio(21)).toBe("21.00");
  });
});

describe("alpha", () => {
  it("composites over a base", () => {
    expect(toHex(over(c("#00000080"), c("#fff")))).toBe("#7f7f7f");
  });
});

describe("suggestForeground", () => {
  it("lifts a failing gray to pass AA", () => {
    const s = suggestForeground(c("#999"), c("#fff"), 4.5)!;
    expect(s).not.toBeNull();
    expect(contrastRatio(s, c("#fff"))).toBeGreaterThanOrEqual(4.5);
    expect(contrastRatio(s, c("#fff"))).toBeLessThan(5);
  });
  it("reaches AAA and works on dark backgrounds", () => {
    const s = suggestForeground(c("#555"), c("#222"), 7)!;
    expect(contrastRatio(s, c("#222"))).toBeGreaterThanOrEqual(7);
  });
  it("keeps an already-passing color", () => {
    const s = suggestForeground(c("#000"), c("#fff"), 4.5)!;
    expect(toHex(s)).toBe("#000000");
  });
  it("returns null when unreachable", () => {
    expect(suggestForeground(c("#777"), c("#808080"), 21)).toBeNull();
  });
});
