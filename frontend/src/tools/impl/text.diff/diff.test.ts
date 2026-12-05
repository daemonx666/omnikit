import { describe, expect, it } from "vitest";
import { computeDiff, foldRows, inlineRows, inlineSpans, sideRows, sideSpans, splitLines, splitWords, unifiedPatch, type DiffOptions } from "./diff";

const opts = (o: Partial<DiffOptions> = {}): DiffOptions => ({ mode: "lines", ignoreWhitespace: false, ignoreCase: false, ...o });

describe("splitting", () => {
  it("splits lines without trailing empty entry", () => {
    expect(splitLines("")).toEqual([]);
    expect(splitLines("a\nb\n")).toEqual(["a", "b"]);
    expect(splitLines("a\r\nb")).toEqual(["a", "b"]);
    expect(splitLines("\n")).toEqual([""]);
  });
  it("splits words, CJK characters and punctuation", () => {
    expect(splitWords("Hello, 世界 foo_bar")).toEqual(["Hello", ",", " ", "世", "界", " ", "foo_bar"]);
  });
});

describe("line diff", () => {
  it("detects identical texts", () => {
    const r = computeDiff("a\nb", "a\nb", opts());
    expect(r.identical).toBe(true);
    expect(r.added + r.removed).toBe(0);
  });
  it("counts added and removed lines", () => {
    const r = computeDiff("a\nb\nc\n", "a\nx\nc\nd\n", opts());
    expect(r.removed).toBe(1);
    expect(r.added).toBe(2);
    expect(r.identical).toBe(false);
  });
  it("handles empty sides", () => {
    expect(computeDiff("", "a\nb", opts()).added).toBe(2);
    expect(computeDiff("a\nb", "", opts()).removed).toBe(2);
    expect(computeDiff("", "", opts()).identical).toBe(true);
  });
  it("ignores case and whitespace on request", () => {
    expect(computeDiff("Hello World", "hello  world", opts()).identical).toBe(false);
    expect(computeDiff("Hello World", "hello world", opts({ ignoreCase: true })).identical).toBe(true);
    expect(computeDiff("a  b\n c", "a b\nc", opts({ ignoreWhitespace: true })).identical).toBe(true);
  });
  it("handles CRLF vs LF as equal lines", () => {
    expect(computeDiff("a\r\nb\r\n", "a\nb\n", opts()).identical).toBe(true);
  });
  it("handles 5000 lines quickly", () => {
    const a = Array.from({ length: 5000 }, (_, i) => `line ${i}`);
    const b = a.slice();
    for (let i = 0; i < 5000; i += 100) b[i] = `changed ${i}`;
    b.splice(2500, 0, "inserted");
    const t0 = performance.now();
    const r = computeDiff(a.join("\n"), b.join("\n"), opts());
    expect(performance.now() - t0).toBeLessThan(3000);
    expect(r.added).toBe(51);
    expect(r.removed).toBe(50);
  });
  it("handles two completely different 5000-line texts", () => {
    const a = Array.from({ length: 5000 }, (_, i) => `a${i}`).join("\n");
    const b = Array.from({ length: 5000 }, (_, i) => `b${i}`).join("\n");
    const r = computeDiff(a, b, opts());
    expect(r.added).toBe(5000);
    expect(r.removed).toBe(5000);
  });
});

describe("word and char diff", () => {
  it("diffs words", () => {
    const r = computeDiff("the quick brown fox", "the slow brown fox", opts({ mode: "words" }));
    expect(r.removed).toBe(1);
    expect(r.added).toBe(1);
    const { left, right } = sideSpans(r.segments);
    expect(left.find((s) => s.type === "del")?.text).toBe("quick");
    expect(right.find((s) => s.type === "add")?.text).toBe("slow");
    expect(inlineSpans(r.segments).map((s) => s.text).join("")).toBe("the quickslow brown fox");
  });
  it("word mode with ignoreWhitespace ignores spacing changes", () => {
    expect(computeDiff("a b", "a   b", opts({ mode: "words", ignoreWhitespace: true })).identical).toBe(true);
    expect(computeDiff("a b", "a   b", opts({ mode: "words" })).identical).toBe(false);
  });
  it("diffs chars, emoji as one char", () => {
    const r = computeDiff("a😀b", "a😁b", opts({ mode: "chars" }));
    expect(r.removed).toBe(1);
    expect(r.added).toBe(1);
  });
  it("char mode ignores case", () => {
    expect(computeDiff("ABC", "abc", opts({ mode: "chars", ignoreCase: true })).identical).toBe(true);
  });
  it("falls back to line mode for very large char diffs", () => {
    const r = computeDiff("x".repeat(20000), "y".repeat(20000), opts({ mode: "chars" }));
    expect(r.fellBack).toBe(true);
    expect(r.mode).toBe("lines");
  });
});

describe("rows", () => {
  const r = computeDiff("a\nb\nc\nd", "a\nB\nC\nd\ne", opts());
  it("pairs removed and added lines side by side", () => {
    const rows = sideRows(r.segments);
    expect(rows.map((x) => x.kind)).toEqual(["eq", "mod", "mod", "eq", "add"]);
    expect(rows[1]).toMatchObject({ oldNo: 2, newNo: 2, oldText: "b", newText: "B" });
    expect(rows[4]).toMatchObject({ newNo: 5, newText: "e" });
  });
  it("builds inline rows with line numbers", () => {
    const rows = inlineRows(r.segments);
    expect(rows.map((x) => x.kind + ":" + x.text)).toEqual(["eq:a", "del:b", "del:c", "add:B", "add:C", "eq:d", "add:e"]);
    expect(rows[1].oldNo).toBe(2);
    expect(rows[3].newNo).toBe(2);
  });
  it("folds long unchanged runs", () => {
    const rows = Array.from({ length: 30 }, (_, i) => ({ kind: i === 15 ? "add" : "eq", i }));
    const f = foldRows(rows, 3);
    expect(f.filter((x) => x.fold)).toHaveLength(2);
    expect(f.filter((x) => !x.fold)).toHaveLength(1 + 6);
    expect(foldRows(Array.from({ length: 5 }, () => ({ kind: "eq" })), 3)).toHaveLength(1);
  });
});

describe("unified patch", () => {
  it("is empty when nothing changed", () => {
    expect(unifiedPatch(computeDiff("a", "a", opts()).segments)).toBe("");
  });
  it("produces a valid hunk", () => {
    const r = computeDiff("a\nb\nc\n", "a\nx\nc\n", opts());
    expect(unifiedPatch(r.segments, "old", "new")).toBe("--- old\n+++ new\n@@ -1,3 +1,3 @@\n a\n-b\n+x\n c\n");
  });
  it("splits distant changes into separate hunks and uses 0-length ranges", () => {
    const a = Array.from({ length: 20 }, (_, i) => `l${i}`);
    const b = a.slice();
    b[1] = "X";
    b[18] = "Y";
    const p = unifiedPatch(computeDiff(a.join("\n"), b.join("\n"), opts()).segments);
    expect(p.match(/^@@/gm)).toHaveLength(2);
    expect(unifiedPatch(computeDiff("", "a\nb", opts()).segments)).toBe("--- a.txt\n+++ b.txt\n@@ -0,0 +1,2 @@\n+a\n+b\n");
  });
});
