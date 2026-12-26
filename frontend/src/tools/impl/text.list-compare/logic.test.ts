import { describe, expect, it } from "vitest";
import { cleanList, compareLists, DEFAULT_OPTIONS, exportList } from "./logic";
describe("list comparison", () => {
  it("produces stable intersection, union and both directional differences", () => {
    const { sets } = compareLists("api\nworker\napi\nold", "worker\ncache");
    expect(sets.leftOnly).toEqual(["api", "old"]);
    expect(sets.rightOnly).toEqual(["cache"]);
    expect(sets.intersection).toEqual(["worker"]);
    expect(sets.union).toEqual(["api", "worker", "old", "cache"]);
    expect(sets.symmetric).toEqual(["api", "old", "cache"]);
    expect(sets.duplicatesA).toEqual(["api"]);
  });
  it("normalizes matching while retaining the first original spelling", () => {
    const r = compareLists(" API \napi\nＡＢＣ\n\n", "API\nABC", {
      ...DEFAULT_OPTIONS,
      ignoreCase: true,
      normalizeUnicode: true,
    });
    expect(r.sets.intersection).toEqual(["API", "ABC"]);
    expect(r.a.duplicateCount).toBe(1);
    expect(r.a.blankRemoved).toBe(2);
    expect(r.a.cleanedCount).toBe(2);
  });
  it("handles CRLF, lone CR, Unicode line endings, BOM and significant spaces", () => {
    expect(cleanList("\uFEFFa\r\nb\rc\u2028d", DEFAULT_OPTIONS).items).toEqual(["a", "b", "c", "d"]);
    expect(compareLists(" a ", "a", { ...DEFAULT_OPTIONS, trim: false }).sets.intersection).toEqual([]);
    expect(cleanList("\n", { ...DEFAULT_OPTIONS, ignoreBlank: false }).unique.size).toBe(1);
  });
  it("supports quoted delimited items and natural ordering", () => {
    expect(cleanList('"Doe, Jane",Sam', { ...DEFAULT_OPTIONS, separator: "," }).items).toEqual(["Doe, Jane", "Sam"]);
    expect(compareLists("host10\nhost2", "", { ...DEFAULT_OPTIONS, sort: true }).sets.uniqueA).toEqual(["host2", "host10"]);
    expect(() => cleanList('"oops', { ...DEFAULT_OPTIONS, separator: "," })).toThrow("invalidList");
  });
  it("handles empty lists and special map keys safely", () => {
    expect(compareLists("", "").sets.union).toEqual([]);
    expect(compareLists("__proto__\nconstructor", "__proto__").sets.intersection).toEqual(["__proto__"]);
  });
  it("limits large input and guards CSV spreadsheet formulae", () => {
    expect(() => cleanList("a\n".repeat(100_001), DEFAULT_OPTIONS)).toThrow("tooManyItems");
    expect(exportList(["=1+1", "hello,world"], true)).toContain("'=1+1");
    expect(exportList(["a", "b"])).toBe("a\nb");
  });
});
