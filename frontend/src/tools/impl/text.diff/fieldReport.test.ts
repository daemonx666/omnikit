import { describe, expect, it } from "vitest";
import type { FieldChange } from "./fields";
import { fieldCounts, fieldReport, filterFields } from "./fieldReport";

const changes: FieldChange[] = [
  { path: "$.api.port", kind: "change", before: "0", after: "8443" },
  { path: '$["a.b"][0]', kind: "add", after: "null" },
  { path: '$["引号\\""]', kind: "remove", before: '""' },
  { path: "$.api.nodes[1]", kind: "change", before: "9007199254740993", after: "9007199254740995" },
];
describe("field change list and export", () => {
  it("counts changes and intersects a path fragment with the active type", () => {
    expect(fieldCounts(changes)).toEqual({ all: 4, add: 1, remove: 1, change: 2 });
    expect(filterFields(changes, "change", " API. ")).toEqual([changes[0], changes[3]]);
    expect(filterFields(changes, "all", "[0]")).toEqual([changes[1]]);
    expect(filterFields(changes, "add", "api")).toEqual([]);
    expect(filterFields(changes, "all", "8443")).toEqual([]);
    expect(filterFields(changes, "remove", "引号")).toEqual([changes[2]]);
  });
  it("escapes paths, keeps values typed, and distinguishes absence, null and empty text", () => {
    const rows = JSON.parse(fieldReport(changes));
    expect(rows[0]).toEqual({ path: "$.api.port", kind: "change", before: 0, after: 8443 });
    expect(rows[1]).toEqual({ path: changes[1].path, kind: "add", after: null });
    expect(rows[2]).toEqual({ path: changes[2].path, kind: "remove", before: "" });
    expect(rows[1]).not.toHaveProperty("before");
    expect(rows[2]).not.toHaveProperty("after");
    expect(JSON.parse(fieldReport([]))).toEqual([]);
  });
  it("preserves integer tokens across the full filtered set and leaves the source untouched", () => {
    const source = Array.from({ length: 201 }, (_, i) => ({ ...changes[3], path: "$.api.nodes[" + i + "]" }));
    const text = fieldReport(filterFields(source, "change", "nodes"));
    expect(text.match(/"before": 9007199254740993/g)).toHaveLength(201);
    expect(text.match(/"after": 9007199254740995/g)).toHaveLength(201);
    expect(source[0].after).toBe("9007199254740995");
    expect(JSON.parse(text)).toHaveLength(201);
  });
});
