import Papa from "papaparse";

export const MAX_INPUT_BYTES = 2 * 1024 * 1024;
export const MAX_OUTPUT_BYTES = 4 * 1024 * 1024;
export const MAX_ITEMS = 100_000;
export type SplitMode = "lines" | "comma" | "semicolon" | "tab" | "whitespace" | "custom";
export type OutputMode = "lines" | "join" | "json" | "sql";
export type SortMode = "keep" | "asc" | "desc";
export interface BatchOptions {
  split: SplitMode;
  inputDelimiter: string;
  trim: boolean;
  removeBlank: boolean;
  deduplicate: boolean;
  ignoreCase: boolean;
  sort: SortMode;
  prefix: string;
  suffix: string;
  numbered: boolean;
  numberStart: number;
  numberWidth: number;
  numberSeparator: string;
  format: OutputMode;
  outputDelimiter: string;
}
export const DEFAULT_OPTIONS: BatchOptions = {
  split: "lines",
  inputDelimiter: "|",
  trim: true,
  removeBlank: true,
  deduplicate: true,
  ignoreCase: false,
  sort: "keep",
  prefix: "",
  suffix: "",
  numbered: false,
  numberStart: 1,
  numberWidth: 0,
  numberSeparator: ". ",
  format: "lines",
  outputDelimiter: ", ",
};
export type BatchCode =
  | "inputLimit"
  | "itemLimit"
  | "outputLimit"
  | "invalidDelimited"
  | "invalidDelimiter"
  | "invalidOptions"
  | "emptySql"
  | "invalidUtf8"
  | "binary";
