import { describe, expect, it } from "vitest";
import { MAX_SCROLL_HEIGHT, chunksFor, contentHeight, ensureRowVisible, scrollTopForRow, virtualWindow } from "./vscroll";

const H = 500;
const RH = 25;

describe("virtual window", () => {
  it("is the natural layout when the table fits the cap", () => {
    const w = virtualWindow(25 * 100, H, 10_000, RH, 0);
    expect(w.rowPos).toBeCloseTo(100);
    expect(w.first).toBe(100);
    expect(w.end).toBe(120);
    expect(w.offsetPx).toBeCloseTo(0);
    const half = virtualWindow(25 * 100 + 10, H, 10_000, RH, 2);
    expect(half.first).toBe(98);
    expect(half.offsetPx).toBeCloseTo(-(2 + 10 / 25) * RH);
  });
  it("shows everything for short tables", () => {
    const w = virtualWindow(0, H, 5, RH);
    expect([w.first, w.end, w.contentHeight]).toEqual([0, 5, H]);
    expect(virtualWindow(0, H, 0, RH).end).toBe(0);
  });
  it("caps the spacer height for huge tables and still reaches the last row", () => {
    const total = 50_000_000;
    expect(contentHeight(total, RH, H)).toBe(MAX_SCROLL_HEIGHT + H);
    const maxScroll = MAX_SCROLL_HEIGHT;
    const last = virtualWindow(maxScroll, H, total, RH, 0);
    expect(last.end).toBe(total);
    expect(last.rowPos).toBeCloseTo(total - H / RH);
    const mid = virtualWindow(maxScroll / 2, H, total, RH, 0);
    expect(mid.rowPos).toBeGreaterThan(total / 2 - 100);
    expect(mid.rowPos).toBeLessThan(total / 2);
  });
  it("round-trips row → scrollTop → row", () => {
    for (const total of [1000, 400_000, 30_000_000]) {
      for (const row of [0, 1, Math.floor(total / 3), total - 30]) {
        const st = scrollTopForRow(row, H, total, RH);
        expect(virtualWindow(st, H, total, RH, 0).rowPos).toBeCloseTo(row, 3);
      }
    }
  });
  it("scrolls minimally to reveal a row", () => {
    const total = 10_000;
    const st = scrollTopForRow(100, H, total, RH);
    expect(ensureRowVisible(110, st, H, total, RH)).toBe(st);
    expect(virtualWindow(ensureRowVisible(130, st, H, total, RH), H, total, RH, 0).rowPos).toBeCloseTo(131 - H / RH);
    expect(virtualWindow(ensureRowVisible(50, st, H, total, RH), H, total, RH, 0).rowPos).toBeCloseTo(50);
  });
  it("lists the chunks to load", () => {
    expect(chunksFor(0, 0, 200)).toEqual([]);
    expect(chunksFor(190, 410, 200)).toEqual([0, 1, 2]);
    expect(chunksFor(200, 400, 200)).toEqual([1]);
  });
});
