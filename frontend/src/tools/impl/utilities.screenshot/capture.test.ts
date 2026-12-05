import { describe, expect, it } from "vitest";
import { addRecent, captureFileName, clampRect, loupePlacement, loupeSource, rectBetween, selectionPixels, toFractions, toHexRgb } from "./capture";

const c = (path: string, at = 1) => ({ path, width: 1, height: 1, at });

describe("recent captures", () => {
  it("puts the newest first, drops duplicates and caps the list", () => {
    let l = [c("a"), c("b")];
    l = addRecent(l, c("b", 2));
    expect(l.map((x) => x.path)).toEqual(["b", "a"]);
    l = addRecent(l, c("x"), 2);
    expect(l.map((x) => x.path)).toEqual(["x", "b"]);
  });
});

describe("file names", () => {
  it("uses local time with padding", () => {
    expect(captureFileName(new Date(2026, 0, 5, 3, 4, 9).getTime())).toBe("screenshot-20260105-030409.png");
  });
});

describe("rectangles", () => {
  it("normalizes corners in any order", () => {
    expect(rectBetween(10, 40, 4, 8)).toEqual({ x: 4, y: 8, w: 6, h: 32 });
  });
  it("clamps into the image and rejects empty results", () => {
    expect(clampRect({ x: -5, y: 5, w: 20, h: 100 }, 10, 50)).toEqual({ x: 0, y: 5, w: 10, h: 45 });
    expect(clampRect({ x: 60, y: 0, w: 5, h: 5 }, 50, 50)).toBeNull();
  });
  it("converts to fractions and clamps them", () => {
    expect(toFractions({ x: 50, y: 25, w: 100, h: 50 }, 200, 100)).toEqual([0.25, 0.25, 0.75, 0.75]);
    expect(toFractions({ x: -10, y: 0, w: 400, h: 10 }, 200, 100)).toEqual([0, 0, 1, 0.1]);
    expect(toFractions({ x: 0, y: 0, w: 1, h: 1 }, 0, 0)).toEqual([0, 0, 0, 0]);
  });
  it("reports the selection size in image pixels (DPI independent)", () => {
    // overlay 1000 CSS px wide showing a 2000 px capture (a 200% display)
    expect(selectionPixels({ x: 0, y: 0, w: 100, h: 50 }, 1000, 500, 2000, 1000)).toEqual({ w: 200, h: 100 });
    expect(selectionPixels({ x: 0, y: 0, w: 0, h: 0 }, 1000, 500, 2000, 1000)).toEqual({ w: 1, h: 1 });
  });
});

describe("loupe", () => {
  it("centres the source square on the pixel under the cursor", () => {
    expect(loupeSource(0.5, 0.5, 100, 50)).toEqual({ x: 45, y: 20, n: 11, cx: 50, cy: 25 });
    expect(loupeSource(1, 1, 100, 50)).toMatchObject({ cx: 99, cy: 49 });
    expect(loupeSource(-1, 0, 100, 50)).toMatchObject({ cx: 0, x: -5 });
  });
  it("flips to the other side of the cursor near the screen edges", () => {
    expect(loupePlacement(100, 100, 1000, 800, 120)).toEqual({ left: 118, top: 118 });
    expect(loupePlacement(950, 780, 1000, 800, 120)).toEqual({ left: 812, top: 642 });
    expect(loupePlacement(5, 5, 100, 100, 120).left).toBe(0);
  });
  it("formats hex", () => {
    expect(toHexRgb(47, 107, 255)).toBe("#2F6BFF");
    expect(toHexRgb(-4, 300, 0.4)).toBe("#00FF00");
  });
});
