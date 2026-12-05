export type Dialect =
  | "sql"
  | "mysql"
  | "mariadb"
  | "postgresql"
  | "sqlite"
  | "transactsql"
  | "plsql"
  | "bigquery"
  | "db2"
  | "hive"
  | "spark"
  | "trino"
  | "redshift"
  | "snowflake"
  | "clickhouse"
  | "duckdb"
  | "tidb"
  | "singlestoredb"
  | "n1ql";

/** Display names are product names and stay untranslated, except the generic dialect (see messages). */
export const DIALECTS: { id: Dialect; name: string }[] = [
  { id: "sql", name: "Standard SQL" },
  { id: "mysql", name: "MySQL" },
  { id: "mariadb", name: "MariaDB" },
  { id: "postgresql", name: "PostgreSQL" },
  { id: "sqlite", name: "SQLite" },
  { id: "transactsql", name: "SQL Server (T-SQL)" },
  { id: "plsql", name: "Oracle PL/SQL" },
  { id: "bigquery", name: "BigQuery" },
  { id: "db2", name: "IBM Db2" },
  { id: "hive", name: "Hive" },
  { id: "spark", name: "Spark SQL" },
  { id: "trino", name: "Trino / Presto" },
  { id: "redshift", name: "Amazon Redshift" },
  { id: "snowflake", name: "Snowflake" },
  { id: "clickhouse", name: "ClickHouse" },
  { id: "duckdb", name: "DuckDB" },
  { id: "tidb", name: "TiDB" },
  { id: "singlestoredb", name: "SingleStoreDB" },
  { id: "n1ql", name: "Couchbase N1QL" },
];

export type KeywordCase = "upper" | "lower" | "preserve";

export interface SqlOptions {
  dialect: Dialect;
  keywordCase: KeywordCase;
  /** 2, 4, 8 spaces or "tab" */
  indent: number | "tab";
}

export interface SqlError {
  message: string;
  line?: number;
  column?: number;
}
export type SqlResult = { ok: true; output: string } | { ok: false; error: SqlError };

export async function formatSql(input: string, o: SqlOptions): Promise<SqlResult> {
  if (!input.trim()) return { ok: true, output: "" };
  const { format } = await import("sql-formatter");
  try {
    const output = format(input, {
      language: o.dialect,
      keywordCase: o.keywordCase,
      tabWidth: o.indent === "tab" ? 4 : o.indent,
      useTabs: o.indent === "tab",
    });
    return { ok: true, output };
  } catch (e) {
    const raw = e instanceof Error ? e.message : String(e);
    const m = /line (\d+) column (\d+)/i.exec(raw);
    const message = raw
      .split("\n")[0]
      .replace(/^Parse error:\s*/i, "")
      .replace(/\s*at line \d+ column \d+\.?/i, "")
      .trim();
    return { ok: false, error: { message, line: m ? +m[1] : undefined, column: m ? +m[2] : undefined } };
  }
}
