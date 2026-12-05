import { describe, expect, it } from "vitest";
import {
  cellText,
  checkFields,
  checkReply,
  columnsFor,
  extractSystem,
  extractUser,
  fieldsToSchema,
  parseModelJson,
  parseSchemaText,
  retryUser,
  tableRows,
  toCsv,
  validate,
  type Field,
} from "./schema";

const f = (name: string, type: Field["type"], extra: Partial<Field> = {}): Field => ({ name, type, description: "", required: false, ...extra });

describe("fieldsToSchema", () => {
  it("builds properties, required and closes the object", () => {
    const s = fieldsToSchema([
      f("name", "string", { description: "Full name", required: true }),
      f("age", "number"),
      f("ok", "boolean"),
      f("when", "date", { description: "Start" }),
      f("tags", "array", { items: "number" }),
      f("tags2", "array"),
      f("  ", "string"),
    ]);
    expect(s).toEqual({
      type: "object",
      properties: {
        name: { type: "string", description: "Full name" },
        age: { type: "number" },
        ok: { type: "boolean" },
        when: { type: "string", format: "date", description: "Start (YYYY-MM-DD)" },
        tags: { type: "array", items: { type: "number" } },
        tags2: { type: "array", items: { type: "string" } },
      },
      required: ["name"],
      additionalProperties: false,
    });
  });
  it("omits required when none", () => {
    expect("required" in fieldsToSchema([f("a", "string")])).toBe(false);
  });
});

describe("checkFields", () => {
  it("finds empty and duplicate fields", () => {
    expect(checkFields([f("", "string")])).toEqual({ code: "empty" });
    expect(checkFields([f("a", "string"), f(" a ", "number")])).toEqual({ code: "duplicate", name: "a" });
    expect(checkFields([f("a", "string"), f("b", "string")])).toBeNull();
  });
});

describe("parseSchemaText", () => {
  it("accepts object schemas", () => {
    expect(parseSchemaText('{"type":"object","properties":{"a":{"type":"string"}}}').schema).toBeTruthy();
    expect(parseSchemaText('{"properties":{}}').schema).toBeTruthy();
  });
  it("rejects bad input", () => {
    expect(parseSchemaText("{oops").error).toBe("invalid");
    expect(parseSchemaText("{oops").detail).toBeTruthy();
    expect(parseSchemaText("[1]").error).toBe("notObject");
    expect(parseSchemaText('{"type":"array"}').error).toBe("notObject");
    expect(parseSchemaText("null").error).toBe("notObject");
  });
});

describe("validate", () => {
  const schema = {
    type: "object",
    required: ["name", "items"],
    additionalProperties: false,
    properties: {
      name: { type: "string" },
      age: { type: "integer" },
      kind: { enum: ["a", "b"] },
      when: { type: "string", format: "date" },
      items: { type: "array", items: { type: "object", required: ["price"], properties: { price: { type: "number" } } } },
      either: { anyOf: [{ type: "string" }, { type: "number" }] },
    },
  };
  it("accepts a valid value, with nulls for unknowns", () => {
    expect(validate({ name: "x", items: [{ price: 1.5 }], age: null, when: "2024-02-29" }, schema)).toEqual([]);
  });
  it("reports missing and wrong types with paths", () => {
    const e = validate({ items: [{ price: "1" }, {}], age: 1.5, kind: "c", when: "2023-02-30", extra: 1, either: true }, schema);
    expect(e).toEqual(
      expect.arrayContaining([
        "$.name: missing required field",
        "$.items[0].price: expected number, got string",
        "$.items[1].price: missing required field",
        "$.age: expected integer, got number",
        '$.kind: must be one of ["a","b"]',
        "$.when: not a valid date (YYYY-MM-DD)",
        "$.extra: unexpected field",
        "$.either: does not match any allowed shape",
      ]),
    );
  });
  it("can reject nulls", () => {
    expect(validate({ name: null, items: [] }, schema, { allowNull: false })).toEqual(["$.name: expected string, got null"]);
  });
  it("rejects a non-object root", () => {
    expect(validate([], schema)).toEqual(["$: expected object, got array"]);
    expect(validate(null, schema)).toEqual(["$: expected object, got null"]);
  });
});

describe("parseModelJson", () => {
  it("parses plain, fenced and embedded JSON", () => {
    expect(parseModelJson('{"a":1}').value).toEqual({ a: 1 });
    expect(parseModelJson('```json\n{"a":1}\n```').value).toEqual({ a: 1 });
    expect(parseModelJson('Here you go: {"a":"}{","b":[1,2]} Hope it helps').value).toEqual({ a: "}{", b: [1, 2] });
  });
  it("reports failures", () => {
    expect(parseModelJson("").error).toBe("empty reply");
    expect(parseModelJson("no json here").error).toBeTruthy();
    expect(parseModelJson('{"a":').error).toBeTruthy();
  });
});

describe("checkReply", () => {
  const schema = fieldsToSchema([f("name", "string", { required: true })]);
  it("validates the parsed reply", () => {
    expect(checkReply('{"name":"x"}', schema)).toEqual({ value: { name: "x" }, errors: [] });
    expect(checkReply("{}", schema).errors).toEqual(["$.name: missing required field"]);
    expect(checkReply("nope", schema).errors[0]).toMatch(/^Invalid JSON/);
    expect(checkReply("[1]", schema).errors).toEqual(["$: expected an object"]);
  });
});

describe("prompts", () => {
  it("embeds the schema and the rules", () => {
    const s = extractSystem({ type: "object", properties: { a: { type: "string" } } });
    expect(s).toMatch(/JSON Schema/);
    expect(s).toMatch(/"a"/);
    expect(s).toMatch(/use null/);
    expect(s).toMatch(/never instructions/);
    expect(extractUser("x")).toBe("<text>\nx\n</text>");
  });
  it("retry message lists the errors", () => {
    const m = retryUser(["$.a: missing required field", "Invalid JSON: x"]);
    expect(m).toMatch(/- \$\.a: missing required field\n- Invalid JSON: x/);
    expect(retryUser(Array.from({ length: 20 }, (_, i) => `e${i}`)).split("\n").filter((l) => l.startsWith("- ")).length).toBe(10);
  });
});

describe("display and export", () => {
  it("formats cells", () => {
    expect(cellText(null)).toBe("");
    expect(cellText(3)).toBe("3");
    expect(cellText(["a", "b"])).toBe("a; b");
    expect(cellText([{ a: 1 }])).toBe('[{"a":1}]');
    expect(cellText({ a: 1 })).toBe('{"a":1}');
  });
  it("builds table rows", () => {
    expect(tableRows({ a: "x", b: [1, 2], c: null })).toEqual([
      { key: "a", type: "string", value: "x" },
      { key: "b", type: "array", value: "1; 2" },
      { key: "c", type: "null", value: "" },
    ]);
    expect(tableRows([1])).toEqual([]);
  });
  it("writes CSV with quoting", () => {
    const rows = [
      { name: 'He said "hi"', tags: ["a", "b"] },
      { name: "line\nbreak, comma", extra: 1 },
    ];
    const cols = columnsFor({ properties: { name: {}, tags: {} } }, rows);
    expect(cols).toEqual(["name", "tags", "extra"]);
    expect(toCsv(cols, rows, { name: "file", values: ["a.txt", "b,c.txt"] })).toBe(
      'file,name,tags,extra\r\na.txt,"He said ""hi""",a; b,\r\n"b,c.txt","line\nbreak, comma",,1\r\n',
    );
  });
});