export class BatchError extends Error {
  constructor(public readonly code: BatchCode) {
    super(code);
    this.name = "BatchError";
  }
}
export interface BatchResult {
  output: string;
  inputCount: number;
  outputCount: number;
  blankRemoved: number;
  duplicatesRemoved: number;
  trimmed: number;
  outputBytes: number;
}
export type Preset = "clean" | "sort" | "columns" | "json" | "sql" | "number";
export const PRESETS: readonly Preset[] = ["clean", "sort", "columns", "json", "sql", "number"];
export function presetOptions(preset: Preset): BatchOptions {
  return {
    ...DEFAULT_OPTIONS,
    ...(preset === "sort"
      ? { sort: "asc" as const }
      : preset === "columns"
        ? { split: "comma" as const }
        : preset === "json" || preset === "sql"
          ? { format: preset }
          : preset === "number"
            ? { numbered: true }
            : {}),
  };
}
/** Counts UTF-8 bytes without allocating a temporary buffer for every item. */
export function utf8Length(text: string): number {
  let bytes = 0;
  for (let i = 0; i < text.length; i++) {
    const c = text.charCodeAt(i);
    if (c < 0x80) bytes++;
    else if (c < 0x800) bytes += 2;
    else if (
      c >= 0xd800 &&
      c <= 0xdbff &&
      i + 1 < text.length &&
      text.charCodeAt(i + 1) >= 0xdc00 &&
      text.charCodeAt(i + 1) <= 0xdfff
    ) {
      bytes += 4;
      i++;
    } else bytes += 3;
  }
  return bytes;
}
export function validateInput(text: string): void {
  if (text.length > MAX_INPUT_BYTES || utf8Length(text) > MAX_INPUT_BYTES) throw new BatchError("inputLimit");
  if (text.includes("\0")) throw new BatchError("binary");
}
export function decodeFile(bytes: Uint8Array): string {
  if (bytes.byteLength > MAX_INPUT_BYTES) throw new BatchError("inputLimit");
  let text: string;
  try {
    text = new TextDecoder("utf-8", { fatal: true }).decode(bytes);
  } catch {
    throw new BatchError("invalidUtf8");
  }
  validateInput(text);
  return text;
}
export function delimiterText(value: string): string {
  return value.replace(/\\([\\nrt])/g, (_, char: string) =>
    char === "n" ? "\n" : char === "r" ? "\r" : char === "t" ? "\t" : "\\",
  );
}
function validateOptions(o: BatchOptions): void {
  if (
    !["lines", "comma", "semicolon", "tab", "whitespace", "custom"].includes(o.split) ||
    !["lines", "join", "json", "sql"].includes(o.format) ||
    !["keep", "asc", "desc"].includes(o.sort)
  )
    throw new BatchError("invalidOptions");
  const texts = [o.prefix, o.suffix];
  if (o.format === "join") texts.push(o.outputDelimiter);
  if (o.split === "custom") texts.push(o.inputDelimiter);
  if (o.numbered) texts.push(o.numberSeparator);
  for (const value of texts) {
    if (typeof value !== "string" || value.length > 1024 || value.includes("\0")) throw new BatchError("invalidOptions");
  }
  if (
    o.numbered &&
    (!Number.isSafeInteger(o.numberStart) ||
      o.numberStart < 0 ||
      o.numberStart > Number.MAX_SAFE_INTEGER - MAX_ITEMS ||
      !Number.isInteger(o.numberWidth) ||
      o.numberWidth < 0 ||
      o.numberWidth > 16)
  )
    throw new BatchError("invalidOptions");
}
function splitInput(text: string, o: BatchOptions): string[] {
  const source = text.replace(/^\uFEFF/, "");
  if (!source) return [];
  if (o.split === "lines") {
    const values: string[] = [];
    let start = 0;
    for (let i = 0; i < source.length; i++) {
      const code = source.charCodeAt(i);
      if (code !== 10 && code !== 13 && code !== 0x2028 && code !== 0x2029) continue;
      values.push(source.slice(start, i));
      if (values.length > MAX_ITEMS) throw new BatchError("itemLimit");
      if (code === 13 && source[i + 1] === "\n") i++;
      start = i + 1;
    }
    if (start < source.length) values.push(source.slice(start));
    if (values.length > MAX_ITEMS) throw new BatchError("itemLimit");
    return values;
  }
  if (o.split === "whitespace") {
    const values: string[] = [];
    const tokens = /\S+/gu;
    let token: RegExpExecArray | null;
    while ((token = tokens.exec(source))) {
      if (values.length >= MAX_ITEMS) throw new BatchError("itemLimit");
      values.push(token[0]);
    }
    return values;
  }
  const separator =
    o.split === "custom"
      ? delimiterText(o.inputDelimiter)
      : o.split === "comma"
        ? ","
        : o.split === "semicolon"
          ? ";"
          : "\t";
  if (!separator || separator.length > 32 || /["\r\n]/u.test(separator)) throw new BatchError("invalidDelimiter");
  const values: string[] = [];
  let lastEmpty = false;
  let bad = false;
  let overflow = false;
  Papa.parse<string[]>(source, {
    delimiter: separator,
    dynamicTyping: false,
    skipEmptyLines: false,
    step(result, parser) {
      if (result.errors.length) {
        bad = true;
        parser.abort();
        return;
      }
      if (values.length + result.data.length > MAX_ITEMS + 1) {
        overflow = true;
        parser.abort();
        return;
      }
      for (const value of result.data) values.push(value);
      lastEmpty = result.data.length === 1 && result.data[0] === "";
    },
  });
  if (bad) throw new BatchError("invalidDelimited");
  if (overflow) throw new BatchError("itemLimit");
  if (lastEmpty && /[\r\n]$/u.test(source)) values.pop();
  if (values.length > MAX_ITEMS) throw new BatchError("itemLimit");
  return values;
}

export function processBatch(source: string, options: BatchOptions = DEFAULT_OPTIONS): BatchResult {
  validateInput(source);
  validateOptions(options);
  const raw = splitInput(source, options);
  const values: { value: string; order: number }[] = [];
  const seen = new Set<string>();
  let blankRemoved = 0;
  let duplicatesRemoved = 0;
  let trimmed = 0;
  for (const original of raw) {
    const value = options.trim ? original.trim() : original;
    if (value !== original) trimmed++;
    if (options.removeBlank && !value.trim()) {
      blankRemoved++;
      continue;
    }
    const key = options.ignoreCase ? value.toLowerCase() : value;
    if (options.deduplicate && seen.has(key)) {
      duplicatesRemoved++;
      continue;
    }
    if (options.deduplicate) seen.add(key);
    values.push({ value, order: values.length });
  }
  if (options.sort !== "keep") {
    const collator = new Intl.Collator("en", { numeric: true, sensitivity: options.ignoreCase ? "accent" : "variant" });
    const direction = options.sort === "desc" ? -1 : 1;
    values.sort((a, b) => direction * collator.compare(a.value, b.value) || a.order - b.order);
  }
  if (options.format === "sql" && !values.length) throw new BatchError("emptySql");
  const chunks: string[] = [];
  let outputBytes = 0;
  function write(value: string) {
    outputBytes += utf8Length(value);
    if (outputBytes > MAX_OUTPUT_BYTES) throw new BatchError("outputLimit");
    chunks.push(value);
  }
  const separator =
    options.format === "lines" ? "\n" : options.format === "join" ? delimiterText(options.outputDelimiter) : ", ";
  if (options.format === "json") write("[");
  else if (options.format === "sql") write("IN (");
  values.forEach((item, index) => {
    if (index) write(separator);
    const number = options.numbered
      ? String(options.numberStart + index).padStart(options.numberWidth, "0") + options.numberSeparator
      : "";
    const value = number + options.prefix + item.value + options.suffix;
    write(
      options.format === "json"
        ? JSON.stringify(value)
        : options.format === "sql"
          ? "'" + value.replace(/'/g, "''") + "'"
          : value,
    );
  });
  if (options.format === "json") write("]");
  else if (options.format === "sql") write(")");
  return {
    output: chunks.join(""),
    inputCount: raw.length,
    outputCount: values.length,
    blankRemoved,
    duplicatesRemoved,
    trimmed,
    outputBytes,
  };
}
