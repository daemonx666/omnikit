import { describe, expect, it } from "vitest";
import { formatAll, parseColor, shades, toHex } from "./color";

const fmt = (s: string) => {
  const c = parseColor(s);
  if (!c) throw new Error("parse failed: " + s);
  return Object.fromEntries(formatAll(c).map((f) => [f.key, f.value]));
};

describe("parseColor", () => {
  it("parses hex in 3/4/6/8 digits, with or without #", () => {
    expect(toHex(parseColor("#f00")!)).toBe("#ff0000");
    expect(toHex(parseColor("#f008")!)).toBe("#ff000088");
    expect(toHex(parseColor("#336699")!)).toBe("#336699");
    expect(toHex(parseColor("336699")!)).toBe("#336699");
    expect(toHex(parseColor("#33669980")!)).toBe("#33669980");
  });
  it("parses functional notations and names", () => {
    expect(toHex(parseColor("rgb(255, 0, 0)")!)).toBe("#ff0000");
    expect(toHex(parseColor("rgba(255 0 0 / 50%)")!)).toBe("#ff000080");
    expect(toHex(parseColor("hsl(120 100% 25%)")!)).toBe("#008000");
    expect(toHex(parseColor("hwb(0 0% 0%)")!)).toBe("#ff0000");
    expect(toHex(parseColor("rebeccapurple")!)).toBe("#663399");
    expect(toHex(parseColor("oklch(62.8% 0.2577 29.23)")!)).toBe("#ff0000");
    expect(toHex(parseColor("lab(54.29 80.8 69.89)")!)).toBe("#ff0000");
  });
  it("rejects garbage and empty", () => {
    expect(parseColor("")).toBeNull();
    expect(parseColor("not a color")).toBeNull();
    expect(parseColor("#12")).toBeNull();
  });
});

describe("formatAll", () => {
  it("converts red", () => {
    const f = fmt("#ff0000");
    expect(f.hex).toBe("#ff0000");
    expect(f.rgb).toBe("rgb(255, 0, 0)");
    expect(f.hsl).toBe("hsl(0, 100%, 50%)");
    expect(f.hsv).toBe("hsv(0, 100%, 100%)");
    expect(f.hwb).toBe("hwb(0 0% 0%)");
    expect(f.oklch).toBe("oklch(62.8% 0.2577 29.23)");
    expect(f.lab).toMatch(/^lab\(54\.2\d 80\.\d+ 69\.\d+\)$/);
    expect(f.cmyk).toBe("cmyk(0%, 100%, 100%, 0%)");
  });
  it("handles black (hue NaN) and white", () => {
    expect(fmt("#000").cmyk).toBe("cmyk(0%, 0%, 0%, 100%)");
    expect(fmt("#000").hsl).toBe("hsl(0, 0%, 0%)");
    expect(fmt("#fff").cmyk).toBe("cmyk(0%, 0%, 0%, 0%)");
  });
  it("keeps alpha", () => {
    const f = fmt("#ff000080");
    expect(f.hex).toBe("#ff000080");
    expect(f.rgb).toBe("rgba(255, 0, 0, 0.502)");
    expect(f.hsl).toContain("hsla(");
  });
});

describe("shades", () => {
  it("goes from light to dark and stays in gamut", () => {
    const s = shades(parseColor("#2f6bff")!);
    expect(s).toHaveLength(11);
    const lum = (c: { r: number; g: number; b: number }) => c.r + c.g + c.b;
    expect(lum(s[0])).toBeGreaterThan(lum(s[10]));
    for (const c of s) for (const v of [c.r, c.g, c.b]) expect(v >= 0 && v <= 1).toBe(true);
  });
});
