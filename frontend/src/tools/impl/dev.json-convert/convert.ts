/**
 * Convert between JSON, YAML, TOML, XML and CSV through a plain JS value.
 * Every parse/stringify returns a result object; nothing here throws.
 */

export type Format = "json" | "yaml" | "toml" | "xml" | "csv";
export const FORMATS: Format[] = ["json", "yaml", "toml", "xml", "csv"];

export interface ConvertError {
  message: string;
  line?: number;
  column?: number;
}
export type Result<T> = { ok: true; value: T } | { ok: false; error: ConvertError };

export interface Options {
  /** 2, 4 or "tab" */
  indent: 2 | 4 | "tab";
  /** CSV: turn "123", "true" into numbers/booleans (only when it round-trips exactly). */
  inferTypes: boolean;
  /** CSV import: expand "a.b" columns into nested objects. */
  expandKeys: boolean;
}

export const DEFAULT_OPTIONS: Options = { indent: 2, inferTypes: true, expandKeys: false };

const fail = (message: string, line?: number, column?: number): { ok: false; error: ConvertError } => ({
  ok: false,
  error: { message, line, column },
});
const ok = <T>(value: T): Result<T> => ({ ok: true, value });
const errText = (e: unknown) => (e instanceof Error ? e.message : String(e));
const firstLine = (s: string) => s.split("\n")[0].trim();

function lineColOf(src: string, offset: number) {
  let line = 1;
  let column = 1;
  for (let i = 0; i < offset && i < src.length; i++) {
    if (src[i] === "\n") {
      line++;
      column = 1;
    } else column++;
  }
  return { line, column };
}

// ---------- JSON ----------

