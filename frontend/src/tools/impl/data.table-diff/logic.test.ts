import { describe, expect, it } from "vitest";
import Papa from "papaparse";
import {
  compareTables,
  exportComparison,
  parseTable,
  filterComparisonRows,
  paginateRows,
  fieldDetails,
  readCell,
} from "./logic";
describe("table reconciliation", () => {
  it("reads quoted CSV, BOM, CRLF and TSV", () => {
    expect(parseTable('\uFEFFid,note\r\n01,"a,b\nsecond"').rows).toEqual([["01", "a,b\nsecond"]]);
    expect(parseTable("id\tvalue\n1\t1,200").rows[0]).toEqual(["1", "1,200"]);
  });
  it("rejects duplicate headers, malformed rows and unterminated quotes", () => {
    expect(() => parseTable("id,id\n1,2")).toThrow("invalidHeaders");
    expect(() => parseTable("id,x\n1,2,3")).toThrow("rowWidth");
    expect(() => parseTable('id,x\n1,"oops')).toThrow("invalidCsv");
  });
  it("compares composite keys without delimiter collisions and preserves zeroes", () => {
    const a = parseTable("id,region,n\n01,a,3\n01,b,2\nold,a,1");
    const b = parseTable("id,region,n\n01,b,2\n01,a,5\nnew,a,1");
    const r = compareTables(a, b, ["id", "region"]);
    expect(r.counts).toEqual({ added: 1, removed: 1, changed: 1, same: 1 });
    expect(r.rows[0].fields).toEqual(["n"]);
    expect(r.rows[0].key).toEqual(["01", "a"]);
  });
  it("compares columns by name and detects empty-valued schema additions", () => {
    const a = parseTable("id,n\n1,2"),
      b = parseTable("n,id,new\n2,1,");
    expect(compareTables(a, b, ["id"]).rows[0].fields).toEqual(["new"]);
    expect(compareTables(a, parseTable("n,id\n2,1"), ["id"]).counts.same).toBe(1);
  });
  it("blocks duplicates and implements deterministic first/last policy", () => {
    const a = parseTable("id,n\n1,a\n1,b"),
      b = parseTable("id,n\n1,b");
    const blocked = compareTables(a, b, ["id"]);
    expect(blocked.blocked).toBe(true);
    expect(blocked.leftDuplicates[0].rows).toEqual([2, 3]);
    expect(compareTables(a, b, ["id"], "first").counts.changed).toBe(1);
    expect(compareTables(a, b, ["id"], "last").counts.same).toBe(1);
  });
  it("normalizes edge whitespace only when opted in and rejects empty keys", () => {
    const a = parseTable("id,n\n 1 , a "),
      b = parseTable("id,n\n1,a");
    expect(compareTables(a, b, ["id"], "block", true).counts.same).toBe(1);
    expect(compareTables(a, b, ["id"]).counts.added).toBe(1);
    expect(() => compareTables(parseTable('id,n\n" ",a'), b, ["id"])).toThrow("emptyKey");
  });
  it("keeps composite keys collision-free when cells contain delimiters", () => {
    const a = parseTable("a,b,n\nx|y,z,1\nx,y|z,2");
    const b = parseTable("a,b,n\nx|y,z,1\nx,y|z,3");
    const r = compareTables(a, b, ["a", "b"]);
    expect(r.counts).toEqual({ added: 0, removed: 0, changed: 1, same: 1 });
  });
  it("escapes spreadsheet formulae in the audit export", () => {
    const a = parseTable("id,n\n1,safe"),
      b = parseTable("id,n\n1,=1+1");
    expect(exportComparison(compareTables(a, b, ["id"]), a, b)).toContain("'=1+1");
  });
});

