import { describe, expect, it } from "vitest";
import { defaultImageBox, dragBox, isTinyBox, keepInside, moveBox, pointerFraction, resizeKeepAspect } from "./boxes";

describe("boxes", () => {
  it("keeps boxes inside the page", () => {
    expect(keepInside({ x: -0.2, y: 0.95, w: 0.3, h: 0.1 })).toEqual({ x: 0, y: 0.9, w: 0.3, h: 0.1 });
    expect(keepInside({ x: 0.9, y: 0, w: 0.3, h: 0.1 }).x).toBeCloseTo(0.7);
    expect(keepInside({ x: 0, y: 0, w: 2, h: 3 })).toEqual({ x: 0, y: 0, w: 1, h: 1 });
  });
  it("moves with clamping", () => {
    const b = moveBox({ x: 0.5, y: 0.5, w: 0.2, h: 0.1 }, 0.5, -1);
    expect(b.x).toBeCloseTo(0.8);
    expect(b.y).toBe(0);
  });
  it("resizes keeping the image aspect ratio", () => {
    // image 2:1 on a page 3:4 → height fraction = w * (3/4) / 2
    const b = resizeKeepAspect({ x: 0.1, y: 0.1, w: 0.2, h: 0.05 }, 0.4, 2, 3 / 4);
    expect(b.w).toBe(0.4);
    expect(b.h).toBeCloseTo(0.15);
    expect(b.x).toBe(0.1);
  });
  it("does not grow past the page edge or below the minimum", () => {
    const big = resizeKeepAspect({ x: 0.8, y: 0.1, w: 0.1, h: 0.05 }, 0.9, 2, 1);
    expect(big.x + big.w).toBeLessThanOrEqual(1 + 1e-9);
    const tall = resizeKeepAspect({ x: 0, y: 0.9, w: 0.1, h: 0.05 }, 0.9, 1, 1);
    expect(tall.y + tall.h).toBeLessThanOrEqual(1 + 1e-9);
    expect(resizeKeepAspect({ x: 0, y: 0, w: 0.1, h: 0.1 }, 0, 1, 1).w).toBeGreaterThanOrEqual(0.03);
  });
  it("normalizes drags in any direction and clips", () => {
    expect(dragBox(0.5, 0.6, 0.2, 0.1)).toEqual({ x: 0.2, y: 0.1, w: 0.3, h: 0.5 });
    expect(dragBox(-1, 0.5, 2, 0.5)).toEqual({ x: 0, y: 0.5, w: 1, h: 0 });
  });
  it("converts pointer positions", () => {
    const rect = { left: 100, top: 50, width: 200, height: 400 };
    expect(pointerFraction(200, 250, rect)).toEqual({ x: 0.5, y: 0.5 });
    expect(pointerFraction(0, 1000, rect)).toEqual({ x: 0, y: 1 });
  });
  it("places a new image inside the page", () => {
    const b = defaultImageBox(3, 0.7);
    expect(b.w).toBeCloseTo(0.3);
    expect(b.x + b.w).toBeLessThanOrEqual(1);
    expect(b.y + b.h).toBeLessThanOrEqual(1);
    expect(b.x).toBeCloseTo(0.35);
  });
  it("ignores tiny drags", () => {
    expect(isTinyBox({ x: 0, y: 0, w: 0.002, h: 0.5 }, 600, 800)).toBe(true);
    expect(isTinyBox({ x: 0, y: 0, w: 0.1, h: 0.1 }, 600, 800)).toBe(false);
  });
});
