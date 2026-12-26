import { describe, expect, it } from "vitest";
import { compareJsonFields, FieldError } from "./fields";
import { adoptJsonField, fieldAdoptionRules, FieldAdoptionError } from "./fieldAdoption";
const change = (a: string, b: string, path: string) => compareJsonFields(a, b).find((row) => row.path === path)!;

describe("source-preserving field adoption", () => {
  it("replaces exact literals in both directions without rounding IDs or normalizing untouched bytes", () => {
    const a = '\ufeff{\r\n  "z" : 1,\r\n  "id" : 9007199254740993,\r\n  "s":"\\u4e2d"\r\n}\r\n';
    const b = '{"s":"中","id":9007199254740995,"z":1}';
    const row = change(a, b, "$.id");
    expect(adoptJsonField(a, b, row, "old")).toBe(a.replace("9007199254740993", "9007199254740995"));
    expect(adoptJsonField(a, b, row, "new")).toBe(b.replace("9007199254740995", "9007199254740993"));
  });
  it("replaces root/type/subtree values while keeping destination outer whitespace and key spelling", () => {
    const a = ' \r\n{"\\u0061" : {"id":9007199254740993}, "keep": true} \r\n';
    const b = '{"a":[1e888,-0],"keep":true}';
    expect(adoptJsonField(a, b, change(a, b, "$.a"), "old")).toBe(' \r\n{"\\u0061" : [1e888,-0], "keep": true} \r\n');
    expect(
      adoptJsonField(" \r\n[1]\n", '{"id":9007199254740993}', change(" \r\n[1]\n", '{"id":9007199254740993}', "$"), "old"),
    ).toBe(' \r\n{"id":9007199254740993}\n');
  });
  it("appends an object member without sorting or rewriting existing members", () => {
    const a = '{\r\n\t"z" : 1,\r\n\t"keep" : "a\\nb"\r\n}\r\n';
    const b = '{"new":{"id":9007199254740993},"keep":"a\\nb","z":1}';
    expect(adoptJsonField(a, b, change(a, b, "$.new"), "old")).toBe(
      '{\r\n\t"z" : 1,\r\n\t"keep" : "a\\nb",\r\n\t"new" : {"id":9007199254740993}\r\n}\r\n',
    );
    for (const empty of ["{}", "{ }", "{\r\n}"]) {
      const output = adoptJsonField(empty, '{"":9007199254740993}', change(empty, '{"":9007199254740993}', '$[""]'), "old");
      expect(output).toContain('"":9007199254740993');
      expect(compareJsonFields(output, '{"":9007199254740993}')).toEqual([]);
    }
  });
  it("supports legal whitespace before existing commas without duplicating punctuation", () => {
    const a = '{"a":1 \r\n , \t"b":2 }';
    const b = '{"a":1,"b":2,"c":3}';
    const output = adoptJsonField(a, b, change(a, b, "$.c"), "old");
    expect(output).toBe('{"a":1 \r\n , \t"b":2, \t"c":3 }');
    expect(compareJsonFields(output, b)).toEqual([]);
  });
  it("removes first, middle, final and sole members with valid commas", () => {
    const a = '{\n  "a":1,\n  "b":2,\n  "c":3\n}\n';
    for (const key of ["a", "b", "c"]) {
      const value = JSON.parse(a);
      delete value[key];
      const b = JSON.stringify(value);
      const output = adoptJsonField(a, b, change(a, b, "$." + key), "old");
      expect(compareJsonFields(output, b)).toEqual([]);
      expect(output.endsWith("\n}\n")).toBe(true);
    }
    expect(adoptJsonField('{ "only" : null }', "{}", change('{ "only" : null }', "{}", "$.only"), "old")).toBe("{  }");
  });
  it("handles special keys, prototype names, array entries, absent values and null distinctly", () => {
    const a = '{"__proto__":{"a.b":[{"":null}]},"keep":"yes"}';
    const b = '{"__proto__":{"a.b":[{"":false,"中文":9007199254740993}]},"keep":"yes"}';
    for (const row of compareJsonFields(a, b)) {
      const output = adoptJsonField(a, b, row, "old");
      expect(compareJsonFields(output, b).some((item) => item.path === row.path)).toBe(false);
    }
    expect(({} as Record<string, unknown>).polluted).toBeUndefined();
  });
});

describe("safe array boundaries", () => {
  it("appends in index order and removes from the tail, with complete-list rules", () => {
    const a = '{"items":[0]}';
    const b = '{"items":[0,1,2]}';
    const rows = compareJsonFields(a, b);
    const rules = fieldAdoptionRules(rows);
    expect(rules.get("$.items[1]")).toEqual({ new: "arrayShift" });
    expect(rules.get("$.items[2]")).toEqual({ old: "arrayGap" });
    expect(() => adoptJsonField(a, b, rows[1], "old")).toThrow(FieldAdoptionError);
    expect(() => adoptJsonField(a, b, rows[0], "new")).toThrow(FieldAdoptionError);
    const appended = adoptJsonField(a, b, rows[0], "old");
    expect(appended).toBe('{"items":[0,1]}');
    expect(adoptJsonField(appended, b, change(appended, b, "$.items[2]"), "old")).toBe(b);
    const removed = adoptJsonField(a, b, rows[1], "new");
    expect(removed).toBe('{"items":[0,1]}');
  });
  it("handles multiline and empty arrays and reverse-direction remove rows", () => {
    const a = "[\r\n  0\r\n]\r\n";
    const b = '[0,{"id":9007199254740993}]';
    expect(adoptJsonField(a, b, change(a, b, "$[1]"), "old")).toBe('[\r\n  0,\r\n  {"id":9007199254740993}\r\n]\r\n');
    expect(adoptJsonField("[]", "[null]", change("[]", "[null]", "$[0]"), "old")).toBe("[null]");
    expect(adoptJsonField("[null]", "[]", change("[null]", "[]", "$[0]"), "old")).toBe("[]");
    const rules = fieldAdoptionRules(compareJsonFields("[0,1,2]", "[0]"));
    expect(rules.get("$[1]")).toEqual({ old: "arrayShift" });
    expect(rules.get("$[2]")).toEqual({ new: "arrayGap" });
  });
});

describe("stale, invalid and oversized documents", () => {
  it("rejects stale values, forged kinds, missing parents and wildcard / script paths", () => {
    const row = change('{"a":1}', '{"a":2}', "$.a");
    expect(() => adoptJsonField('{"a":3}', '{"a":2}', row, "old")).toThrow("stale");
    expect(() => adoptJsonField('{"a":1}', '{"a":2}', { ...row, kind: "add" }, "old")).toThrow("stale");
    for (const path of ["$.*", "$..a", '$["missing"].a', "$;alert(1)"])
      expect(() => adoptJsonField('{"a":1}', '{"a":2}', { ...row, path }, "old")).toThrow(FieldAdoptionError);
    expect(() => adoptJsonField('{"a":1,"a":1}', '{"a":2}', row, "old")).toThrow(FieldError);
  });
  it("rejects combined results that exceed the original per-document byte budget", () => {
    const a = '{"keep":"' + "a".repeat(1_100_000) + '"}';
    const b = '{"added":"' + "b".repeat(1_100_000) + '"}';
    const row = change(a, b, "$.added");
    expect(() => adoptJsonField(a, b, row, "old")).toThrow(FieldError);
  });
});
