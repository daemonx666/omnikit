import { describe, expect, it } from "vitest";
import { compareJsonFields, FieldError } from "./fields";
import { parsePath, queryJson } from "../data.json-query/logic";

function errorOf(action: () => unknown): FieldError {
  try {
    action();
  } catch (error) {
    expect(error).toBeInstanceOf(FieldError);
    return error as FieldError;
  }
  throw new Error("Expected a FieldError");
}

describe("lossless JSON field comparison", () => {
  it("ignores object order and equivalent escaped keys and string values", () => {
    expect(
      compareJsonFields('{"z":{"b":2,"a":"\\u4e2d"},"a":[true,null]}', '{"a":[true,null],"z":{"\\u0061":"中","b":2}}'),
    ).toEqual([]);
    expect(compareJsonFields('"hello\\/world"', '"hello/world"')).toEqual([]);
  });

  it("preserves mixed large integers, decimals, exponents and signed zero literally", () => {
    const changes = compareJsonFields(
      '{"id":9007199254740992,"decimal":1.234567891234567890,"exp":1e888,"zero":0}',
      '{"id":9007199254740993,"decimal":1.234567891234567891,"exp":1e889,"zero":-0}',
    );
    expect(changes).toEqual([
      { path: "$.decimal", kind: "change", before: "1.234567891234567890", after: "1.234567891234567891" },
      { path: "$.exp", kind: "change", before: "1e888", after: "1e889" },
      { path: "$.id", kind: "change", before: "9007199254740992", after: "9007199254740993" },
      { path: "$.zero", kind: "change", before: "0", after: "-0" },
    ]);
    expect(compareJsonFields("1", "1.0")).toEqual([{ path: "$", kind: "change", before: "1", after: "1.0" }]);
    expect(compareJsonFields("0", "9".repeat(500))).toEqual([
      { path: "$", kind: "change", before: "0", after: "9".repeat(500) },
    ]);
  });

  it("uses array indices and emits added / removed subtrees and type changes once", () => {
    expect(
      compareJsonFields(
        '{"list":[{"id":1},true],"remove":{"whole":[1,2]}}',
        '{"list":[null,true,{"id":3}],"add":{"whole":[3,4]}}',
      ),
    ).toEqual([
      { path: "$.add", kind: "add", after: '{"whole":[3,4]}' },
      { path: "$.list[0]", kind: "change", before: '{"id":1}', after: "null" },
      { path: "$.list[2]", kind: "add", after: '{"id":3}' },
      { path: "$.remove", kind: "remove", before: '{"whole":[1,2]}' },
    ]);
    expect(compareJsonFields("[1,2,3]", "[2,1]")).toEqual([
      { path: "$[0]", kind: "change", before: "1", after: "2" },
      { path: "$[1]", kind: "change", before: "2", after: "1" },
      { path: "$[2]", kind: "remove", before: "3" },
    ]);
    expect(compareJsonFields("[]", "{}")).toEqual([{ path: "$", kind: "change", before: "[]", after: "{}" }]);
    expect(compareJsonFields('"quoted"', "false")).toEqual([
      { path: "$", kind: "change", before: '"quoted"', after: "false" },
    ]);
  });

  it("returns unique query-compatible paths for empty, numeric, Chinese and escaped keys", () => {
    const oldValue = JSON.parse(
      '{"":0,"0":0,"中文":0,"a.b":0,"quote\\\"\\\\key":0,"__proto__":{"constructor":0},"$":0,"a[0]":0}',
    );
    const newValue = JSON.parse(
      '{"":1,"0":1,"中文":1,"a.b":1,"quote\\\"\\\\key":1,"__proto__":{"constructor":1},"$":1,"a[0]":1}',
    );
    const changes = compareJsonFields(JSON.stringify(oldValue), JSON.stringify(newValue));
    expect(new Set(changes.map((change) => change.path)).size).toBe(changes.length);
    expect(changes.some((change) => change.path === '$[""]')).toBe(true);
    expect(changes.some((change) => change.path === '$["0"]')).toBe(true);
    expect(changes.some((change) => change.path === '$["中文"]')).toBe(true);
    for (const change of changes) {
      expect(() => parsePath(change.path)).not.toThrow();
      expect(queryJson(oldValue, change.path)[0].value).toBe(0);
      expect(queryJson(newValue, change.path)[0].value).toBe(1);
    }
    expect(({} as Record<string, unknown>).polluted).toBeUndefined();
  });

  it("keeps every result value a single-line valid compact JSON fragment", () => {
    const changes = compareJsonFields(
      '{"gone": {"string":"a\\nb", "id":9007199254740993}}',
      '{"added": ["quote\\\"", "line\u2028separator", {"ok":false}]}',
    );
    for (const change of changes) {
      for (const fragment of [change.before, change.after]) {
        if (fragment === undefined) continue;
        expect(() => JSON.parse(fragment)).not.toThrow();
        expect(fragment).not.toMatch(/[\n\r\u2028\u2029]/u);
      }
    }
    expect(changes.find((change) => change.kind === "remove")?.before).toBe('{"string":"a\\nb","id":9007199254740993}');
  });
});