function parseJson(text: string): Result<unknown> {
  try {
    return ok(JSON.parse(text));
  } catch (e) {
    const msg = errText(e);
    let m = /line (\d+) column (\d+)/.exec(msg);
    if (m) return fail(msg.replace(/\s*\(?at line.*$/, "").trim(), +m[1], +m[2]);
    m = /position (\d+)/.exec(msg);
    if (m) {
      const { line, column } = lineColOf(text, +m[1]);
      return fail(msg.replace(/\s*\(?at position.*$/, "").replace(/ in JSON$/, "").trim(), line, column);
    }
    return fail(msg);
  }
}

// ---------- YAML ----------

async function parseYaml(text: string): Promise<Result<unknown>> {
  const yaml = await import("js-yaml");
  try {
    return ok(normalize(yaml.load(text)));
  } catch (e: any) {
    const reason = firstLine(errText(e)).replace(/\s*\(\d+:\d+\)\s*$/, "");
    return fail(reason, e?.mark ? e.mark.line + 1 : undefined, e?.mark ? e.mark.column + 1 : undefined);
  }
}

// ---------- TOML ----------

async function parseToml(text: string): Promise<Result<unknown>> {
  const toml = await import("smol-toml");
  try {
    return ok(normalize(toml.parse(text)));
  } catch (e: any) {
    const msg = firstLine(errText(e)).replace(/^Invalid TOML document:\s*/, "");
    return fail(msg, typeof e?.line === "number" ? e.line : undefined, typeof e?.column === "number" ? e.column : undefined);
  }
}

// ---------- XML ----------

const XML_OPTS = {
  ignoreAttributes: false,
  attributeNamePrefix: "@_",
  textNodeName: "#text",
  parseTagValue: false,
  parseAttributeValue: false,
  trimValues: true,
  cdataPropName: "#cdata",
  commentPropName: "#comment",
};

async function parseXml(text: string): Promise<Result<unknown>> {
  const { XMLParser, XMLValidator } = await import("fast-xml-parser");
  const v = XMLValidator.validate(text);
  if (v !== true) return fail(v.err.msg, v.err.line, v.err.col);
  try {
    return ok(new XMLParser(XML_OPTS).parse(text));
  } catch (e) {
    return fail(errText(e));
  }
}

async function stringifyXml(value: unknown, opts: Options): Promise<Result<string>> {
  const { XMLBuilder } = await import("fast-xml-parser");
  let doc: unknown = value;
  const isObj = value !== null && typeof value === "object" && !Array.isArray(value);
  const keys = isObj ? Object.keys(value as object) : [];
  const single = isObj && keys.length === 1 && !Array.isArray((value as any)[keys[0]]) && !keys[0].startsWith("@_") && keys[0] !== "#text";
  if (!single) doc = { root: Array.isArray(value) ? { item: value } : value };
  try {
    const b = new XMLBuilder({
      ...XML_OPTS,
      format: true,
      indentBy: opts.indent === "tab" ? "\t" : " ".repeat(opts.indent),
      suppressEmptyNode: true,
    });
    const out = String(b.build(toXmlSafe(doc))).replace(/\s+$/, "");
    return ok(out);
  } catch (e) {
    return fail(errText(e));
  }
}

/** null/undefined become empty text; booleans and numbers become strings so the builder keeps them. */
function toXmlSafe(v: unknown): unknown {
  if (v === null || v === undefined) return "";
  if (Array.isArray(v)) return v.map(toXmlSafe);
  if (typeof v === "object") return Object.fromEntries(Object.entries(v as object).map(([k, x]) => [k, toXmlSafe(x)]));
  return String(v);
}

// ---------- CSV ----------

const CANONICAL_NUMBER = /^-?(0|[1-9]\d*)(\.\d+)?([eE][+-]?\d+)?$/;

export function inferValue(s: string): unknown {
  if (s === "true") return true;
  if (s === "false") return false;
  if (CANONICAL_NUMBER.test(s)) {
    const n = Number(s);
    if (Number.isFinite(n) && String(n) === s) return n;
  }
  return s;
}

export function flatten(value: unknown, prefix = "", out: Record<string, unknown> = {}): Record<string, unknown> {
  if (Array.isArray(value)) {
    if (value.length === 0 && prefix) out[prefix] = "[]";
    value.forEach((v, i) => flatten(v, prefix ? `${prefix}.${i}` : String(i), out));
  } else if (value !== null && typeof value === "object") {
    const entries = Object.entries(value as object);
    if (entries.length === 0 && prefix) out[prefix] = "{}";
    for (const [k, v] of entries) flatten(v, prefix ? `${prefix}.${k}` : k, out);
  } else out[prefix || "value"] = value;
  return out;
}

export function unflatten(row: Record<string, unknown>): Record<string, unknown> {
  const root: Record<string, any> = {};
  for (const [key, val] of Object.entries(row)) {
    const parts = key.split(".");
    let cur: any = root;
    for (let i = 0; i < parts.length; i++) {
      const p = parts[i];
      if (p === "__proto__" || p === "constructor" || p === "prototype") break;
      if (i === parts.length - 1) cur[p] = val;
      else {
        if (cur[p] === null || typeof cur[p] !== "object") cur[p] = {};
        cur = cur[p];
      }
    }
  }
  return arrayify(root) as Record<string, unknown>;
}

/** Objects whose keys are exactly 0..n-1 become arrays. */
function arrayify(v: any): any {
  if (v === null || typeof v !== "object") return v;
  for (const k of Object.keys(v)) v[k] = arrayify(v[k]);
  const keys = Object.keys(v);
  if (keys.length > 0 && keys.every((k, i) => k === String(i))) return keys.map((k) => v[k]);
  return v;
}

async function parseCsv(text: string, opts: Options): Promise<Result<unknown>> {
  const Papa = (await import("papaparse")).default;
  const r = Papa.parse<string[]>(text, { skipEmptyLines: "greedy" });
  const fatal = r.errors.find((e) => e.type === "Quotes") ?? r.errors.find((e) => e.code !== "TooFewFields" && e.code !== "TooManyFields" && e.code !== "UndetectableDelimiter");
  if (fatal) return fail(`${fatal.message}${fatal.row !== undefined ? ` (row ${fatal.row + 1})` : ""}`, fatal.row !== undefined ? fatal.row + 1 : undefined);
  const rows = r.data;
  if (rows.length === 0) return ok([]);
  const header = rows[0].map((h) => h.trim());
  const dup = header.find((h, i) => header.indexOf(h) !== i);
  if (dup !== undefined) return fail(`Duplicate column name: "${dup}"`, 1);
  const out = rows.slice(1).map((cells) => {
    const obj: Record<string, unknown> = {};
    header.forEach((h, i) => {
      const cell = cells[i] ?? "";
      obj[h] = opts.inferTypes ? inferValue(cell) : cell;
    });
    return opts.expandKeys ? unflatten(obj) : obj;
  });
  return ok(out);
}

async function stringifyCsv(value: unknown): Promise<Result<string>> {
  const Papa = (await import("papaparse")).default;
  const items = Array.isArray(value) ? value : [value];
  const rows = items.map((it) => flatten(it));
  const columns: string[] = [];
  const seen = new Set<string>();
  for (const r of rows) for (const k of Object.keys(r)) if (!seen.has(k)) (seen.add(k), columns.push(k));
  if (columns.length === 0) return ok("");
  const data = rows.map((r) =>
    columns.map((c) => {
      const v = r[c];
      return v === undefined || v === null ? "" : typeof v === "string" ? v : String(v);
    }),
  );
  return ok(Papa.unparse({ fields: columns, data }, { newline: "\n" }));
}

// ---------- shared ----------

function findNull(v: unknown, path: string): string | null {
  if (v === null) return path || "(root)";
  if (Array.isArray(v)) {
    for (let i = 0; i < v.length; i++) {
      const r = findNull(v[i], path ? `${path}.${i}` : String(i));
      if (r !== null) return r;
    }
  } else if (typeof v === "object" && v !== null) {
    for (const [k, x] of Object.entries(v)) {
      const r = findNull(x, path ? `${path}.${k}` : k);
      if (r !== null) return r;
    }
  }
  return null;
}

/** Dates (YAML/TOML) become ISO strings; bigint becomes a string-safe number or string. */
function normalize(v: unknown): unknown {
  if (v instanceof Date) {
    try {
      return v.toISOString();
    } catch {
      return String(v);
    }
  }
  if (typeof v === "bigint") return Number.isSafeInteger(Number(v)) ? Number(v) : v.toString();
  if (Array.isArray(v)) return v.map(normalize);
  if (v !== null && typeof v === "object") {
    const o: Record<string, unknown> = {};
    for (const [k, x] of Object.entries(v as object)) o[k] = normalize(x);
    return o;
  }
  return v;
}

export async function parse(format: Format, text: string, opts: Options = DEFAULT_OPTIONS): Promise<Result<unknown>> {
  text = text.replace(/^﻿/, "");
  switch (format) {
    case "json":
      return parseJson(text);
    case "yaml":
      return parseYaml(text);
    case "toml":
      return parseToml(text);
    case "xml":
      return parseXml(text);
    case "csv":
      return parseCsv(text, opts);
  }
}

export async function stringify(format: Format, value: unknown, opts: Options = DEFAULT_OPTIONS): Promise<Result<string>> {
  const indent = opts.indent === "tab" ? "\t" : opts.indent;
  try {
    switch (format) {
      case "json":
        return ok(JSON.stringify(value, null, indent) ?? "");
      case "yaml": {
        const yaml = await import("js-yaml");
        return ok(yaml.dump(value, { indent: opts.indent === "tab" ? 2 : opts.indent, lineWidth: -1 }).replace(/\n$/, ""));
      }
      case "toml": {
        if (value === null || typeof value !== "object" || Array.isArray(value)) {
          return fail("TOML needs an object at the top level (key = value pairs)");
        }
        const nullPath = findNull(value, "");
        if (nullPath !== null) return fail(`TOML has no null value (at "${nullPath}")`);
        const toml = await import("smol-toml");
        return ok(toml.stringify(value as Record<string, unknown>).replace(/\n+$/, ""));
      }
      case "xml":
        return stringifyXml(value, opts);
      case "csv":
        return stringifyCsv(value);
    }
  } catch (e) {
    return fail(errText(e));
  }
}

export interface Converted {
  ok: boolean;
  output: string;
  /** which side failed: reading the input or writing the output */
  stage?: "parse" | "stringify";
  error?: ConvertError;
}

export async function convert(from: Format, to: Format, text: string, opts: Options = DEFAULT_OPTIONS): Promise<Converted> {
  if (!text.trim()) return { ok: true, output: "" };
  const p = await parse(from, text, opts);
  if (!p.ok) return { ok: false, output: "", stage: "parse", error: p.error };
  const s = await stringify(to, p.value, opts);
  if (!s.ok) return { ok: false, output: "", stage: "stringify", error: s.error };
  return { ok: true, output: s.value };
}
