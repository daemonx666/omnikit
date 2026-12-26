import { it, expect } from "vitest";
import { convert, formats } from "./escape";
it.each(formats)("round trips %s", (format) => {
  const s = "&amp;\"<'你好'> 👋\\u0076\n\t";
  expect(convert(convert(s, format, false), format, true)).toBe(s);
});
it("decodes HTML once and never parses markup", () => {
  expect(convert("&#x1f44b; &#65; &amp;lt; <img>", "html", true)).toBe("👋 A &lt; <img>");
  expect(() => convert("&#xD808;", "html", true)).toThrow();
});
it("rejects malformed Unicode and non-string JSON", () => {
  expect(() => convert("\\uQ1", "unicode", true)).toThrow();
  expect(() => convert("{}", "json", true)).toThrow();
});
