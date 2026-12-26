import { describe, expect, it } from "vitest";
import {
  CLEAN_MAX_BYTES,
  CLEAN_MAX_ROWS,
  CleanupError,
  cleanupTable,
  exportCleanup,
  parseCleanup,
  redactCleanupResult,
  type CleanupOptions,
} from "./clean";
const defaults: CleanupOptions = { trim: true, removeBlank: true, dedupe: false, keys: [], keep: "first", mask: [] };
describe("table cleanup", () => {
  it("preserves leading zeros, quoted separators, multiline strings and literal numbers", () => {
    const table = parseCleanup('id,note,value\r\n001,"hello, world",1e10\r\n002,"line 1\nline 2",00042\r\n');
    expect(table.rows).toEqual([
      ["001", "hello, world", "1e10"],
      ["002", "line 1\nline 2", "00042"],
    ]);
    const result = cleanupTable(table, defaults);
    expect(parseCleanup(exportCleanup(result, ",").text).rows).toEqual(table.rows);
  });
  it("understands TSV, duplicate/empty headers and optional headerless data", () => {
    expect(parseCleanup("id\tvalue\n001\tname").delimiter).toBe("\t");
    expect(parseCleanup("a,a,\n1,2,3").headers).toEqual(["a", "a", ""]);
    expect(parseCleanup("001\tA\n002\tB", "\t", false).rows).toEqual([
      ["001", "A"],
      ["002", "B"],
    ]);
  });
  it("pads short rows, keeps blank records for explicit cleanup, rejects excess columns", () => {
    const table = parseCleanup("a,b\n1\n\n2,3\n");
    expect(table.rows).toEqual([
      ["1", ""],
      ["", ""],
      ["2", "3"],
    ]);
    expect(table.paddedRows).toBe(2);
    expect(() => parseCleanup("a,b\n1,2,3")).toThrow("rowWidth");
    expect(() => parseCleanup('a,b\n"unterminated,field')).toThrow("invalidCsv");
  });
  it("trims before deduplicating and preserves first/last survivors in original order", () => {
    const table = parseCleanup("id,name\n 001 , first \n002,second\n001,last\n003,third");
    const first = cleanupTable(table, { ...defaults, dedupe: true, keys: [0] });
    const last = cleanupTable(table, { ...defaults, dedupe: true, keys: [0], keep: "last" });
    expect(first.rows.map((row) => row.values)).toEqual([
      ["001", "first"],
      ["002", "second"],
      ["003", "third"],
    ]);
    expect(last.rows.map((row) => row.sourceRow)).toEqual([3, 4, 5]);
    expect(last.counts.duplicate).toBe(1);
    expect(table.rows[0]).toEqual([" 001 ", " first "]);
  });
  it("deduplicates complete rows collision-safely and removes whitespace-only records", () => {
    const result = cleanupTable(parseCleanup('a,b\n"a,b",c\na,"b,c"\n"a,b",c\n , '), { ...defaults, dedupe: true });
    expect(result.rows).toHaveLength(2);
    expect(result.counts.duplicate).toBe(1);
    expect(result.counts.blank).toBe(1);
  });
  it("masks all nonempty selected data cells after dedupe without changing headers", () => {
    const table = parseCleanup("id,email\n001,a@example.test\n002,b@example.test\n003,");
    const result = cleanupTable(table, { ...defaults, dedupe: true, keys: [1], mask: [1] });
    expect(result.rows).toHaveLength(3);
    expect(result.rows.map((row) => row.values[1])).toEqual(["••••", "••••", ""]);
    expect(result.table.headers[1]).toBe("email");
    expect(result.counts.masked).toBe(2);
    expect(result.changes[0]!.before[1]).toBe("••••");
    expect(result.table.rows[0]![1]).toBe("••••");
    expect(JSON.stringify(result)).not.toContain("a@example.test");
    expect(table.rows[0]![1]).toBe("a@example.test");
  });
  it("redacts removed duplicates, blank history, originals and snapshots while preserving headers", () => {
    const table = parseCleanup("id,email,note\n001,first@example.test,keep\n001,removed@example.test,duplicate\n,  ,");
    const result = cleanupTable(table, { ...defaults, dedupe: true, keys: [0], mask: [1] });
    expect(result.table.headers).toEqual(["id", "email", "note"]);
    expect(result.maskedColumns).toEqual([1]);
    expect(result.changes.find((row) => row.kind === "duplicate")!.before[1]).toBe("••••");
    expect(result.changes.find((row) => row.kind === "blank")!.before[1]).toBe("••••");
    expect(result.rows[0]!.original[1]).toBe("••••");
    expect(result.rows[0]!.original[0]).toBe("001");
    expect(JSON.stringify(result)).not.toMatch(/(?:first|removed)@example\.test/);
    expect(exportCleanup(result, ",").text).not.toContain("@example.test");
  });
  it("immediately redacts old result snapshots and never unmasks them when a selection changes", () => {
    const initial = cleanupTable(parseCleanup("id,email\n001,private@example.test\n001,duplicate@example.test"), {
      ...defaults,
      dedupe: true,
      keys: [0],
    });
    const safe = redactCleanupResult(initial, [1]);
    expect(JSON.stringify(safe)).not.toContain("@example.test");
    const changed = redactCleanupResult(safe, [0]);
    expect(changed.maskedColumns).toEqual([0, 1]);
    expect(changed.rows[0]!.values).toEqual(["••••", "••••"]);
    expect(redactCleanupResult(changed, []).rows[0]!.values).toEqual(["••••", "••••"]);
    expect(changed.table.headers).toEqual(["id", "email"]);
    expect(initial.rows[0]!.original[1]).toBe("private@example.test");
  });
  it("keeps masking confined to data cells, including a headerless first record", () => {
    const table = parseCleanup("secret@example.test,unchanged", ",", false);
    const result = cleanupTable(table, { ...defaults, mask: [0] });
    expect(result.rows[0]!.values).toEqual(["••••", "unchanged"]);
    expect(result.table.headers).toEqual([]);
    expect(result.rows[0]!.sourceRow).toBe(1);
  });
  it("protects formula-like cells in every exported row and header for CSV and TSV", () => {
    const table = parseCleanup('=header,value\n001,"  =SUM(A1:A2)"\n002,+cmd\n003,-123\n004,@call\n005,safe');
    const result = cleanupTable(table, { ...defaults, trim: false });
    for (const delimiter of [",", "\t"] as const) {
      const output = exportCleanup(result, delimiter);
      expect(output.escaped).toBe(5);
      const exported = parseCleanup(output.text, delimiter);
      expect(exported.headers[0]).toBe("'=header");
      expect(exported.rows[0]![1]).toBe("'  =SUM(A1:A2)");
      expect(exported.rows[0]![0]).toBe("001");
    }
  });
  it("rejects invalid selected columns and enforces byte/record/column limits", () => {
    expect(() => cleanupTable(parseCleanup("a\n1"), { ...defaults, mask: [-1] })).toThrow("invalidColumns");
    expect(() => parseCleanup("x".repeat(CLEAN_MAX_BYTES + 1))).toThrow("tooLarge");
    expect(() => parseCleanup("x\n".repeat(CLEAN_MAX_ROWS + 3))).toThrow("tooLarge");
    expect(() => parseCleanup(Array(251).fill("x").join(","))).toThrow("tooLarge");
    expect(() => parseCleanup("")).toThrow(CleanupError);
  });
});
