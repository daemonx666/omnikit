import Papa from "papaparse";
export const CLEAN_MAX_BYTES = 5_000_000;
export const CLEAN_MAX_ROWS = 50_000;
export const CLEAN_MAX_COLUMNS = 250;
export const CLEAN_MAX_CELLS = 1_000_000;
export type CleanDelimiter = "" | "," | "\t" | ";";
export class CleanupError extends Error {
  constructor(
    public code: "tooLarge" | "invalidCsv" | "rowWidth" | "noData" | "chooseKeys" | "invalidColumns" | "exportTooLarge",
    public record = 0,
  ) {
    super(code);
  }
}
export interface CleanupTable {
  headers: string[];
  rows: string[][];
  columns: number;
  hasHeader: boolean;
  delimiter: string;
  paddedRows: number;
}
export interface CleanupOptions {
  trim: boolean;
  removeBlank: boolean;
  dedupe: boolean;
  keys: number[];
  keep: "first" | "last";
  mask: number[];
}
export interface CleanupRow {
  sourceRow: number;
  values: string[];
  original: string[];
  changed: number[];
}
export interface CleanupChange {
  sourceRow: number;
  kind: "changed" | "blank" | "duplicate";
  before: string[];
  after?: string[];
  columns: number[];
}
export interface CleanupResult {
  table: CleanupTable;
  maskedColumns: number[];
  rows: CleanupRow[];
  changes: CleanupChange[];
  counts: {
    input: number;
    output: number;
    blank: number;
    duplicate: number;
    trimmed: number;
    masked: number;
    changed: number;
    cells: number;
  };
}

export function parseCleanup(source: string, delimiter: CleanDelimiter = "", hasHeader = true): CleanupTable {
  if (source.length > CLEAN_MAX_BYTES || new TextEncoder().encode(source).byteLength > CLEAN_MAX_BYTES)
    throw new CleanupError("tooLarge");
  const input = source.replace(/^\uFEFF/, "");
  if (!input) throw new CleanupError("noData");
  if (input.includes("\0")) throw new CleanupError("invalidCsv");
  const data: string[][] = [];
  let failure: CleanupError | null = null,
    detected = delimiter || ",",
    cells = 0;
  Papa.parse<string[]>(input, {
    delimiter,
    delimitersToGuess: [",", "\t", ";"],
    dynamicTyping: false,
    skipEmptyLines: false,
    step(result, parser) {
      if (result.errors.some((error) => error.code !== "UndetectableDelimiter")) {
        failure = new CleanupError("invalidCsv", data.length + 1);
        parser.abort();
        return;
      }
      const row = result.data;
      cells += row.length;
      if (
        row.length > CLEAN_MAX_COLUMNS ||
        data.length >= CLEAN_MAX_ROWS + 2 ||
        cells > CLEAN_MAX_CELLS + CLEAN_MAX_COLUMNS
      ) {
        failure = new CleanupError("tooLarge");
        parser.abort();
        return;
      }
      const value = result.meta.delimiter;
      if (value === "," || value === "\t" || value === ";") detected = value;
      data.push(row);
    },
  });
  if (failure) throw failure;
  if (/(?:\r\n|\n|\r)$/.test(input) && data.at(-1)?.length === 1 && data.at(-1)?.[0] === "") data.pop();
  const headers = hasHeader ? (data.shift() ?? []) : [];
  const columns = hasHeader ? headers.length : data.reduce((width, row) => Math.max(width, row.length), 0);
  if (!columns) throw new CleanupError("noData");
  if (data.length > CLEAN_MAX_ROWS || columns > CLEAN_MAX_COLUMNS || data.length * columns > CLEAN_MAX_CELLS)
    throw new CleanupError("tooLarge");
  let paddedRows = 0;
  const rows = data.map((row, index) => {
    if (row.length > columns) throw new CleanupError("rowWidth", index + (hasHeader ? 2 : 1));
    if (row.length < columns) {
      paddedRows++;
      return [...row, ...Array<string>(columns - row.length).fill("")];
    }
    return row;
  });
  return { headers, rows, columns, hasHeader, delimiter: detected, paddedRows };
}

