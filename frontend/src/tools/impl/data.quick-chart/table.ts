import Papa from "papaparse";

/** Parse a number the way spreadsheets show it: "1,234.5", "12%", "$3,000", "(45)", "-7". Returns null when it isn't one. */
export function parseNumber(raw: string): number | null {
  let s = raw.trim().replace(/[\s  ]/g, "");
  if (!s) return null;
  let neg = false;
  const paren = /^\((.*)\)$/.exec(s);
  if (paren) {
    neg = true;
    s = paren[1];
  }
  s = s.replace(/%$/, "");
  s = s.replace(/^([+-]?)[$¥€£₩]/, "$1");
  if (s.includes(",")) {
    if (!/^[+-]?\d{1,3}(,\d{3})+(\.\d+)?$/.test(s)) return null;
    s = s.replace(/,/g, "");
  }
  if (!/^[+-]?(\d+\.?\d*|\.\d+)(e[+-]?\d+)?$/i.test(s)) return null;
  const n = Number(s);
  if (!Number.isFinite(n)) return null;
  return neg ? -n : n;
}

export type Delimiter = "\t" | "," | ";" | "|";

export interface ParsedTable {
  rows: string[][];
  delimiter: Delimiter | "";
}

/** Parse pasted CSV/TSV. Tab wins when the first line has one (Excel/Sheets copy), otherwise PapaParse detects. */
export function parseTable(text: string): ParsedTable {
  const src = text.replace(/^﻿/, "");
  if (!src.trim()) return { rows: [], delimiter: "" };
  const firstLine = src.split(/\r?\n/).find((l) => l.trim()) ?? "";
  const delimiter = firstLine.includes("\t") ? "\t" : "";
  const res = Papa.parse<string[]>(src, {
    delimiter,
    delimitersToGuess: [",", ";", "|"],
    skipEmptyLines: "greedy",
  });
  const rows = (res.data as string[][]).map((r) => r.map((c) => (c ?? "").trim()));
  const width = Math.max(0, ...rows.map((r) => r.length));
  for (const r of rows) while (r.length < width) r.push("");
  return { rows, delimiter: (res.meta.delimiter as Delimiter) || "" };
}

const numericShare = (cells: string[]) => {
  const filled = cells.filter((c) => c.trim() !== "");
  if (!filled.length) return 0;
  return filled.filter((c) => parseNumber(c) !== null).length / filled.length;
};

/** First row is a header when none of its cells is a number and some column below it is numeric (or the table is all text). */
export function detectHeader(rows: string[][]): boolean {
  if (rows.length < 2) return false;
  const first = rows[0];
  if (first.some((c) => parseNumber(c) !== null)) return false;
  return true;
}

export interface Column {
  name: string;
  numeric: boolean;
  /** Text cells (always present). */
  text: string[];
  /** Parsed numbers; null for blanks or non-numbers. */
  values: (number | null)[];
}

export interface Analysis {
  columns: Column[];
  rowCount: number;
}

export function analyze(rows: string[][], hasHeader: boolean): Analysis {
  if (!rows.length) return { columns: [], rowCount: 0 };
  const width = Math.max(...rows.map((r) => r.length));
  const body = hasHeader ? rows.slice(1) : rows;
  const columns: Column[] = [];
  for (let c = 0; c < width; c++) {
    const text = body.map((r) => r[c] ?? "");
    const header = hasHeader ? (rows[0][c] ?? "").trim() : "";
    columns.push({
      name: header || `Column ${c + 1}`,
      numeric: numericShare(text) >= 0.8,
      text,
      values: text.map((x) => parseNumber(x)),
    });
  }
  return { columns, rowCount: body.length };
}

/** Sensible defaults: first text column as labels (or the first column), every other numeric column as a series. */
export function defaultSelection(a: Analysis): { label: number; values: number[] } {
  if (!a.columns.length) return { label: 0, values: [] };
  let label = a.columns.findIndex((c) => !c.numeric);
  if (label < 0) label = 0;
  const values = a.columns.map((c, i) => (i !== label && c.numeric ? i : -1)).filter((i) => i >= 0);
  return { label, values };
}
