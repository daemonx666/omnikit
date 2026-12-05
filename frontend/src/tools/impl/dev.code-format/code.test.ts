import { describe, expect, it } from "vitest";
import { DEFAULT_OPTIONS, formatCode, LANGS, SAMPLES, type Lang } from "./code";

const fmt = async (s: string, lang: Lang, o = {}) => {
  const r = await formatCode(s, lang, { ...DEFAULT_OPTIONS, ...o });
  if (!r.ok) throw new Error(r.error.message);
  return r.output;
};

describe("code formatter", () => {
  it("formats every language's sample", async () => {
    for (const l of LANGS) {
      const out = await fmt(SAMPLES[l.id], l.id);
      expect(out.length, l.id).toBeGreaterThan(0);
    }
  }, 60000);
  it("respects semi, quotes, tab width and print width", async () => {
    expect(await fmt("const a = 'x'", "js", { semi: false, singleQuote: true })).toBe("const a = 'x'\n");
    expect(await fmt('const a = "x"', "js")).toBe('const a = "x";\n');
    expect(await fmt("function f(){return 1}", "js", { tabWidth: 4 })).toBe("function f() {\n    return 1;\n}\n");
    const long = "foo(aaaaaaaaaa, bbbbbbbbbb, cccccccccc)";
    expect(await fmt(long, "js", { printWidth: 20 })).toContain("\n  aaaaaaaaaa,");
  });
  it("formats TypeScript, TSX, JSON, CSS, YAML and Markdown", async () => {
    expect(await fmt("let a:number=1", "ts")).toBe("let a: number = 1;\n");
    expect(await fmt("const a=<div>{x}</div>", "tsx")).toContain("<div>{x}</div>");
    expect(await fmt('{"a":[1,2]}', "json")).toBe('{ "a": [1, 2] }\n');
    expect(await fmt("a{color:red}", "css")).toBe("a {\n  color: red;\n}\n");
    expect(await fmt("a:   1", "yaml")).toBe("a: 1\n");
    expect(await fmt("*   a", "markdown")).toBe("- a\n");
  });
  it("formats embedded code in Vue and HTML", async () => {
    expect(await fmt(SAMPLES.vue, "vue")).toContain("const n = ref(0);");
    expect(await fmt("<style>a{color:red}</style>", "html")).toContain("color: red;");
  });
  it("keeps Unicode", async () => {
    expect(await fmt("const s='中文😀'", "js", { singleQuote: true })).toBe("const s = '中文😀';\n");
  });
  it("returns readable errors with line and column", async () => {
    const r = await formatCode("const a = ;\nlet", "js");
    expect(r.ok).toBe(false);
    if (!r.ok) {
      expect(r.error.line).toBe(1);
      expect(r.error.column).toBe(11);
      expect(r.error.message).toMatch(/Unexpected token/);
      expect(r.error.message).not.toMatch(/\(\d+:\d+\)/);
      expect(r.error.frame).toContain("^");
    }
    expect((await formatCode("{", "json")).ok).toBe(false);
  });
  it("returns empty output for empty input", async () => {
    expect(await fmt("  ", "js")).toBe("");
  });
});
