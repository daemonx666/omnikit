import { describe, expect, it } from "vitest";
import { annotatedName, arrowHead, boxBlur, clampBox, History, nextBadge, pixelate, rectFrom, unitFor, worthKeeping, type Pixels, type Shape } from "./annotate";

function img(w: number, h: number, f: (x: number, y: number) => [number, number, number, number]): Pixels {
  const data = new Uint8ClampedArray(w * h * 4);
  for (let y = 0; y < h; y++)
    for (let x = 0; x < w; x++) {
      const [r, g, b, a] = f(x, y);
      data.set([r, g, b, a], (y * w + x) * 4);
    }
  return { data, width: w, height: h };
}
const px = (p: Pixels, x: number, y: number) => Array.from(p.data.slice((y * p.width + x) * 4, (y * p.width + x) * 4 + 4));

describe("History", () => {
  it("undoes and redoes", () => {
    const h = new History<number[]>([]);
    h.push([1]);
    h.push([1, 2]);
    expect(h.canUndo).toBe(true);
    expect(h.undo()).toEqual([1]);
    expect(h.undo()).toEqual([]);
    expect(h.canUndo).toBe(false);
    expect(h.undo()).toEqual([]);
    expect(h.redo()).toEqual([1]);
    expect(h.redo()).toEqual([1, 2]);
    expect(h.canRedo).toBe(false);
  });
  it("a new action clears redo", () => {
    const h = new History<string>("a");
    h.push("b");
    h.undo();
    h.push("c");
    expect(h.canRedo).toBe(false);
    expect(h.value).toBe("c");
  });
  it("reset clears everything", () => {
    const h = new History<number>(0);
    h.push(1);
    h.reset(5);
    expect(h.value).toBe(5);
    expect(h.canUndo).toBe(false);
  });
});

describe("badges and shapes", () => {
  const badge = (n: number): Shape => ({ kind: "badge", x: 0, y: 0, n, color: "#f00", width: 3 });
  it("numbers badges after the highest existing one", () => {
    expect(nextBadge([])).toBe(1);
    expect(nextBadge([badge(1), badge(2)])).toBe(3);
    expect(nextBadge([badge(1), badge(5)])).toBe(6);
  });
  it("drops accidental clicks", () => {
    expect(worthKeeping({ kind: "arrow", x1: 0, y1: 0, x2: 1, y2: 1, color: "", width: 1 })).toBe(false);
    expect(worthKeeping({ kind: "rect", x: 0, y: 0, w: 10, h: 2, color: "", width: 1 })).toBe(false);
    expect(worthKeeping({ kind: "rect", x: 0, y: 0, w: 10, h: 10, color: "", width: 1 })).toBe(true);
    expect(worthKeeping({ kind: "text", x: 0, y: 0, text: "  ", color: "", width: 1 })).toBe(false);
    expect(worthKeeping({ kind: "pen", points: [[0, 0]], color: "", width: 1 })).toBe(false);
  });
  it("normalises rectangles dragged backwards", () => {
    expect(rectFrom(50, 40, 10, 5)).toEqual({ x: 10, y: 5, w: 40, h: 35 });
  });
  it("scales with image size", () => {
    expect(unitFor(800, 600)).toBe(1);
    expect(unitFor(3000, 2000)).toBe(3);
  });
  it("puts arrow barbs behind the tip", () => {
    const [a, b] = arrowHead(0, 0, 100, 0, 10);
    expect(a[0]).toBeLessThan(100);
    expect(b[0]).toBeLessThan(100);
    expect(a[1]).toBeCloseTo(-b[1]);
  });
});

describe("effects", () => {
  it("pixelate averages each block", () => {
    const p = img(4, 2, (x) => (x < 2 ? [0, 0, 0, 255] : [200, 100, 50, 255]));
    pixelate(p, 4);
    // single 4x2 block: average of half black, half colour
    expect(px(p, 0, 0)).toEqual([100, 50, 25, 255]);
    expect(px(p, 3, 1)).toEqual([100, 50, 25, 255]);
  });
  it("pixelate keeps block boundaries and handles partial blocks", () => {
    const p = img(5, 1, (x) => [x * 50, 0, 0, 255]);
    pixelate(p, 2);
    expect(px(p, 0, 0)[0]).toBe(px(p, 1, 0)[0]);
    expect(px(p, 2, 0)[0]).toBe(px(p, 3, 0)[0]);
    expect(px(p, 4, 0)[0]).toBe(200);
  });
  it("blur smooths a hard edge but keeps flat areas", () => {
    const p = img(20, 4, (x) => (x < 10 ? [0, 0, 0, 255] : [255, 255, 255, 255]));
    boxBlur(p, 2);
    expect(px(p, 0, 1)[0]).toBe(0);
    expect(px(p, 19, 1)[0]).toBe(255);
    const mid = px(p, 9, 1)[0];
    expect(mid).toBeGreaterThan(20);
    expect(mid).toBeLessThan(235);
    expect(px(p, 5, 1)[3]).toBe(255);
  });
  it("blur and pixelate survive empty images", () => {
    const e: Pixels = { data: new Uint8ClampedArray(0), width: 0, height: 0 };
    expect(() => boxBlur(e, 3)).not.toThrow();
    expect(() => pixelate(e, 3)).not.toThrow();
  });
});

describe("clampBox and names", () => {
  it("clamps to the canvas", () => {
    expect(clampBox({ x: -5.5, y: 10.2, w: 30, h: 1000 }, 100, 50)).toEqual({ x: 0, y: 10, w: 25, h: 40 });
    expect(clampBox({ x: 200, y: 0, w: 10, h: 10 }, 100, 50)).toBeNull();
  });
  it("names the output", () => {
    expect(annotatedName("Screen Shot.jpg")).toBe("Screen Shot-annotated.png");
    expect(annotatedName("")).toBe("screenshot-annotated.png");
  });
});
