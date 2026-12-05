import { describe, expect, it } from "vitest";
import { convert, flatten, inferValue, unflatten, DEFAULT_OPTIONS, type Format } from "./convert";

const run = async (from: Format, to: Format, text: string, o = {}) => {
  const r = await convert(from, to, text, { ...DEFAULT_OPTIONS, ...o });
  if (!r.ok) throw new Error(JSON.stringify(r.error));
  return r.output;
};

describe("json <-> yaml", () => {
  it("converts both ways with Unicode", async () => {
    const y = await run("json", "yaml", '{"name":"中文😀","list":[1,2,{"a":true}]}');
    expect(y).toBe("name: 中文😀\nlist:\n  - 1\n  - 2\n  - a: true");
    expect(JSON.parse(await run("yaml", "json", y))).toEqual({ name: "中文😀", list: [1, 2, { a: true }] });
  });
  it("reports line and column for YAML errors", async () => {
    const r = await convert("yaml", "json", "a: 1\nb: [1,\n c: : x", DEFAULT_OPTIONS);
    expect(r.ok).toBe(false);
    expect(r.stage).toBe("parse");
    expect(r.error?.line).toBe(3);
    expect(r.error?.column).toBe(5);
  });
});

describe("json <-> toml", () => {
  it("round trips", async () => {
    const t = await run("json", "toml", '{"a":1,"b":{"c":[1,2]},"d":[{"e":"x"}]}');
    expect(t).toContain("[b]");
    expect(JSON.parse(await run("toml", "json", t))).toEqual({ a: 1, b: { c: [1, 2] }, d: [{ e: "x" }] });
  });
  it("turns dates into ISO strings", async () => {
    const j = JSON.parse(await run("toml", "json", "d = 1979-05-27T07:32:00Z"));
    expect(j.d).toBe("1979-05-27T07:32:00.000Z");
  });
  it("reports line and column", async () => {
    const r = await convert("toml", "json", "a = 1\nb = ", DEFAULT_OPTIONS);
    expect(r.ok).toBe(false);
    expect([r.error?.line, r.error?.column]).toEqual([2, 5]);
  });
  it("explains array roots and nulls", async () => {
    expect((await convert("json", "toml", "[1,2]")).ok).toBe(false);
    expect((await convert("json", "toml", '{"a":null}')).ok).toBe(false);
  });
});

describe("json <-> xml", () => {
  it("parses attributes and repeated elements", async () => {
    const j = JSON.parse(await run("xml", "json", '<r a="1"><i>x</i><i>y</i><e/></r>'));
    expect(j).toEqual({ r: { "@_a": "1", i: ["x", "y"], e: "" } });
  });
  it("builds XML and wraps multiple roots", async () => {
    expect(await run("json", "xml", '{"r":{"@_a":"1","i":["x","y"]}}')).toBe('<r a="1">\n  <i>x</i>\n  <i>y</i>\n</r>');
    expect(await run("json", "xml", '{"a":1,"b":2}')).toBe("<root>\n  <a>1</a>\n  <b>2</b>\n</root>");
    expect(await run("json", "xml", "[1,2]")).toContain("<item>1</item>");
  });
  it("keeps text values as strings", async () => {
    const j = JSON.parse(await run("xml", "json", "<a><n>007</n></a>"));
    expect(j.a.n).toBe("007");
  });
  it("reports XML errors with line and column", async () => {
    const r = await convert("xml", "json", "<a>\n<b></a>", DEFAULT_OPTIONS);
    expect(r.ok).toBe(false);
    expect(r.error?.line).toBe(2);
  });
});

describe("json <-> csv", () => {
  it("reads CSV into objects with type inference", async () => {
    const j = JSON.parse(await run("csv", "json", 'id,name,ok,zip\n1,"Li, Wei",true,007\n2,中文,false,010'));
    expect(j).toEqual([
      { id: 1, name: "Li, Wei", ok: true, zip: "007" },
      { id: 2, name: "中文", ok: false, zip: "010" },
    ]);
  });
  it("can keep everything as strings", async () => {
    expect(JSON.parse(await run("csv", "json", "a\n1", { inferTypes: false }))).toEqual([{ a: "1" }]);
  });
  it("flattens nested objects to dot keys on export", async () => {
    const c = await run("json", "csv", '[{"id":1,"user":{"name":"A","tags":["x","y"]}},{"id":2,"extra":"e"}]');
    expect(c).toBe("id,user.name,user.tags.0,user.tags.1,extra\n1,A,x,y,\n2,,,,e");
  });
  it("quotes fields that need it and handles a single object and primitives", async () => {
    expect(await run("json", "csv", '{"a":"x,\\"y\\"","b":"l1\\nl2"}')).toBe('a,b\n"x,""y""","l1\nl2"');
    expect(await run("json", "csv", "[1,2]")).toBe("value\n1\n2");
  });
  it("expands dot keys when asked", async () => {
    const j = JSON.parse(await run("csv", "json", "a.b,a.c,l.0,l.1\n1,2,x,y", { expandKeys: true }));
    expect(j).toEqual([{ a: { b: 1, c: 2 }, l: ["x", "y"] }]);
  });
  it("rejects duplicate headers and unbalanced quotes", async () => {
    expect((await convert("csv", "json", "a,a\n1,2")).ok).toBe(false);
    expect((await convert("csv", "json", 'a,b\n"1,2')).ok).toBe(false);
  });
});

describe("helpers", () => {
  it("infers only canonical numbers", () => {
    expect(inferValue("1.5")).toBe(1.5);
    expect(inferValue("1.50")).toBe("1.50");
    expect(inferValue("1e3")).toBe("1e3");
    expect(inferValue("-0")).toBe("-0");
    expect(inferValue("12345678901234567890")).toBe("12345678901234567890");
  });
  it("flatten and unflatten are inverse for plain data", () => {
    const o = { a: { b: 1, c: [1, { d: 2 }] }, e: "x" };
    expect(unflatten(flatten(o))).toEqual(o);
  });
  it("ignores prototype keys when unflattening", () => {
    unflatten({ "__proto__.x": 1 });
    expect(({} as any).x).toBeUndefined();
  });
  it("handles empty input and bad JSON position", async () => {
    expect(await convert("json", "yaml", "  ")).toEqual({ ok: true, output: "" });
    const r = await convert("json", "yaml", '{\n"a" 1}');
    expect(r.ok).toBe(false);
    expect(r.error?.line).toBeGreaterThan(0);
  });
  it("same format reformats", async () => {
    expect(await run("json", "json", '{"a":[1]}', { indent: 4 })).toBe('{\n    "a": [\n        1\n    ]\n}');
  });
});
