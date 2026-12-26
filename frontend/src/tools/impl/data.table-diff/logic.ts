import Papa from "papaparse";

export type Delimiter = "" | "," | "\t" | ";";
export type DuplicatePolicy = "block" | "first" | "last";
export type Status = "added" | "removed" | "changed" | "same";
export interface Table {
  headers: string[];
  rows: string[][];
  delimiter: string;
}
export interface Duplicate {
  key: string[];
  rows: number[];
}
export interface ComparedRow {
  key: string[];
  status: Status;
  before?: string[];
  after?: string[];
  fields: string[];
}
export interface Comparison {
  headers: string[];
  rows: ComparedRow[];
  leftDuplicates: Duplicate[];
  rightDuplicates: Duplicate[];
  counts: Record<Status, number>;
  blocked: boolean;
}
export class TableError extends Error {
  constructor(
    public code: "tooLarge" | "invalidCsv" | "invalidHeaders" | "rowWidth" | "missingKey" | "emptyKey" | "exportTooLarge",
    public detail = "",
  ) {
    super(code);
  }
}
export function parseTable(source: string, delimiter: Delimiter = ""): Table {
  if (source.length > 5_000_000 || new TextEncoder().encode(source).length > 5_000_000) throw new TableError("tooLarge");
  if (!source.trim()) return { headers: [], rows: [], delimiter: delimiter || "," };
  const parsed = Papa.parse<string[]>(source.replace(/^\uFEFF/, ""), {
    delimiter,
    delimitersToGuess: [",", "\t", ";"],
    skipEmptyLines: "greedy",
  });
  if (parsed.errors.some((e) => e.code !== "UndetectableDelimiter"))
    throw new TableError("invalidCsv", String((parsed.errors[0].row ?? 0) + 1));
  const data = parsed.data;
  const headers = (data.shift() ?? []).map((v) => v.trim());
  if (!headers.length || headers.some((v) => !v) || new Set(headers).size !== headers.length)
    throw new TableError("invalidHeaders");
  if (headers.length > 250 || data.length > 50_000 || headers.length * data.length > 1_000_000)
    throw new TableError("tooLarge");
  const bad = data.findIndex((row) => row.length !== headers.length);
  if (bad >= 0) throw new TableError("rowWidth", String(bad + 2));
  return { headers, rows: data, delimiter: parsed.meta.delimiter };
}
function index(table: Table, keys: string[], policy: DuplicatePolicy, trim: boolean) {
  const positions = keys.map((k) => table.headers.indexOf(k));
  const map = new Map<string, string[]>();
  const locations = new Map<string, number[]>();
  const values = new Map<string, string[]>();
  table.rows.forEach((row, i) => {
    const key = positions.map((pos) => (trim ? row[pos].trim() : row[pos]));
    if (key.some((v) => !v.trim())) throw new TableError("emptyKey", String(i + 2));
    const id = JSON.stringify(key);
    const rows = locations.get(id);
    if (rows) rows.push(i + 2);
    else locations.set(id, [i + 2]);
    values.set(id, key);
    if (!map.has(id) || policy === "last") map.set(id, row);
  });
  const duplicates: Duplicate[] = [];
  locations.forEach((rows, id) => {
    if (rows.length > 1) duplicates.push({ key: values.get(id)!, rows });
  });
  return { map, duplicates, values };
}
export function compareTables(
  left: Table,
  right: Table,
  keys: string[],
  policy: DuplicatePolicy = "block",
  trim = false,
): Comparison {
  if (!keys.length || keys.some((k) => !left.headers.includes(k) || !right.headers.includes(k)))
    throw new TableError("missingKey");
  const a = index(left, keys, policy, trim),
    b = index(right, keys, policy, trim);
  const result: Comparison = {
    headers: [...new Set([...left.headers, ...right.headers])],
    rows: [],
    leftDuplicates: a.duplicates,
    rightDuplicates: b.duplicates,
    counts: { added: 0, removed: 0, changed: 0, same: 0 },
    blocked: policy === "block" && !!(a.duplicates.length + b.duplicates.length),
  };
  if (result.blocked) return result;
  const leftPositions = new Map(left.headers.map((h, i) => [h, i]));
  const rightPositions = new Map(right.headers.map((h, i) => [h, i]));
  for (const id of new Set([...a.map.keys(), ...b.map.keys()])) {
    const before = a.map.get(id),
      after = b.map.get(id);
    const fields = result.headers.filter((h) => {
      const ai = leftPositions.get(h),
        bi = rightPositions.get(h);
      const beforeExists = !!before && ai !== undefined,
        afterExists = !!after && bi !== undefined;
      if (beforeExists !== afterExists) return true;
      if (!beforeExists || !afterExists) return false;
      return (trim ? before![ai!].trim() : before![ai!]) !== (trim ? after![bi!].trim() : after![bi!]);
    });
    const status: Status = !before ? "added" : !after ? "removed" : fields.length ? "changed" : "same";
    result.counts[status]++;
    result.rows.push({ key: a.values.get(id) ?? b.values.get(id)!, before, after, status, fields });
  }
  return result;
}
export type StatusFilter = "all" | "changes" | Status;
export type SearchScope = "any" | "key" | "value";
export function filterComparisonRows(
  rows: ComparedRow[],
  status: StatusFilter = "changes",
  query = "",
  scope: SearchScope = "any",
): ComparedRow[] {
  const text = query.trim().toLowerCase();
  const contains = (values?: string[]) => values?.some((value) => value.toLowerCase().includes(text)) ?? false;
  return rows.filter((row) => {
    if (status === "changes" ? row.status === "same" : status !== "all" && row.status !== status) return false;
    if (!text) return true;
    return (scope !== "value" && contains(row.key)) || (scope !== "key" && (contains(row.before) || contains(row.after)));
  });
}
export function paginateRows<T>(rows: T[], requestedPage = 1, requestedSize = 50) {
  const size = Number.isFinite(requestedSize) ? Math.max(1, Math.min(100, Math.floor(requestedSize))) : 50;
  const pages = Math.max(1, Math.ceil(rows.length / size));
  const page = Number.isFinite(requestedPage) ? Math.max(1, Math.min(pages, Math.floor(requestedPage))) : 1;
  const start = (page - 1) * size;
  return {
    rows: rows.slice(start, start + size),
    page,
    pages,
    total: rows.length,
    start: rows.length ? start + 1 : 0,
    end: Math.min(start + size, rows.length),
    size,
  };
}
export interface CellValue {
  exists: boolean;
  value: string;
  missing?: "row" | "column";
}
export function readCell(row: ComparedRow, table: Table, field: string, side: "before" | "after"): CellValue {
  if (!row[side]) return { exists: false, value: "", missing: "row" };
  const index = table.headers.indexOf(field);
  return index < 0 ? { exists: false, value: "", missing: "column" } : { exists: true, value: row[side]![index] };
}
export interface FieldDetail {
  name: string;
  before: CellValue;
  after: CellValue;
  changed: boolean;
  kind: Status;
}
export function fieldDetails(row: ComparedRow, left: Table, right: Table): FieldDetail[] {
  const changes = new Set(row.fields);
  return [...new Set([...left.headers, ...right.headers])]
    .map((name) => {
      const before = readCell(row, left, name, "before"),
        after = readCell(row, right, name, "after");
      const changed = changes.has(name);
      const kind: Status =
        !before.exists && after.exists ? "added" : before.exists && !after.exists ? "removed" : changed ? "changed" : "same";
      return { name, before, after, changed, kind };
    })
    .filter((field) => field.before.exists || field.after.exists);
}
/** Auditable, bounded long-form CSV. Existence columns distinguish empty strings from absent values. */
export function exportComparison(
  result: Comparison,
  left: Table,
  right: Table,
  changesOnly = true,
  selectedRows: ComparedRow[] = result.rows,
): string {
  const csvOptions = { escapeFormulae: /^[\s\uFEFF]*[=+\-@]|^[\t\r\n]/, quotes: true, newline: "\r\n" };
  const chunks = [
    "\uFEFF" + Papa.unparse([["status", "key", "field", "before", "after", "before_exists", "after_exists"]], csvOptions),
  ];
  const positionsLeft = new Map(left.headers.map((name, i) => [name, i]));
  const positionsRight = new Map(right.headers.map((name, i) => [name, i]));
  let records: string[][] = [],
    count = 0,
    bytes = 0;
  const flush = () => {
    if (!records.length) return;
    const chunk = "\r\n" + Papa.unparse(records, csvOptions);
    bytes += new TextEncoder().encode(chunk).length;
    if (bytes > 32_000_000) throw new TableError("exportTooLarge");
    chunks.push(chunk);
    records = [];
  };
  for (const row of selectedRows) {
    if (changesOnly && row.status === "same") continue;
    const names = row.status === "same" ? result.headers : row.fields;
    for (const field of names) {
      if (++count > 250_000) throw new TableError("exportTooLarge");
      const ai = positionsLeft.get(field),
        bi = positionsRight.get(field);
      const beforeExists = !!row.before && ai !== undefined,
        afterExists = !!row.after && bi !== undefined;
      records.push([
        row.status,
        JSON.stringify(row.key),
        field,
        beforeExists ? row.before![ai!] : "",
        afterExists ? row.after![bi!] : "",
        String(beforeExists),
        String(afterExists),
      ]);
      if (records.length >= 2000) flush();
    }
  }
  flush();
  return chunks.join("");
}
