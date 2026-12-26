import Papa from "papaparse";
export type Separator = "lines" | "," | ";" | "\t";
export interface Options {
  separator: Separator;
  trim: boolean;
  ignoreBlank: boolean;
  ignoreCase: boolean;
  normalizeUnicode: boolean;
  sort: boolean;
}
export const DEFAULT_OPTIONS: Options = {
  separator: "lines",
  trim: true,
  ignoreBlank: true,
  ignoreCase: false,
  normalizeUnicode: false,
  sort: false,
};
export type ResultKind =
  "leftOnly" | "intersection" | "rightOnly" | "union" | "symmetric" | "uniqueA" | "uniqueB" | "duplicatesA" | "duplicatesB";
export interface ListData {
  items: string[];
  keys: string[];
  unique: Map<string, string>;
  duplicates: string[];
  blankRemoved: number;
  duplicateCount: number;
  cleanedCount: number;
}
export class ListError extends Error {
  constructor(public code: "tooLarge" | "tooManyItems" | "invalidList") {
    super(code);
  }
}
export function cleanList(source: string, options: Options): ListData {
  if (source.length > 2_000_000 || new TextEncoder().encode(source).length > 2_000_000) throw new ListError("tooLarge");
  let raw: string[];
  if (!source) raw = [];
  else if (options.separator === "lines") raw = source.replace(/^\uFEFF/, "").split(/\r\n|[\n\r\u2028\u2029]/);
  else {
    const parsed = Papa.parse<string[]>(source.replace(/^\uFEFF/, ""), { delimiter: options.separator });
    if (parsed.errors.length) throw new ListError("invalidList");
    raw = [];
    for (const row of parsed.data) {
      if (raw.length + row.length > 100_000) throw new ListError("tooManyItems");
      for (const item of row) raw.push(item);
    }
  }
  if (raw.length > 100_000) throw new ListError("tooManyItems");
  const result: ListData = {
    items: [],
    keys: [],
    unique: new Map(),
    duplicates: [],
    blankRemoved: 0,
    duplicateCount: 0,
    cleanedCount: 0,
  };
  const duplicated = new Set<string>();
  for (const original of raw) {
    let value = options.trim ? original.trim() : original;
    if (options.normalizeUnicode) value = value.normalize("NFKC");
    if (options.ignoreBlank && !value.trim()) {
      result.blankRemoved++;
      continue;
    }
    if (value !== original) result.cleanedCount++;
    const key = options.ignoreCase ? value.toLowerCase() : value;
    result.items.push(value);
    result.keys.push(key);
    if (result.unique.has(key)) {
      result.duplicateCount++;
      if (!duplicated.has(key)) {
        result.duplicates.push(result.unique.get(key)!);
        duplicated.add(key);
      }
    } else result.unique.set(key, value);
  }
  return result;
}
export function compareLists(
  a: string,
  b: string,
  options: Options = DEFAULT_OPTIONS,
): { a: ListData; b: ListData; sets: Record<ResultKind, string[]> } {
  const left = cleanList(a, options),
    right = cleanList(b, options);
  const leftOnly = [...left.unique].filter(([key]) => !right.unique.has(key)).map(([, value]) => value);
  const rightOnly = [...right.unique].filter(([key]) => !left.unique.has(key)).map(([, value]) => value);
  const union = new Map(left.unique);
  right.unique.forEach((value, key) => {
    if (!union.has(key)) union.set(key, value);
  });
  const sets: Record<ResultKind, string[]> = {
    leftOnly,
    rightOnly,
    intersection: [...left.unique].filter(([key]) => right.unique.has(key)).map(([, value]) => value),
    union: [...union.values()],
    symmetric: [...leftOnly, ...rightOnly],
    uniqueA: [...left.unique.values()],
    uniqueB: [...right.unique.values()],
    duplicatesA: left.duplicates,
    duplicatesB: right.duplicates,
  };
  if (options.sort)
    for (const key of Object.keys(sets) as ResultKind[])
      sets[key] = [...sets[key]].sort((a, b) => a.localeCompare(b, undefined, { numeric: true }));
  return { a: left, b: right, sets };
}
export function exportList(items: string[], csv = false): string {
  return csv
    ? "\uFEFF" + Papa.unparse([["value"], ...items.map((item) => [item])], { escapeFormulae: true, newline: "\r\n" })
    : items.join("\n");
}
