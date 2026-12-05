import { describe, expect, it } from "vitest";
import { breakLines, graphemes, tokenize, type Measure } from "./linebreak";

// Measuring stub: CJK and emoji are 2 units wide, everything else 1. No canvas needed.
const wide = /[⺀-鿿　-〿＀-￯\u{1f300}-\u{1faff}…—]/u;
const measure: Measure = (s) => graphemes(s).reduce((n, g) => n + (wide.test(g[0] + (g[1] ?? "")) || wide.test(g) ? 2 : 1), 0);
const lines = (text: string, max: number) => breakLines(text, max, measure);

describe("tokenize", () => {
  it("splits CJK per character and keeps Latin words together", () => {
    expect(tokenize("用OmniKit处理").map((u) => u.text)).toEqual(["用", "OmniKit", "处", "理"]);
    expect(tokenize("a b").map((u) => u.text)).toEqual(["a", " ", "b"]);
  });
  it("glues closing punctuation to the previous unit and opening punctuation to the next", () => {
    expect(tokenize("好，吗？").map((u) => u.text)).toEqual(["好，", "吗？"]);
    expect(tokenize("说（好）").map((u) => u.text)).toEqual(["说", "（好）"]);
    expect(tokenize("等……").map((u) => u.text)).toEqual(["等……"]);
    expect(tokenize("“好”").map((u) => u.text)).toEqual(["“好”"]);
  });
  it("treats an emoji sequence as one unit", () => {
    expect(tokenize("a👨‍👩‍👧‍👦b").map((u) => u.text)).toEqual(["a", "👨‍👩‍👧‍👦", "b"]);
  });
});

describe("breakLines", () => {
  it("returns nothing for empty text", () => {
    expect(lines("", 10)).toEqual([]);
  });
  it("breaks between CJK characters", () => {
    expect(lines("你好世界你好世界", 8)).toEqual(["你好世界", "你好世界"]);
    expect(lines("你好世界你", 8)).toEqual(["你好世界", "你"]);
  });
  it("keeps Latin words together", () => {
    expect(lines("hello world foo", 11)).toEqual(["hello world", "foo"]);
    expect(lines("hello world foo", 8)).toEqual(["hello", "world", "foo"]);
  });
  it("splits a word that is longer than a line", () => {
    expect(lines("abcdefghijkl", 5)).toEqual(["abcde", "fghij", "kl"]);
    expect(lines("ab abcdefgh", 5)).toEqual(["ab", "abcde", "fgh"]);
  });
  it("respects explicit newlines and blank lines", () => {
    expect(lines("a\n\nb", 10)).toEqual(["a", "", "b"]);
    expect(lines("a\r\nb\rc", 10)).toEqual(["a", "b", "c"]);
    expect(lines("a\n", 10)).toEqual(["a", ""]);
    expect(lines("\n", 10)).toEqual(["", ""]);
  });
  it("never starts a line with closing punctuation", () => {
    // "你好世界" fills the line; the comma must take the last character down with it
    expect(lines("你好世界，再见", 8)).toEqual(["你好世", "界，再见"]);
    expect(lines("你好世界。再见", 8)).toEqual(["你好世", "界。再见"]);
    expect(lines("你好世界！！再见", 8)).toEqual(["你好世", "界！！再", "见"]);
    for (const l of lines("天气真好，我们去公园玩吧。你想去吗？当然想！好的）」", 10)) expect(l).not.toMatch(/^[，。！？）」]/);
  });
  it("never ends a line with an opening bracket", () => {
    expect(lines("你好世界（再见）", 8)).toEqual(["你好世界", "（再见）"]);
    for (const l of lines("他说“你好”，然后“再见”。（备注）【提示】", 8)) expect(l).not.toMatch(/[“（【]$/);
  });
  it("does not split an ellipsis", () => {
    const out = lines("你好世界……再见", 8);
    expect(out.join("")).toBe("你好世界……再见");
    for (const l of out) expect(l).not.toMatch(/^…/);
  });
  it("drops spaces at a wrap and keeps paragraph indentation", () => {
    expect(lines("ab cd", 2)).toEqual(["ab", "cd"]);
    expect(lines("  ab cd", 10)).toEqual(["  ab cd"]);
    expect(lines("ab   cd", 5)).toEqual(["ab", "cd"]);
    expect(lines("　　首行缩进", 20)).toEqual(["　　首行缩进"]);
  });
  it("keeps spaces inside a line", () => {
    expect(lines("a  b", 10)).toEqual(["a  b"]);
  });
  it("handles emoji as single characters", () => {
    expect(lines("😀😀😀", 4)).toEqual(["😀😀", "😀"]);
    expect(lines("👨‍👩‍👧‍👦👨‍👩‍👧‍👦", 2)).toEqual(["👨‍👩‍👧‍👦", "👨‍👩‍👧‍👦"]);
  });
  it("breaks mixed Chinese and English text", () => {
    expect(lines("用OmniKit处理文件", 10)).toEqual(["用OmniKit", "处理文件"]);
    expect(lines("hello你好world", 7)).toEqual(["hello你", "好world"]);
  });
  it("converts tabs to spaces", () => {
    expect(lines("a\tb", 10)).toEqual(["a    b"]);
  });
  it("always makes progress when a character is wider than the line", () => {
    expect(lines("你好", 1)).toEqual(["你", "好"]);
  });
  it("never loses text (ignoring dropped wrap spaces)", () => {
    const src = "天气真好，Hello world! 我们去 Beijing 玩吧。\n\n第二段：用 OmniKit 处理 100 个文件（含 emoji 😀）……完毕";
    for (const max of [3, 5, 8, 13, 21, 80]) {
      expect(lines(src, max).join("").replace(/\s/g, "")).toBe(src.replace(/\s/g, ""));
    }
  });
  it("lines never exceed the width unless a single unit cannot be split", () => {
    const src = "天气真好，Hello world! 我们去 Beijing 玩吧。用 OmniKit 处理（100 个文件）……完毕";
    for (const l of lines(src, 12)) expect(measure(l)).toBeLessThanOrEqual(14); // glued punctuation may add one wide char
  });
  it("is fast on a large text", () => {
    const big = "天气真好，Hello world! 我们去公园玩吧。\n".repeat(20000);
    const t0 = performance.now();
    const out = lines(big, 40);
    expect(performance.now() - t0).toBeLessThan(5000);
    expect(out.length).toBeGreaterThan(20000);
  });
});
