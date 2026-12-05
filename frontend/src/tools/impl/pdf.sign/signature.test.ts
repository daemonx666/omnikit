import { describe, expect, it } from "vitest";
import { alphaBounds, todayISO } from "./signature";

function image(w: number, h: number, dots: [number, number][]) {
  const d = new Uint8ClampedArray(w * h * 4);
  for (const [x, y] of dots) d[(y * w + x) * 4 + 3] = 255;
  return d;
}

describe("alphaBounds", () => {
  it("finds the drawn area", () => {
    expect(alphaBounds(image(10, 8, [[2, 3], [6, 5]]), 10, 8)).toEqual({ x: 2, y: 3, w: 5, h: 3 });
  });
  it("is null for a blank image", () => {
    expect(alphaBounds(image(4, 4, []), 4, 4)).toBeNull();
  });
  it("ignores faint pixels", () => {
    const d = image(4, 4, [[1, 1]]);
    d[(3 * 4 + 3) * 4 + 3] = 3;
    expect(alphaBounds(d, 4, 4)).toEqual({ x: 1, y: 1, w: 1, h: 1 });
  });
  it("handles a single pixel on the edge", () => {
    expect(alphaBounds(image(3, 3, [[2, 2]]), 3, 3)).toEqual({ x: 2, y: 2, w: 1, h: 1 });
  });
});

describe("todayISO", () => {
  it("pads month and day", () => {
    expect(todayISO(new Date(2026, 0, 5))).toBe("2026-01-05");
    expect(todayISO(new Date(2026, 11, 31))).toBe("2026-12-31");
  });
});
