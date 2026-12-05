import { describe, expect, it } from "vitest";
import { clampRect, fitRatioRect, formatFor, moveRect, outName, parseRatio, resizeRect, setHeight, setWidth } from "./crop";

const W = 1000;
const H = 600;

describe("clamp and move", () => {
  it("keeps the rect inside the image", () => {
    expect(clampRect({ x: -20, y: 590, w: 3000, h: 50 }, W, H)).toEqual({ x: 0, y: 550, w: 1000, h: 50 });
  });
  it("enforces a minimum size and integers", () => {
    expect(clampRect({ x: 10.4, y: 10.6, w: 0, h: -5 }, W, H)).toEqual({ x: 10, y: 11, w: 1, h: 1 });
  });
  it("cannot be moved out", () => {
    expect(moveRect({ x: 100, y: 100, w: 200, h: 100 }, 5000, -5000, W, H)).toEqual({ x: 800, y: 0, w: 200, h: 100 });
  });
});

describe("ratios", () => {
  it("parses presets and custom input", () => {
    expect(parseRatio("16:9")).toBeCloseTo(16 / 9);
    expect(parseRatio(" 3 : 2 ")).toBeCloseTo(1.5);
    expect(parseRatio("free")).toBeNull();
    expect(parseRatio("0:5")).toBeNull();
    expect(parseRatio("")).toBeNull();
  });
  it("fits the biggest centred rect", () => {
    expect(fitRatioRect(W, H, 1)).toEqual({ x: 200, y: 0, w: 600, h: 600 });
    const r = fitRatioRect(W, H, 9 / 16);
    expect(r.h).toBe(600);
    expect(Math.abs(r.w / r.h - 9 / 16)).toBeLessThan(0.01);
    expect(fitRatioRect(100, 100, 2)).toEqual({ x: 0, y: 25, w: 100, h: 50 });
  });
});

describe("resizeRect", () => {
  const r = { x: 100, y: 100, w: 300, h: 200 };
  it("free: moves one edge", () => {
    expect(resizeRect(r, "e", 50, 999, W, H, null)).toEqual({ x: 100, y: 100, w: 350, h: 200 });
    expect(resizeRect(r, "nw", -40, -30, W, H, null)).toEqual({ x: 60, y: 70, w: 340, h: 230 });
  });
  it("free: stops at the image edge and at the minimum size", () => {
    expect(resizeRect(r, "se", 5000, 5000, W, H, null)).toEqual({ x: 100, y: 100, w: 900, h: 500 });
    const tiny = resizeRect(r, "e", -5000, 0, W, H, null);
    expect(tiny.w).toBe(4);
    expect(tiny.x).toBe(100);
  });
  it("locked ratio: corner keeps the ratio and the opposite corner", () => {
    const out = resizeRect(r, "se", 60, 0, W, H, 1.5);
    expect(out.x).toBe(100);
    expect(out.y).toBe(100);
    expect(out.w).toBe(360);
    expect(out.h).toBe(240);
    const nw = resizeRect(r, "nw", -30, 0, W, H, 1.5);
    expect(nw.x + nw.w).toBe(400);
    expect(nw.y + nw.h).toBe(300);
    expect(Math.abs(nw.w / nw.h - 1.5)).toBeLessThan(0.02);
  });
  it("locked ratio never leaves the image", () => {
    const out = resizeRect(r, "se", 5000, 5000, W, H, 16 / 9);
    expect(out.x + out.w).toBeLessThanOrEqual(W);
    expect(out.y + out.h).toBeLessThanOrEqual(H);
    expect(Math.abs(out.w / out.h - 16 / 9)).toBeLessThan(0.02);
  });
  it("locked ratio: edge handles stay centred on the other axis", () => {
    const out = resizeRect(r, "e", 100, 0, W, H, 2);
    expect(out.w).toBe(400);
    expect(out.h).toBe(200);
    expect(out.y).toBe(100);
    const n = resizeRect(r, "s", 0, 100, W, H, 1.5);
    expect(n.h).toBe(300);
    expect(n.w).toBe(450);
  });
});

describe("numeric fields", () => {
  const r = { x: 10, y: 10, w: 100, h: 50 };
  it("width/height edit keeps the ratio when locked", () => {
    expect(setWidth(r, 200, W, H, 2)).toEqual({ x: 10, y: 10, w: 200, h: 100 });
    expect(setHeight(r, 80, W, H, 2)).toEqual({ x: 10, y: 10, w: 160, h: 80 });
  });
  it("free edit changes one side only", () => {
    expect(setWidth(r, 300, W, H, null)).toEqual({ x: 10, y: 10, w: 300, h: 50 });
  });
  it("is limited by the image size", () => {
    const out = setWidth(r, 5000, W, H, 2);
    expect(out.w).toBeLessThanOrEqual(W);
    expect(out.h).toBeLessThanOrEqual(H);
    expect(out.x + out.w).toBeLessThanOrEqual(W);
  });
});

describe("export names", () => {
  it("uses the same format when a canvas can write it", () => {
    expect(formatFor("a.JPG")).toBe("jpeg");
    expect(formatFor("a.webp")).toBe("webp");
    expect(formatFor("a.png")).toBe("png");
  });
  it("falls back to PNG", () => {
    expect(formatFor("a.bmp")).toBe("png");
    expect(formatFor("noext")).toBe("png");
  });
  it("builds names", () => {
    expect(outName("my.photo.jpeg", "jpeg")).toBe("my.photo-cropped.jpg");
    expect(outName("", "png")).toBe("image-cropped.png");
  });
});
