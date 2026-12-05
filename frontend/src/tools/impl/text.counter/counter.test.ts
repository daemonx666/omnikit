import { describe, expect, it } from "vitest";
import { countText, graphemeCounts, readingSeconds } from "./counter";

describe("countText", () => {
  it("handles empty input", () => {
    const s = countText("");
    expect(s.chars).toBe(0);
    expect(s.lines).toBe(0);
    expect(s.paragraphs).toBe(0);
    expect(s.bytes).toBe(0);
    expect(s.readingSeconds).toBe(0);
  });
  it("counts mixed text", () => {
    const s = countText("你好，世界！Hello world 123.");
    expect(s.chinese).toBe(4);
    expect(s.words).toBe(2);
    expect(s.numbers).toBe(1);
    expect(s.punctuation).toBe(3); // ， ！ .
    expect(s.chars).toBe(22);
    expect(s.charsNoSpace).toBe(20);
  });
  it("counts emoji and combined sequences as one character", () => {
    expect(graphemeCounts("😀").chars).toBe(1);
    expect(graphemeCounts("👨‍👩‍👧‍👦").chars).toBe(1);
    expect(graphemeCounts("🇨🇳🇯🇵").chars).toBe(2);
    expect(graphemeCounts("é").chars).toBe(1); // e + combining accent
    expect(graphemeCounts("a😀 b").noSpace).toBe(3);
  });
  it("treats CRLF as one character", () => {
    expect(graphemeCounts("a\r\nb").chars).toBe(3);
  });
  it("counts lines and paragraphs", () => {
    const s = countText("one\ntwo\n\n\nthree\r\n  \r\nfour\n");
    expect(s.lines).toBe(8);
    expect(s.nonEmptyLines).toBe(4);
    expect(s.paragraphs).toBe(3);
  });
  it("counts UTF-8 bytes", () => {
    expect(countText("a").bytes).toBe(1);
    expect(countText("é").bytes).toBe(2);
    expect(countText("中").bytes).toBe(3);
    expect(countText("😀").bytes).toBe(4);
    const t = "中a😀é\n";
    expect(countText(t).bytes).toBe(new TextEncoder().encode(t).length);
  });
  it("counts words with apostrophes and hyphens, numbers with separators", () => {
    const s = countText("don't stop well-known 1,234.56 and 7");
    expect(s.words).toBe(4);
    expect(s.numbers).toBe(2);
  });
  it("does not count digits inside words as words", () => {
    expect(countText("abc123def").words).toBe(2);
    expect(countText("abc123def").numbers).toBe(1);
  });
  it("estimates reading time", () => {
    expect(readingSeconds(300, 0)).toBe(60);
    expect(readingSeconds(0, 200)).toBe(60);
    expect(readingSeconds(300, 200)).toBe(120);
    expect(countText("字".repeat(600)).readingSeconds).toBe(120);
  });
  it("stays fast on 1 MB", () => {
    const big = "你好 world, 12345! 😀\n".repeat(60000);
    const t0 = performance.now();
    const s = countText(big);
    expect(performance.now() - t0).toBeLessThan(5000);
    expect(s.lines).toBe(60001);
  });
});
