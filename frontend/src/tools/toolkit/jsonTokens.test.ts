import { it, expect } from "vitest";
import { tokens } from "./jsonTokens";
it("preserves literals, punctuation, Unicode and line endings", () => {
  const source =
    '{\r\n  "id": 90071992547409931234,\r\n  "n": -1.20e+11, "s": ["<b>", "\\u003c", "a\\\"b", "😀", true, null]\r\n}';
  const parts = tokens(source)!;
  expect(parts.map((v) => v.text).join("")).toBe(source);
  expect(parts.filter((v) => v.type === "field").map((v) => v.text)).toEqual(['"id"', '"n"', '"s"']);
  expect(parts.filter((v) => v.type === "number").map((v) => v.text)).toEqual(["90071992547409931234", "-1.20e+11"]);
});
it("uses a text-only fallback for long or incomplete input", () => {
  expect(tokens('"unfinished')).toBeNull();
  expect(tokens("1,".repeat(5000))).toBeNull();
  expect(tokens(" ".repeat(200000))).toBeNull();
});
