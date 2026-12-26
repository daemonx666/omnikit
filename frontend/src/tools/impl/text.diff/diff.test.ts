import { describe, expect, it } from "vitest";
import { applyPatch } from "diff";
import {
  adoptBlock,
  canonicalJson,
  changeBlocks,
  decodeTextFile,
  exactPatch,
  MAX_FILE_BYTES,
  MAX_INPUT_LINES,
  validateText,
} from "./diff";
import {
  computeDiff,
  foldRows,
  inlineRows,
  inlineSpans,
  sideRows,
  sideSpans,
  splitLines,
  splitWords,
  unifiedPatch,
  type DiffOptions,
} from "./diff";

const opts = (o: Partial<DiffOptions> = {}): DiffOptions => ({
  mode: "lines",
  ignoreWhitespace: false,
  ignoreCase: false,
  ...o,
});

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
    expect(
      inlineSpans(r.segments)
        .map((s) => s.text)
        .join(""),
    ).toBe("the quickslow brown fox");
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
  it("falls back before tokenizing huge word inputs, including a single long token", () => {
    const r = computeDiff("x".repeat(65_000), "y".repeat(65_000), opts({ mode: "words" }));
    expect(r.mode).toBe("lines");
    expect(r.fellBack).toBe(true);
    expect(r.added).toBe(1);
    expect(r.removed).toBe(1);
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
    expect(
      foldRows(
        Array.from({ length: 5 }, () => ({ kind: "eq" })),
        3,
      ),
    ).toHaveLength(1);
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

describe("local file validation", () => {
  it("decodes UTF-8 and its optional BOM without replacing invalid bytes", () => {
    expect(decodeTextFile(new Uint8Array([0xef, 0xbb, 0xbf, 0xe4, 0xb8, 0xad]))).toBe("中");
    expect(() => decodeTextFile(new Uint8Array([0xff, 0xfe]))).toThrow("invalidUtf8");
    expect(() => decodeTextFile(new Uint8Array([97, 0, 98]))).toThrow("binaryFile");
  });
  it("bounds bytes and line count before expensive comparison", () => {
    expect(() => decodeTextFile(new Uint8Array(MAX_FILE_BYTES + 1))).toThrow("tooLarge");
    expect(() => validateText("中".repeat(Math.ceil(MAX_FILE_BYTES / 3)))).toThrow("tooLarge");
    expect(() => validateText("a\n".repeat(MAX_INPUT_LINES))).not.toThrow();
    expect(() => validateText("a\n".repeat(MAX_INPUT_LINES + 1))).toThrow("tooManyLines");
  });
});

describe("structured JSON comparison", () => {
  it("ignores nested object ordering while preserving array ordering", () => {
    const source = '{"z":{"b":2,"a":1},"a":[{"y":2,"x":1},3]}';
    const reordered = '{"a":[{"x":1,"y":2},3],"z":{"a":1,"b":2}}';
    expect(canonicalJson(source)).toBe(canonicalJson(reordered));
    expect(canonicalJson("[1,2]")).not.toBe(canonicalJson("[2,1]"));
    expect(source).toBe('{"z":{"b":2,"a":1},"a":[{"y":2,"x":1},3]}');
  });
  it("keeps large IDs precise, normalizes escaped strings, and handles special keys", () => {
    expect(canonicalJson('{"id":9007199254740992}')).not.toBe(canonicalJson('{"id":9007199254740993}'));
    expect(canonicalJson('{"x":"\\u4e2d"}')).toBe(canonicalJson('{"x":"中"}'));
    expect(JSON.parse(canonicalJson('{"__proto__":1,"constructor":2}'))).toEqual(
      JSON.parse('{"__proto__":1,"constructor":2}'),
    );
  });
  it("does not hide earlier values behind duplicate object keys", () => {
    expect(() => canonicalJson('{"a":1,"a":2}')).toThrow("duplicate");
    expect(() => canonicalJson('{"cfg":{"a":1,"\\u0061":2}}')).toThrow("duplicate");
    expect(() => canonicalJson('[{"a":1},{"a":2}]')).not.toThrow();
  });
  it("bounds canonical expansion of compact and deeply nested arrays", () => {
    expect(() => canonicalJson("[" + "1,".repeat(50000) + "0]")).toThrow("tooManyLines");
    expect(() => canonicalJson("[".repeat(120) + "1,".repeat(10000) + "0" + "]".repeat(120))).toThrow("tooLarge");
  });
  it("rejects invalid, empty, trailing and excessively nested JSON", () => {
    for (const source of ["", "{", '{"x":}', "{}[]", "[".repeat(130) + "0" + "]".repeat(130)]) {
      expect(() => canonicalJson(source)).toThrow();
    }
  });
});

describe("safe per-block adoption", () => {
  const blocks = (a: string, b: string) => changeBlocks(computeDiff(a, b, opts()).segments, a, b);
  it("changes only one hunk in either direction, preserving CRLF and source whitespace", () => {
    const a = "head\r\nold\r\nmiddle\r\nlast\r\n";
    const b = "head\r\nnew\r\nmiddle\r\nend\r\n";
    const changes = blocks(a, b);
    expect(changes).toHaveLength(2);
    expect(adoptBlock(a, b, changes[0], "old")).toBe("head\r\nnew\r\nmiddle\r\nlast\r\n");
    expect(adoptBlock(a, b, changes[1], "new")).toBe("head\r\nnew\r\nmiddle\r\nlast\r\n");
  });
  it("adopts insertions, deletions, empty sides and an unterminated EOF", () => {
    for (const [a, b] of [
      ["", "first"],
      ["first", ""],
      ["a", "a\nb"],
      ["a\nb", "a"],
      ["a\n", "a"],
      ["a", "a\n"],
      ["a", "a\nb\n"],
      ["a\nb\n", "a"],
    ]) {
      const changes = blocks(a, b);
      expect(changes).toHaveLength(1);
      expect(adoptBlock(a, b, changes[0], "old")).toBe(b);
      expect(adoptBlock(a, b, changes[0], "new")).toBe(a);
    }
  });
  it("preserves the destination separator when inserting before unchanged content", () => {
    const a = "a\r\nc\r\n";
    const b = "a\r\nb\r\nc\r\n";
    expect(adoptBlock(a, b, blocks(a, b)[0], "old")).toBe(b);
  });
});

describe("source-faithful patch export", () => {
  it("round-trips missing final newlines, CRLF, Unicode and empty inputs", () => {
    for (const [a, b] of [
      ["a", "a\n"],
      ["a\n", "a"],
      ["a\r\nb\r\n", "a\r\n中\r\n"],
      ["", "hello"],
      ["hello", ""],
      ["a\r\n", "a\n"],
    ]) {
      expect(applyPatch(a, exactPatch(a, b), { autoConvertLineEndings: false })).toBe(b);
    }
  });
  it("exports raw JSON formatting and exact case independently of display options", () => {
    const a = '{"b":2,"a":1}';
    const b = '{ "a": 1, "b": 2 }\n';
    expect(canonicalJson(a)).toBe(canonicalJson(b));
    expect(applyPatch(a, exactPatch(a, b, "before.json", "after.json"))).toBe(b);
    expect(exactPatch("same", "same")).toBe("");
    expect(exactPatch("a", "b", "bad\nname", "new\tname")).not.toContain("--- bad\nname");
  });
});
