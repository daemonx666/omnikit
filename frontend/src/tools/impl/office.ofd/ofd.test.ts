import { describe, expect, it } from "vitest";
import { canvasSize, fitZoom, viewSize } from "./ofd";

describe("ofd geometry", () => {
  it("sizes an A4 page at 200 dpi", () => {
    expect(canvasSize(210, 297, 200)).toEqual({ w: 1654, h: 2339 });
  });
  it("caps huge pages", () => {
    const s = canvasSize(5000, 5000, 200, 1_000_000);
    expect(s.w * s.h).toBeLessThanOrEqual(1_000_000 * 1.01);
    expect(Math.abs(s.w - s.h)).toBeLessThanOrEqual(1);
  });
  it("converts to screen pixels", () => {
    expect(viewSize(25.4, 50.8, 1)).toEqual({ w: 96, h: 192 });
    expect(viewSize(25.4, 25.4, 2)).toEqual({ w: 192, h: 192 });
  });
  it("fits width or the whole page", () => {
    const wide = fitZoom(210, 140, 794, 300, false);
    const whole = fitZoom(210, 140, 794, 300, true);
    expect(wide).toBeCloseTo(1, 1);
    expect(whole).toBeLessThan(wide);
    expect(fitZoom(0, 0, 100, 100, true)).toBe(1);
  });
});
