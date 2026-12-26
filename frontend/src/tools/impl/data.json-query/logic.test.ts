import { describe, expect, it } from "vitest";
import { flattenTree, parseJson, parsePath, queryJson, serializeValue } from "./logic";
describe("bounded JSON queries", () => {
  const value = {
    services: [
      { name: "api", replicas: 3 },
      { name: "worker", replicas: 2 },
    ],
    "a.b": { 'quoted"key': false },
    nullable: null,
  };
  it("queries root, arrays, wildcard and quoted properties", () => {
    expect(queryJson(value, "$")[0].value).toEqual(value);
    expect(queryJson(value, "$.services[*].name").map((m) => m.value)).toEqual(["api", "worker"]);
    expect(queryJson(value, "$.services[1].replicas")[0].value).toBe(2);
    expect(queryJson(value, '$["a.b"]["quoted\\\"key"]')[0].value).toBe(false);
    expect(queryJson(value, "$.missing")).toEqual([]);
    expect(queryJson(value, "$.nullable")[0].value).toBeNull();
  });
  it("never evaluates expressions or inherited properties", () => {
    for (const path of ["services", "$..name", "$.services[?(@.replicas>2)]", "$[0:2]", "$[-1]", "$;alert(1)", "$[1+1]"])
      expect(() => parsePath(path)).toThrow("invalidPath");
    expect(queryJson(value, "$.constructor")).toEqual([]);
    expect(queryJson(parseJson('{"__proto__":{"safe":1}}').value, '$["__proto__"].safe')[0].value).toBe(1);
  });
  it("returns reusable paths for punctuation and escaped keys", () => {
    const matches = queryJson(value, "$.*");
    for (const match of matches) expect(queryJson(value, match.path)[0].value).toEqual(match.value);
  });
  it("detects unsafe integers and rejects invalid or excessive input", () => {
    expect(parseJson('{"id":9007199254740993}').unsafeIntegers).toBe(1);
    expect(() => parseJson("{")).toThrow("invalidJson");
    expect(() => parseJson("[".repeat(101) + "0" + "]".repeat(101))).toThrow("tooDeep");
    expect(() => parseJson(JSON.stringify(Array(50_000).fill(0)))).toThrow("tooManyNodes");
    expect(() => queryJson(Array(5001).fill(0), "$[*]")).toThrow("tooManyMatches");
  });
  it("bounds tree rendering and expands only selected branches", () => {
    expect(flattenTree(value, new Set()).nodes).toHaveLength(1);
    const tree = flattenTree(value, new Set(["$", '$["services"]']), 5);
    expect(tree.nodes).toHaveLength(5);
    expect(tree.more).toBe(true);
    expect(tree.nodes[2].path).toBe('$["services"][0]');
  });
  it("preserves false/null and copies strings intentionally", () => {
    expect(serializeValue(false)).toBe("false");
    expect(serializeValue(null)).toBe("null");
    expect(serializeValue("hello")).toBe('"hello"');
    expect(serializeValue("hello", true)).toBe("hello");
  });
});

it("keeps exact IDs and decimal tokens in tree, queries and exports", () => {
  const numbers = "[9007199254740993,1.234567891234567890,1e888,-0]";
  const input = parseJson(numbers);
  const result = queryJson(input.value, "$[*]").map((item) => item.value);
  expect(serializeValue(result).replace(/\s/g, "")).toBe(numbers);
  expect(queryJson(input.value, "$[0].raw")).toEqual([]);
  expect(flattenTree(input.value, new Set(["$"])).nodes[1]).toMatchObject({
    type: "number",
    expandable: false,
    preview: "9007199254740993",
  });
});
