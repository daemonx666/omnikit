import { describe, expect, it } from "vitest";
import { alphaBounds, applyAlpha, bytesToBase64, fillFor, flattenOnColor, maskFromOutput, parseHex, preprocess, refineAlpha } from "./logic";

describe("preprocess", () => {
  it("normalizes per channel into CHW order", () => {
    // 2×2 image: every pixel (255, 128, 0); max = 255.
    const px = new Uint8ClampedArray(16);
    for (let i = 0; i < 4; i++) px.set([255, 128, 0, 255], i * 4);
    const out = preprocess(px, 2, [0.5, 0.5, 0.5], [1, 1, 1]);
    expect(out.length).toBe(12);
    expect(out[0]).toBeCloseTo(0.5); // R plane: 1 - 0.5
    expect(out[4]).toBeCloseTo(128 / 255 - 0.5); // G plane
    expect(out[8]).toBeCloseTo(-0.5); // B plane
  });
  it("uses mean/std and survives an all-black image", () => {
    const px = new Uint8ClampedArray(4 * 4);
    const out = preprocess(px, 2, [0.485, 0.456, 0.406], [0.229, 0.224, 0.225]);
    expect(out[0]).toBeCloseTo(-0.485 / 0.229);
    expect(Number.isFinite(out[8])).toBe(true);
  });
});

describe("maskFromOutput", () => {
  it("min-max normalizes to 0..255", () => {
    expect(Array.from(maskFromOutput([0, 0.5, 1], 3))).toEqual([0, 128, 255]);
  });
  it("flat output gives an empty mask", () => {
    expect(Array.from(maskFromOutput([0.5, 0.5], 2))).toEqual([0, 0]);
  });
});

describe("refineAlpha", () => {
  it("clears noise, keeps the core, smooths between", () => {
    const a = new Uint8Array([0, 5, 128, 250, 255]);
    refineAlpha(a);
    expect(a[0]).toBe(0);
    expect(a[1]).toBe(0);
    expect(a[2]).toBeGreaterThan(100);
    expect(a[2]).toBeLessThan(160);
    expect(a[3]).toBe(255);
    expect(a[4]).toBe(255);
  });
});

describe("applyAlpha / alphaBounds / flatten", () => {
  const w = 4;
  const h = 3;
  const make = () => {
    const px = new Uint8ClampedArray(w * h * 4);
    for (let i = 0; i < w * h; i++) px.set([200, 100, 50, 255], i * 4);
    return px;
  };
  it("multiplies alpha and finds bounds", () => {
    const px = make();
    const mask = new Uint8Array(w * h);
    mask[1 * w + 1] = 255;
    mask[1 * w + 2] = 255;
    mask[2 * w + 2] = 128;
    mask[0] = 3; // under the threshold
    applyAlpha(px, mask);
    expect(px[(1 * w + 1) * 4 + 3]).toBe(255);
    expect(px[(2 * w + 2) * 4 + 3]).toBe(128);
    expect(alphaBounds(px, w, h)).toEqual({ x: 1, y: 1, w: 2, h: 2 });
  });
  it("returns null for an empty mask and throws on a size mismatch", () => {
    const px = make();
    applyAlpha(px, new Uint8Array(w * h));
    expect(alphaBounds(px, w, h)).toBeNull();
    expect(() => applyAlpha(px, new Uint8Array(3))).toThrow();
  });
  it("flattens onto a color", () => {
    const px = new Uint8ClampedArray([255, 0, 0, 128, 0, 0, 0, 0]);
    flattenOnColor(px, [0, 255, 0]);
    expect(Array.from(px)).toEqual([128, 127, 0, 255, 0, 255, 0, 255]);
  });
});

describe("colors", () => {
  it("parses hex and decides the fill", () => {
    expect(parseHex("#ff8000")).toEqual([255, 128, 0]);
    expect(parseHex("red")).toBeNull();
    expect(fillFor("transparent", "png")).toBeNull();
    expect(fillFor("transparent", "jpg")).toEqual([255, 255, 255]);
    expect(fillFor("#000000", "png")).toEqual([0, 0, 0]);
  });
  it("base64-encodes large buffers", () => {
    const big = new Uint8Array(100000).fill(65);
    expect(atob(bytesToBase64(big)).length).toBe(100000);
  });
});