describe("strict validation and explicit resource limits", () => {
  it("rejects duplicate decoded keys on either side, including untouched subtrees", () => {
    for (const source of [
      '{"a":1,"a":2}',
      '{"a":1,"\\u0061":2}',
      '{"":1,"":2}',
      '{"__proto__":1,"__proto__":2}',
      '{"nested":[{"中":1,"\\u4e2d":2}]}',
    ]) {
      const oldError = errorOf(() => compareJsonFields(source, "{}"));
      expect(oldError.code).toBe("duplicate");
      expect(oldError.side).toBe("old");
      const newError = errorOf(() => compareJsonFields("{}", source));
      expect(newError.code).toBe("duplicate");
      expect(newError.side).toBe("new");
    }
    expect(errorOf(() => compareJsonFields('{"x":0}', '{"x":0,"nested":{"a":1,"a":2}}')).path).toBe("$.nested.a");
    expect(compareJsonFields('{"one":{"a":1},"two":{"a":1}}', '{"one":{"a":1},"two":{"a":1}}')).toEqual([]);
  });

  it("rejects malformed JSON with bounded structured errors, never the original input", () => {
    for (const source of [
      "",
      " ",
      "[",
      "{",
      "[1,]",
      '{"a":}',
      '{"a":1,}',
      "01",
      "+1",
      "NaN",
      "Infinity",
      "-.1",
      "1.",
      "1e+",
      "{}[]",
      '"bad\\x"',
      '"line\nbreak"',
    ]) {
      const error = errorOf(() => compareJsonFields("null", source));
      expect(error.code).toBe("invalid");
      expect(error.side).toBe("new");
      expect(error.message).toBe("Invalid JSON");
    }
    expect(compareJsonFields("\ufeff{}", "{}")).toEqual([]);
  });

  it("allows 128 container levels but rejects 129 before recursion can overflow", () => {
    const allowed = "[".repeat(128) + "0" + "]".repeat(128);
    expect(compareJsonFields(allowed, allowed)).toEqual([]);
    const tooDeep = "[".repeat(129) + "0" + "]".repeat(129);
    const error = errorOf(() => compareJsonFields(tooDeep, "0"));
    expect(error.code).toBe("limit");
    expect(error.side).toBe("old");
  });

  it("rejects output paths beyond the existing query parser's step and length budgets", () => {
    const nest = (value: string) => "[".repeat(65) + value + "]".repeat(65);
    expect(errorOf(() => compareJsonFields(nest("0"), nest("1")))).toMatchObject({ code: "limit", side: "both" });
    const key = "x".repeat(512);
    expect(errorOf(() => compareJsonFields(JSON.stringify({ [key]: 0 }), JSON.stringify({ [key]: 1 })))).toMatchObject({
      code: "limit",
      side: "both",
      path: "$",
    });
  });

  it("returns exactly 20,000 rows and explicitly throws instead of truncating row 20,001", () => {
    const oldText = JSON.stringify(Array(20_000).fill(0));
    const newText = JSON.stringify(Array(20_000).fill(1));
    const changes = compareJsonFields(oldText, newText);
    expect(changes).toHaveLength(20_000);
    expect(changes[19_999]).toEqual({ path: "$[19999]", kind: "change", before: "0", after: "1" });
    expect(
      errorOf(() => compareJsonFields(JSON.stringify(Array(20_001).fill(0)), JSON.stringify(Array(20_001).fill(1)))),
    ).toMatchObject({ code: "limit", side: "both" });
  });

  it("bounds text bytes, extreme width, and repeated long output paths", () => {
    expect(errorOf(() => compareJsonFields(" ".repeat(2 * 1024 * 1024) + "0", "0"))).toMatchObject({
      code: "limit",
      side: "old",
    });
    expect(errorOf(() => compareJsonFields("0", JSON.stringify("中".repeat(700_000))))).toMatchObject({
      code: "limit",
      side: "new",
    });
    expect(errorOf(() => compareJsonFields(JSON.stringify(Array(50_000).fill(0)), "0"))).toMatchObject({
      code: "limit",
      side: "old",
    });
    const wide = (value: number) => {
      let source = "{" + Array.from({ length: 20_000 }, (_, i) => `"k${i}":${value}`).join(",") + "}";
      for (let i = 0; i < 40; i++) source = '{"level00000":' + source + "}";
      return source;
    };
    expect(errorOf(() => compareJsonFields(wide(0), wide(1)))).toMatchObject({ code: "limit", side: "both" });
  });
});
