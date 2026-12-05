import { describe, expect, it } from "vitest";
import { chunkText } from "./chunk";

describe("chunkText", () => {
  it("returns nothing for blank text and one chunk for short text", () => {
    expect(chunkText("  \n ", 100)).toEqual([]);
    expect(chunkText(" hello ", 100)).toEqual(["hello"]);
  });
  it("prefers paragraph boundaries", () => {
    const text = ["a".repeat(40), "b".repeat(40), "c".repeat(40)].join("\n\n");
    expect(chunkText(text, 90)).toEqual(["a".repeat(40) + "\n\n" + "b".repeat(40), "c".repeat(40)]);
  });
  it("never exceeds the limit and loses nothing", () => {
    const sentence = "这是一个句子。";
    const text = Array.from({ length: 200 }, (_, i) => sentence + i).join("") + "\n" + "word ".repeat(300) + "x".repeat(1000);
    for (const max of [50, 333, 1000]) {
      const chunks = chunkText(text, max);
      expect(chunks.every((c) => c.length <= max)).toBe(true);
      expect(chunks.join("").replace(/\s/g, "")).toBe(text.replace(/\s/g, ""));
    }
  });
  it("splits on sentences when there are no paragraphs", () => {
    const chunks = chunkText("一二三。四五六。七八九。", 8);
    expect(chunks).toEqual(["一二三。四五六。", "七八九。"]);
  });
  it("does not split surrogate pairs when cutting hard", () => {
    const text = "😀".repeat(50);
    for (const c of chunkText(text, 7)) expect(c).toMatch(/^(?:\u{1F600})+$/u);
  });
  it("rejects a bad limit", () => {
    expect(() => chunkText("x", 0)).toThrow();
  });
});
