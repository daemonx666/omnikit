import { describe, expect, it } from "vitest";
import {
  charsetOf,
  classify,
  decodeB64,
  decodeText,
  formatMs,
  hexDump,
  mimeOf,
  prettyJson,
  jsonShapeWithinBudget,
  MAX_JSON_DEPTH,
  MAX_PRETTY_CHARS,
} from "./response";

const enc = (s: string) => new TextEncoder().encode(s);

describe("classify", () => {
  it("uses content type first", () => {
    expect(classify("application/json; charset=utf-8", enc("{}"))).toBe("json");
    expect(classify("application/problem+json", enc("{}"))).toBe("json");
    expect(classify("text/html", enc("<p>"))).toBe("text");
    expect(classify("image/png", new Uint8Array([137, 80]))).toBe("image");
    expect(classify("application/pdf", enc("%PDF"))).toBe("binary");
    expect(classify("text/plain", new Uint8Array())).toBe("empty");
  });
  it("sniffs when the type is missing", () => {
    expect(classify("", enc('{"a":1}'))).toBe("json");
    expect(classify("application/octet-stream", enc("hello 中文"))).toBe("text");
    expect(classify("", new Uint8Array([0, 1, 2, 255]))).toBe("binary");
    expect(classify("", new Uint8Array([0xff, 0xfe, 0x41]))).toBe("binary");
  });
});

describe("text helpers", () => {
  it("parses content type pieces", () => {
    expect(mimeOf("Text/HTML; charset=UTF-8")).toBe("text/html");
    expect(charsetOf('text/html; charset="GBK"')).toBe("gbk");
    expect(charsetOf("text/html")).toBe("");
  });
  it("decodes with the declared charset and falls back for unknown ones", () => {
    expect(decodeText(new Uint8Array([0xc4, 0xe3, 0xba, 0xc3]), "text/plain; charset=gbk")).toBe("你好");
    expect(decodeText(enc("中"), "text/plain; charset=nonsense")).toBe("中");
    expect(decodeB64(btoa("abc"))).toEqual(enc("abc"));
  });
  it("hex dump", () => {
    const d = hexDump(enc("Hello, world! 0123456789"), 20);
    expect(d.split("\n")).toHaveLength(2);
    expect(d.startsWith("00000000  48 65 6c 6c 6f 2c 20 77 6f 72 6c 64 21 20 30 31  Hello, world! 01")).toBe(true);
    expect(hexDump(new Uint8Array())).toBe("");
  });
  it("formats durations", () => {
    expect(formatMs(0.42)).toBe("0.4 ms");
    expect(formatMs(123.4)).toBe("123 ms");
    expect(formatMs(2500)).toBe("2.5 s");
  });
});

describe("prettyJson", () => {
  it("indents without touching numbers or strings", () => {
    const src = '{"id":12345678901234567890,"f":1.0,"e":1E5,"s":"a,{b}\\"c","arr":[1,[],{}, {"x":null}],"t":true}';
    const out = prettyJson(src) as string;
    expect(out).toContain("12345678901234567890");
    expect(out).toContain('"f": 1.0');
    expect(out).toContain('"e": 1E5');
    expect(out).toContain('"a,{b}\\"c"');
    expect(out).toContain('"arr": [\n    1,\n    [],\n    {},');
    expect(JSON.parse(out)).toEqual(JSON.parse(src));
  });
  it("rejects deep and amplified output before allocation while raw input remains unchanged", () => {
    const deep = "[".repeat(MAX_JSON_DEPTH + 1) + "0" + "]".repeat(MAX_JSON_DEPTH + 1);
    expect(prettyJson(deep)).toBeNull();
    expect(jsonShapeWithinBudget(deep)).toBe(false);
    const source = '{"a":[1,2,3],"id":9007199254740993}';
    expect(prettyJson(source, 2, { maxChars: 12 })).toBeNull();
    expect(source).toBe('{"a":[1,2,3],"id":9007199254740993}');
    expect(prettyJson('"' + "x".repeat(MAX_PRETTY_CHARS) + '"')).toBeNull();
    expect(prettyJson(source, -1)).toBeNull();
    expect(prettyJson(source, Infinity)).toBeNull();
    expect(jsonShapeWithinBudget('{"string":"[[[[[[[["}', 1)).toBe(true);
  });
  it("handles scalars, empty containers, unicode and invalid input", () => {
    expect(prettyJson("[]")).toBe("[]");
    expect(prettyJson(" 42 ")).toBe("42");
    expect(prettyJson('{"中文":"😀"}')).toBe('{\n  "中文": "😀"\n}');
    expect(prettyJson("{bad")).toBeNull();
    expect(prettyJson("")).toBeNull();
  });
});
