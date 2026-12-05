import { describe, expect, it } from "vitest";
import { DIALECTS, formatSql, type SqlOptions } from "./sql";

const base: SqlOptions = { dialect: "sql", keywordCase: "upper", indent: 2 };
const fmt = async (s: string, o: Partial<SqlOptions> = {}) => {
  const r = await formatSql(s, { ...base, ...o });
  if (!r.ok) throw new Error(r.error.message);
  return r.output;
};

describe("SQL formatter", () => {
  it("formats and upper-cases keywords", async () => {
    expect(await fmt("select a,b from t where x=1 and y=2")).toBe("SELECT\n  a,\n  b\nFROM\n  t\nWHERE\n  x = 1\n  AND y = 2");
  });
  it("supports lower and preserve keyword case", async () => {
    expect(await fmt("SELECT a FROM t", { keywordCase: "lower" })).toBe("select\n  a\nfrom\n  t");
    expect(await fmt("Select a From t", { keywordCase: "preserve" })).toBe("Select\n  a\nFrom\n  t");
  });
  it("uses the requested indent", async () => {
    expect(await fmt("select a from t", { indent: 4 })).toBe("SELECT\n    a\nFROM\n    t");
    expect(await fmt("select a from t", { indent: "tab" })).toBe("SELECT\n\ta\nFROM\n\tt");
  });
  it("keeps Unicode in strings and identifiers", async () => {
    expect(await fmt("select '中文😀' as 名称 from t")).toContain("'中文😀'");
  });
  it("accepts every listed dialect", async () => {
    for (const d of DIALECTS) {
      const r = await formatSql("select 1", { ...base, dialect: d.id });
      expect(r.ok, d.id).toBe(true);
    }
  });
  it("handles dialect specific syntax", async () => {
    expect(await fmt("select `a` from t limit 1", { dialect: "mysql" })).toContain("`a`");
    expect(await fmt("select [a] from t", { dialect: "transactsql" })).toContain("[a]");
    expect(await fmt("select a::int from t", { dialect: "postgresql" })).toContain("::");
  });
  it("returns empty for empty input and an error for broken input", async () => {
    expect(await fmt("   ")).toBe("");
    const r = await formatSql("select 'unterminated", base);
    expect(r.ok).toBe(false);
    if (!r.ok) expect(r.error.message.length).toBeGreaterThan(0);
  });
});
