import { describe, expect, it } from "vitest";
import {
  builtinTemplates,
  buildPrompt,
  cleanTool,
  defaultValues,
  exportTools,
  extractVariables,
  fillTemplate,
  fromTemplate,
  parseImport,
  slugify,
  undeclared,
  validateTool,
  type AICustomTool,
} from "./template";

const tool = (over: Partial<AICustomTool> = {}): AICustomTool => ({
  id: "t1",
  name: "T",
  description: "",
  icon: "",
  system: "",
  prompt: "Hello {{name}}",
  variables: [{ name: "name", label: "Name", kind: "text", options: [], default: "" }],
  model: { provider: "", model: "" },
  ...over,
});

describe("template filling", () => {
  it("fills placeholders, with optional spaces and unicode names", () => {
    expect(fillTemplate("Hi {{ name }}, {{主题}}!", { name: "Ann", 主题: "天气" })).toBe("Hi Ann, 天气!");
  });
  it("does not expand placeholders inside values (single pass)", () => {
    expect(fillTemplate("A {{x}} B {{y}}", { x: "{{y}}", y: "Y" })).toBe("A {{y}} B Y");
  });
  it("keeps $ patterns in values literal", () => {
    expect(fillTemplate("{{x}}", { x: "$& $1 $$" })).toBe("$& $1 $$");
  });
  it("leaves unknown names and malformed braces alone", () => {
    expect(fillTemplate("{{nope}} {{ }} {x} {{1a}}", {})).toBe("{{nope}} {{ }} {x} {{1a}}");
  });
  it("supports escaping with a backslash", () => {
    expect(fillTemplate("Use \\{{name}} for {{name}}", { name: "Bob" })).toBe("Use {{name}} for Bob");
  });
  it("does not treat inherited object keys as values", () => {
    expect(fillTemplate("{{constructor}} {{toString}}", {})).toBe("{{constructor}} {{toString}}");
  });
  it("extracts variables once, in order, ignoring escaped ones", () => {
    expect(extractVariables("{{b}} {{a}} {{b}} \\{{c}}")).toEqual(["b", "a"]);
  });
  it("keeps newlines, quotes and multi-line values intact", () => {
    expect(fillTemplate("```\n{{code}}\n```", { code: 'a "b"\n\tc' })).toBe('```\na "b"\n\tc\n```');
  });
  it("builds system and user prompts", () => {
    const r = buildPrompt(tool({ system: "Be {{tone}}", prompt: "Q: {{q}} " }), { tone: "brief", q: "why?" });
    expect(r).toEqual({ system: "Be brief", prompt: "Q: why?" });
  });
  it("defaults: value, then first option, then empty", () => {
    const vars = [
      { name: "a", label: "a", kind: "text", options: [], default: "x" },
      { name: "b", label: "b", kind: "select", options: ["one", "two"], default: "" },
      { name: "c", label: "c", kind: "textarea", options: null, default: "" },
    ];
    expect(defaultValues(vars)).toEqual({ a: "x", b: "one", c: "" });
  });
  it("lists undeclared variables from both prompts", () => {
    expect(undeclared(tool({ system: "{{s}}", prompt: "{{name}} {{z}}" }))).toEqual(["s", "z"]);
  });
});

describe("slugify", () => {
  it("makes ascii slugs and keeps them unique", () => {
    expect(slugify("Weekly Report!")).toBe("weekly-report");
    expect(slugify("Weekly Report", ["weekly-report", "weekly-report-2"])).toBe("weekly-report-3");
  });
  it("falls back to tool for non-latin names", () => {
    expect(slugify("写周报")).toBe("tool");
    expect(slugify("写周报", ["tool"])).toBe("tool-2");
  });
  it("stays within the slug rules", () => {
    const s = slugify("x".repeat(100), ["x".repeat(32)]);
    expect(s).toMatch(/^[a-z0-9][a-z0-9-]{0,39}$/);
  });
});

describe("validateTool", () => {
  it("accepts a good tool", () => expect(validateTool(tool(), { requireId: true })).toEqual([]));
  it("requires name, prompt and (optionally) a slug id", () => {
    const codes = validateTool(tool({ id: "Bad Id", name: " ", prompt: "" }), { requireId: true }).map((p) => p.code);
    expect(codes).toEqual(expect.arrayContaining(["name", "prompt", "id"]));
    expect(validateTool(tool({ id: "" }))).toEqual([]);
  });
  it("checks variables: names, duplicates, kinds, select options", () => {
    const bad = tool({
      variables: [
        { name: "1x", label: "", kind: "text", options: [], default: "" },
        { name: "a", label: "", kind: "text", options: [], default: "" },
        { name: "a", label: "", kind: "text", options: [], default: "" },
        { name: "s", label: "", kind: "select", options: [" "], default: "" },
        { name: "k", label: "", kind: "number", options: [], default: "" },
      ],
    });
    expect(validateTool(bad).map((p) => p.code).sort()).toEqual(["varDup", "varKind", "varName", "varOptions"]);
  });
  it("limits sizes", () => {
    expect(validateTool(tool({ prompt: "x".repeat(20001) })).map((p) => p.code)).toContain("tooLong");
    expect(validateTool(tool({ variables: Array.from({ length: 13 }, (_, i) => ({ name: `v${i}`, label: "", kind: "text", options: [], default: "" })) })).map((p) => p.code)).toContain("tooMany");
  });
});

