import { describe, expect, it } from "vitest";
import {
  clipParts,
  editorText,
  highlightLine,
  highlightLines,
  nearestChange,
  overviewMarks,
  reconcileEditorText,
  replaceEditorSelection,
  scrollRatio,
  type OverviewChange,
} from "./presentation";
const options = { ignoreCase: false, ignoreWhitespace: false };

describe("intraline changes", () => {
  it("highlights separate edits precisely and reconstructs both sources", () => {
    const oldText = "const timeout = 1000; // old";
    const newText = "const timeout = 2000; // new";
    const result = highlightLine(oldText, newText, options);
    expect(result.left.map((p) => p.text).join("")).toBe(oldText);
    expect(result.right.map((p) => p.text).join("")).toBe(newText);
    expect(result.left.filter((p) => p.changed).map((p) => p.text)).toEqual(["1", "old"]);
    expect(result.right.filter((p) => p.changed).map((p) => p.text)).toEqual(["2", "new"]);
  });
  it("keeps emoji families and combining marks together", () => {
    const result = highlightLine("a👨‍👩‍👧é", "a👨‍👩‍👦è", options);
    expect(
      result.left
        .filter((p) => p.changed)
        .map((p) => p.text)
        .join(""),
    ).toBe("👨‍👩‍👧é");
    expect(
      result.right
        .filter((p) => p.changed)
        .map((p) => p.text)
        .join(""),
    ).toBe("👨‍👩‍👦è");
  });
  it("respects ignore rules without rewriting either side", () => {
    const result = highlightLine("TITLE old", "title\tnew", { ignoreCase: true, ignoreWhitespace: true });
    expect(
      result.left
        .filter((p) => p.changed)
        .map((p) => p.text)
        .join(""),
    ).toBe("old");
    expect(
      result.right
        .filter((p) => p.changed)
        .map((p) => p.text)
        .join(""),
    ).toBe("new");
    expect(result.left.map((p) => p.text).join("")).toBe("TITLE old");
    expect(result.right.map((p) => p.text).join("")).toBe("title\tnew");
  });
  it("bounds long-line and exhausted-budget work while preserving source text", () => {
    const prefix = "x".repeat(15_000);
    const result = highlightLines([{ id: "1:1", oldText: prefix + "😀", newText: prefix + "😁" }], options, 0)["1:1"];
    expect(result.left.map((p) => p.text).join("")).toBe(prefix + "😀");
    expect(result.right.map((p) => p.text).join("")).toBe(prefix + "😁");
    expect(result.left.filter((p) => p.changed)[0].text).toBe("😀");
    expect(
      clipParts([{ text: "a😀b", changed: true }], 2)
        .map((p) => p.text)
        .join(""),
    ).toBe("a…");
  });
});

describe("bounded change overview", () => {
  const changes: OverviewChange[] = Array.from({ length: 10_000 }, (_, id) => ({
    id,
    start: id / 10_000,
    end: (id + 1) / 10_000,
    kind: id % 2 ? "add" : "del",
  }));
  it("caps DOM marks while retaining every change and the final block", () => {
    const marks = overviewMarks(changes);
    expect(marks.length).toBeLessThanOrEqual(100);
    expect(marks.reduce((sum, mark) => sum + mark.count, 0)).toBe(10_000);
    expect(marks[marks.length - 1].lastId).toBe(9999);
    expect(marks.every((mark) => mark.start >= 0 && mark.end <= 1 && mark.end >= mark.start)).toBe(true);
  });
  it("finds the nearest actual change, including empty and edge positions", () => {
    expect(nearestChange([], 0.5)).toBe(-1);
    expect(nearestChange(changes, -1)).toBe(0);
    expect(nearestChange(changes, 2)).toBe(9999);
    expect(
      nearestChange(
        [
          { id: 4, start: 0.1, end: 0.2, kind: "mod" },
          { id: 8, start: 0.8, end: 0.9, kind: "add" },
        ],
        0.6,
      ),
    ).toBe(8);
  });
});

describe("source-faithful textarea editing", () => {
  it("maps LF textarea selections onto CRLF source offsets", () => {
    expect(replaceEditorSelection("a\r\nb\r\nc", 2, 3, "B\nnext")).toBe("a\r\nB\r\nnext\r\nc");
    expect(replaceEditorSelection("a\r\nb\r\nc", 1, 4, "")).toBe("ac");
  });
  it("preserves untouched mixed endings during typing, pasting and deleting", () => {
    const original = "a\r\nb\nc\r\n";
    expect(editorText(original)).toBe("a\nb\nc\n");
    expect(reconcileEditorText(original, "a\nB\nc\n")).toBe("a\r\nB\nc\r\n");
    expect(reconcileEditorText(original, "a\nb\nc")).toBe("a\r\nb\nc");
    expect(reconcileEditorText(original, "a\nb\nc\nnew\n")).toBe("a\r\nb\nc\r\nnew\r\n");
    expect(reconcileEditorText(original, editorText(original))).toBe(original);
    expect(reconcileEditorText("a😀\r\nb", "a😁\nb")).toBe("a😁\r\nb");
  });
  it("handles empty sources and bounded scroll ratios", () => {
    expect(reconcileEditorText("", "first\n")).toBe("first\n");
    expect(scrollRatio(50, 200, 100)).toBe(0.5);
    expect(scrollRatio(10, 100, 100)).toBe(0);
    expect(scrollRatio(Infinity, 200, 100)).toBe(0);
    expect(scrollRatio(50, NaN, 100)).toBe(0);
    expect(scrollRatio(-5, 200, 100)).toBe(0);
    expect(scrollRatio(200, 200, 100)).toBe(1);
  });
});