/** Order is trim → drop blank records → deduplicate → mask. Headers stay verbatim. */
export function cleanupTable(table: CleanupTable, options: CleanupOptions): CleanupResult {
  if (
    table.rows.length > CLEAN_MAX_ROWS ||
    table.columns > CLEAN_MAX_COLUMNS ||
    table.rows.length * table.columns > CLEAN_MAX_CELLS
  )
    throw new CleanupError("tooLarge");
  for (const column of [...options.keys, ...options.mask])
    if (!Number.isInteger(column) || column < 0 || column >= table.columns) throw new CleanupError("invalidColumns");
  if (options.keep !== "first" && options.keep !== "last") throw new CleanupError("invalidColumns");
  const keys = [...new Set(options.keys)],
    masks = new Set(options.mask);
  const counts = {
    input: table.rows.length,
    output: 0,
    blank: 0,
    duplicate: 0,
    trimmed: 0,
    masked: 0,
    changed: 0,
    cells: 0,
  };
  const changes: CleanupChange[] = [];
  const prepared = table.rows
    .map((original, index) => {
      if (original.length !== table.columns || original.some((value) => typeof value !== "string"))
        throw new CleanupError("rowWidth", index + (table.hasHeader ? 2 : 1));
      const values = original.map((value) => {
        const next = options.trim ? value.trim() : value;
        return next;
      });
      return { original, values, sourceRow: index + (table.hasHeader ? 2 : 1) };
    })
    .filter((row) => {
      if (options.removeBlank && row.values.every((value) => !value.trim())) {
        counts.blank++;
        changes.push({ sourceRow: row.sourceRow, kind: "blank", before: row.original, columns: [] });
        return false;
      }
      return true;
    });
  const rowKey = (values: string[]) => JSON.stringify(keys.length ? keys.map((column) => values[column]) : values);
  const winner = new Map<string, number>();
  if (options.dedupe)
    prepared.forEach((row, index) => {
      const key = rowKey(row.values);
      if (!winner.has(key) || options.keep === "last") winner.set(key, index);
    });
  const rows: CleanupRow[] = [];
  prepared.forEach((row, index) => {
    if (options.dedupe && winner.get(rowKey(row.values)) !== index) {
      counts.duplicate++;
      changes.push({ sourceRow: row.sourceRow, kind: "duplicate", before: row.original, columns: [] });
      return;
    }
    counts.trimmed += row.values.reduce((count, value, column) => count + (value !== row.original[column] ? 1 : 0), 0);
    const values = row.values.map((value, column) => {
      if (masks.has(column) && value !== "") {
        counts.masked++;
        return "••••";
      }
      return value;
    });
    const changed = values.flatMap((value, column) => (value !== row.original[column] ? [column] : []));
    if (changed.length) {
      counts.changed++;
      counts.cells += changed.length;
      changes.push({ sourceRow: row.sourceRow, kind: "changed", before: row.original, after: values, columns: changed });
    }
    rows.push({ sourceRow: row.sourceRow, values, original: row.original, changed });
  });
  counts.output = rows.length;
  changes.sort((a, b) => a.sourceRow - b.sourceRow);
  return redactCleanupResult({ table, maskedColumns: [], rows, changes, counts }, options.mask);
}

export const CLEAN_MASK = "••••";
/** Sanitize every result-owned copy, including removed records and before values.
 * Existing redaction is monotonic: changing the selection cannot reveal old data.
 * The source table is retained separately by its editor and is never mutated.
 */
export function redactCleanupResult(result: CleanupResult, selected: readonly number[]): CleanupResult {
  const maskedColumns = [...new Set([...result.maskedColumns, ...selected])]
    .filter((column) => Number.isInteger(column) && column >= 0 && column < result.table.columns)
    .sort((a, b) => a - b);
  if (!maskedColumns.length) return result;
  const mask = new Set(maskedColumns),
    cache = new WeakMap<string[], string[]>();
  const project = (values: string[]) => {
    const cached = cache.get(values);
    if (cached) return cached;
    const safe = values.map((value, column) => (mask.has(column) && value !== "" ? CLEAN_MASK : value));
    cache.set(values, safe);
    return safe;
  };
  return {
    ...result,
    maskedColumns,
    table: { ...result.table, headers: [...result.table.headers], rows: result.table.rows.map(project) },
    rows: result.rows.map((row) => ({ ...row, values: project(row.values), original: project(row.original) })),
    changes: result.changes.map((change) => ({
      ...change,
      before: project(change.before),
      after: change.after ? project(change.after) : undefined,
    })),
  };
}

export const isFormulaLike = (value: string): boolean => /^[\s\uFEFF]*[=+\-@]|^[\t\r\n]/.test(value);
export function exportCleanup(result: CleanupResult, delimiter: "," | "\t"): { text: string; escaped: number } {
  let escaped = 0;
  const protect = (value: string) => {
    if (isFormulaLike(value)) {
      escaped++;
      return "'" + value;
    }
    return value;
  };
  const records = [...(result.table.hasHeader ? [result.table.headers] : []), ...result.rows.map((row) => row.values)].map(
    (row) => row.map(protect),
  );
  const text = Papa.unparse(records, { delimiter, quotes: true, newline: "\r\n" });
  if (text.length > 32_000_000 || new TextEncoder().encode(text).byteLength > 32_000_000)
    throw new CleanupError("exportTooLarge");
  return { text, escaped };
}
