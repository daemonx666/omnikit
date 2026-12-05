import { describe, expect, it } from "vitest";
import { format, JsonError } from "./json";

const pretty = (s: string, sortKeys = false) => {
  const r = format(s, { indent: 2, sortKeys });
  if (!r.ok) throw r.error;
  return r.output;
};

describe("JSON formatter", () => {
  it("pretty prints with 2 spaces", () => {
    expect(pretty('{"a":1,"b":[true,null,{}],"c":[]}')).toBe(
      '{\n  "a": 1,\n  "b": [\n    true,\n    null,\n    {}\n  ],\n  "c": []\n}',
    );
  });
  it("minifies", () => {
    const r = format('{ "a" : [ 1 , 2 ] }', { indent: 0, sortKeys: false });
    expect(r.ok && r.output).toBe('{"a":[1,2]}');
  });
  it("supports tabs", () => {
    const r = format('{"a":1}', { indent: "tab", sortKeys: false });
    expect(r.ok && r.output).toBe('{\n\t"a": 1\n}');
  });
  it("keeps big integers and number spelling exactly", () => {
    expect(pretty('{"id":12345678901234567890,"f":1.50,"e":1E+3}')).toContain('"id": 12345678901234567890');
    expect(pretty('{"f":1.50}')).toContain("1.50");
    expect(pretty('{"e":1E+3}')).toContain("1E+3");
  });
  it("keeps string escapes and duplicate keys", () => {
    const out = pretty('{"s":"\\u4e2d\\n","s":"x"}');
    expect(out).toContain('"s": "\\u4e2d\\n"');
    expect(out.match(/"s"/g)).toHaveLength(2);
  });
  it("sorts keys by their decoded text", () => {
    expect(pretty('{"b":1,"a":{"d":1,"c":2}}', true)).toBe('{\n  "a": {\n    "c": 2,\n    "d": 1\n  },\n  "b": 1\n}');
  });
  it("accepts a BOM and surrounding whitespace", () => {
    expect(pretty('﻿  {"a":1}  \n')).toBe('{\n  "a": 1\n}');
  });
  it("reports line and column for errors", () => {
    const r = format('{\n  "a": 1,\n  "b" 2\n}', { indent: 2, sortKeys: false });
    expect(r.ok).toBe(false);
    if (!r.ok) {
      expect(r.error).toBeInstanceOf(JsonError);
      expect([r.error.line, r.error.column]).toEqual([3, 7]);
    }
  });
  it("rejects trailing commas, trailing data and bad escapes", () => {
    for (const bad of ['{"a":1,}', "[1,]", '{"a":1} x', '"\\x"', "01", '"a', ""]) {
      expect(format(bad, { indent: 2, sortKeys: false }).ok, bad).toBe(false);
    }
  });
  it("refuses absurd nesting instead of overflowing the stack", () => {
    expect(format("[".repeat(5000) + "]".repeat(5000), { indent: 2, sortKeys: false }).ok).toBe(false);
  });
});
