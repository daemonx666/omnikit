import { describe, expect, it } from "vitest";
import { computeLayout, maxPageHeight, type LayoutInput } from "./layout";

const measure = (s: string) => [...s].length * 10;
const style = (lineHeight: number) => ({ measure, lineHeight });
const base = (over: Partial<LayoutInput> = {}): LayoutInput => ({
  text: "",
  title: "",
  footer: "",
  width: 120, // inner width 100 with padding 10 -> 10 chars per line
  padding: 10,
  body: style(20),
  titleStyle: style(30),
  footerStyle: style(12),
  gap: 8,
  maxPageHeight: 1000,
  ...over,
});

describe("computeLayout", () => {
  it("lays out one page with title, body and footer", () => {
    const l = computeLayout(base({ text: "0123456789ab", title: "Title", footer: "foot" }));
    expect(l.pages).toHaveLength(1);
    const p = l.pages[0];
    expect(p.titleLines).toEqual(["Title"]);
    expect(p.bodyLines).toEqual(["0123456789", "ab"]);
    expect(p.footerLines).toEqual(["foot"]);
    // padding + title(30 + gap 8) + 2 body lines + footer(12 + gap 8) + padding
    expect(p.height).toBe(10 + 38 + 40 + 20 + 10);
    expect(p.bodyTop).toBe(48);
    expect(p.footerTop).toBe(p.height - 10 - 12);
  });
  it("omits title and footer blocks when empty", () => {
    const p = computeLayout(base({ text: "abc" })).pages[0];
    expect(p.height).toBe(10 + 20 + 10);
    expect(p.titleLines).toEqual([]);
    expect(p.footerLines).toEqual([]);
  });
  it("wraps long titles and footers", () => {
    const p = computeLayout(base({ text: "x", title: "a".repeat(25), footer: "b".repeat(15) })).pages[0];
    expect(p.titleLines).toHaveLength(3);
    expect(p.footerLines).toHaveLength(2);
  });
  it("honours the minimum height", () => {
    expect(computeLayout(base({ text: "a", minHeight: 300 })).pages[0].height).toBe(300);
  });
  it("splits a tall text into several pages within the limit", () => {
    const text = Array.from({ length: 100 }, (_, i) => `l${i}`).join("\n");
    const l = computeLayout(base({ text, title: "T", footer: "f", maxPageHeight: 300 }));
    expect(l.pages.length).toBeGreaterThan(5);
    for (const p of l.pages) expect(p.height).toBeLessThanOrEqual(300);
    expect(l.overflow).toBe(false);
    expect(l.pages.slice(1).every((p) => p.titleLines.length === 0)).toBe(true);
    expect(l.pages.every((p) => p.footerLines.length === 1)).toBe(true);
    const all = l.pages.flatMap((p) => p.bodyLines).filter(Boolean);
    expect(all).toEqual(text.split("\n"));
  });
  it("does not start a continuation page with blank lines", () => {
    const text = ["a", "", "", "b", "", "", "c"].join("\n");
    const l = computeLayout(base({ text, maxPageHeight: 10 + 20 * 2 + 10 }));
    for (const p of l.pages.slice(1)) expect(p.bodyLines[0]).not.toBe("");
    expect(l.pages.flatMap((p) => p.bodyLines).filter(Boolean)).toEqual(["a", "b", "c"]);
  });
  it("flags overflow when even one line cannot fit", () => {
    const l = computeLayout(base({ text: "a", title: "t", maxPageHeight: 50 }));
    expect(l.overflow).toBe(true);
    expect(l.pages.length).toBeGreaterThanOrEqual(1);
  });
  it("handles empty text", () => {
    const l = computeLayout(base({ title: "T" }));
    expect(l.pages).toHaveLength(1);
    expect(l.pages[0].bodyLines).toEqual([]);
  });
  it("keeps every page under 16000 canvas pixels at pixel ratio 2", () => {
    const text = "行\n".repeat(2000);
    const l = computeLayout(base({ text, maxPageHeight: maxPageHeight(2) }));
    expect(maxPageHeight(2)).toBe(8000);
    expect(l.pages.length).toBe(Math.ceil(l.pages.length));
    for (const p of l.pages) expect(p.height * 2).toBeLessThanOrEqual(16000);
    expect(l.pages.length).toBeGreaterThan(5);
  });
});