describe("review, filters, pages and audit export", () => {
  const left = parseTable("id,code,note,retired\n001,0007,,old\n002,0010,stable,old\n003,0011,gone,old");
  const right = parseTable("id,code,note,new\n001,7,filled,\n002,0010,stable,\n004,0012,new,added");
  const result = compareTables(left, right, ["id"]);
  it("combines status and key/value search without converting leading zeroes", () => {
    expect(filterComparisonRows(result.rows, "changed", "001", "key").map((r) => r.key)).toEqual([["001"]]);
    expect(filterComparisonRows(result.rows, "added", "001", "key")).toEqual([]);
    expect(filterComparisonRows(result.rows, "changed", "0007", "value").map((r) => r.key)).toEqual([["001"]]);
    expect(filterComparisonRows(result.rows, "changed", "0007", "key")).toEqual([]);
    expect(filterComparisonRows(result.rows, "all", " FILLED ", "any")).toHaveLength(1);
    expect(filterComparisonRows(result.rows, "all", "no-such-value")).toEqual([]);
    expect(filterComparisonRows(result.rows, "all")).toHaveLength(4);
  });
  it("represents empty strings, absent columns/records and zeroes distinctly", () => {
    const row = result.rows[0],
      fields = fieldDetails(row, left, right);
    expect(fields.find((f) => f.name === "code")).toMatchObject({
      changed: true,
      before: { exists: true, value: "0007" },
      after: { exists: true, value: "7" },
    });
    expect(fields.find((f) => f.name === "note")!.before).toEqual({ exists: true, value: "" });
    expect(fields.find((f) => f.name === "new")!.before).toEqual({ exists: false, value: "", missing: "column" });
    expect(fields.find((f) => f.name === "new")!.after).toEqual({ exists: true, value: "" });
    const added = result.rows.find((r) => r.status === "added")!;
    expect(readCell(added, left, "id", "before").missing).toBe("row");
    expect(added.fields).not.toContain("retired");
    expect(fieldDetails(added, left, right).some((f) => f.name === "retired")).toBe(false);
  });
  it("paginates predictably, clamps invalid requests and never grows the DOM cumulatively", () => {
    const rows = Array.from({ length: 251 }, (_, i) => i);
    expect(paginateRows(rows, 2, 100).rows).toEqual(rows.slice(100, 200));
    expect(paginateRows(rows, 999, 100)).toMatchObject({ page: 3, pages: 3, start: 201, end: 251 });
    expect(paginateRows([], 99)).toMatchObject({ page: 1, pages: 1, start: 0, end: 0, total: 0 });
    expect(paginateRows(rows, -1, Infinity)).toMatchObject({ page: 1, size: 50 });
  });
  it("exports the selected filter across all pages, including unchanged records", () => {
    const a = parseTable("id,n\n001,x\n002,y\n003,z"),
      b = parseTable("id,n\n001,a\n002,b\n003,c");
    const compared = compareTables(a, b, ["id"]),
      filtered = filterComparisonRows(compared.rows, "changed");
    expect(paginateRows(filtered, 1, 1).rows).toHaveLength(1);
    const csv = Papa.parse<string[]>(exportComparison(compared, a, b, false, filtered).slice(1)).data;
    expect(csv).toHaveLength(4);
    expect(csv[3][1]).toBe('["003"]');
    const unchanged = compareTables(a, a, ["id"]);
    expect(Papa.parse<string[]>(exportComparison(unchanged, a, a, false, unchanged.rows).slice(1)).data).toHaveLength(7);
  });
  it("exports existence flags so absence cannot be confused with an empty string", () => {
    const csv = Papa.parse<string[]>(exportComparison(result, left, right).slice(1)).data;
    const field = csv.find((r) => r[1] === '["001"]' && r[2] === "new")!;
    expect(field.slice(3)).toEqual(["", "", "false", "true"]);
    expect(csv.find((r) => r[1] === '["001"]' && r[2] === "code")!.slice(3)).toEqual(["0007", "7", "true", "true"]);
  });
  it("respects ignored whitespace in detail change markers and escapes leading formula whitespace", () => {
    const a = parseTable("id,n\n1, a "),
      b = parseTable("id,n\n1,a");
    const row = compareTables(a, b, ["id"], "block", true).rows[0];
    expect(fieldDetails(row, a, b).every((f) => !f.changed)).toBe(true);
    expect(fieldDetails(row, a, b).find((f) => f.name === "n")!.before.value).toBe(" a ");
    const dangerous = parseTable('id,n\n1,"  =1+1"');
    const csv = Papa.parse<string[]>(exportComparison(compareTables(b, dangerous, ["id"]), b, dangerous).slice(1)).data;
    expect(csv[1][4]).toBe("'  =1+1");
  });
});