describe("import and export", () => {
  it("round-trips and drops the model", () => {
    const src = [tool({ model: { provider: "p", model: "m" } }), tool({ id: "t2", name: "Two", icon: "🎯" })];
    const out = parseImport(exportTools(src));
    expect(out.error).toBeUndefined();
    expect(out.tools.map((t) => t.id)).toEqual(["t1", "t2"]);
    expect(out.tools[0].model).toEqual({ provider: "", model: "" });
    expect(out.tools[1].icon).toBe("🎯");
    expect(exportTools(src)).not.toContain('"model"');
  });
  it("rejects non-JSON and wrong shapes", () => {
    expect(parseImport("not json").error).toBe("json");
    expect(parseImport('{"foo":1}').error).toBe("shape");
    expect(parseImport("[]").error).toBe("shape");
    expect(parseImport("42").error).toBe("shape");
  });
  it("accepts a bare array and a single tool", () => {
    expect(parseImport(JSON.stringify([{ name: "A", prompt: "p" }])).tools).toHaveLength(1);
    expect(parseImport(JSON.stringify({ name: "A", prompt: "p" })).tools[0].id).toBe("a");
  });
  it("skips invalid entries but keeps the rest", () => {
    const r = parseImport(JSON.stringify({ tools: [{ name: "", prompt: "p" }, { name: "ok", prompt: "p" }, 5, null, { name: "x", prompt: "" }] }));
    expect(r.tools.map((t) => t.name)).toEqual(["ok"]);
    expect(r.skipped).toBe(4);
  });
  it("never overwrites: taken or invalid ids get new ones", () => {
    const r = parseImport(JSON.stringify([{ id: "t1", name: "Dup", prompt: "p" }, { id: "Bad Id!", name: "Weird", prompt: "p" }, { id: "t1", name: "Dup2", prompt: "p" }]), ["t1"]);
    const ids = r.tools.map((t) => t.id);
    expect(new Set(ids).size).toBe(3);
    expect(ids).not.toContain("t1");
    ids.forEach((id) => expect(id).toMatch(/^[a-z0-9][a-z0-9-]{0,39}$/));
  });
  it("cleans hostile fields", () => {
    const t = cleanTool({
      name: " N ",
      prompt: "p {{a}}",
      icon: "🙂🙂 extra",
      variables: [{ name: "a", kind: "bogus", options: ["x", 5, "x"], default: 7 }, { name: "bad name" }, { name: "a" }, "str"],
      model: { provider: "evil", model: "x" },
      extra: "ignored",
    })!;
    expect(t.name).toBe("N");
    expect(t.icon).toBe("🙂");
    expect(t.variables).toEqual([{ name: "a", label: "a", kind: "text", options: [], default: "" }]);
    expect(t.model).toEqual({ provider: "", model: "" });
    expect(t).not.toHaveProperty("extra");
  });
  it("limits the number of tools", () => {
    const many = JSON.stringify(Array.from({ length: 101 }, (_, i) => ({ name: `n${i}`, prompt: "p" })));
    expect(parseImport(many).error).toBe("tooMany");
    expect(parseImport(JSON.stringify([{ name: "a", prompt: "p" }]), [], 100).error).toBe("tooMany");
  });
});

describe("built-in templates", () => {
  for (const loc of ["zh-CN", "en"] as const) {
    it(`${loc} templates are valid and use only declared variables`, () => {
      const list = builtinTemplates(loc);
      expect(list.length).toBeGreaterThanOrEqual(3);
      for (const tpl of list) {
        const t = fromTemplate(tpl);
        expect(validateTool(t), tpl.key).toEqual([]);
        expect(undeclared(t), tpl.key).toEqual([]);
        for (const variable of t.variables ?? []) expect(extractVariables(t.prompt + t.system)).toContain(variable.name);
      }
    });
  }
  it("have the same keys in both languages", () => {
    expect(builtinTemplates("zh-CN").map((x) => x.key)).toEqual(builtinTemplates("en").map((x) => x.key));
  });
  it("copies do not share state", () => {
    const [a] = builtinTemplates("en");
    const t = fromTemplate(a);
    t.variables![0]!.label = "changed";
    expect(builtinTemplates("en")[0]!.tool.variables![0]!.label).not.toBe("changed");
  });
});
