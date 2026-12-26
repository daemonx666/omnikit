import { jsonShapeWithinBudget, prettyJson } from "../dev.http-client/response";

export const MAX_LOG_BYTES = 10 * 1024 * 1024;
export const MAX_LOG_LINES = 50000;
export const MAX_LINE_LENGTH = 262144;
export const LEVELS = ["fatal", "error", "warn", "info", "debug", "trace", "unknown"] as const;
export type LogLevel = (typeof LEVELS)[number];
export type LogMode = "auto" | "text" | "jsonl";
export interface LogEntry {
  line: number;
  raw: string;
  message: string;
  level: LogLevel;
  timestamp: string;
  invalidJson: boolean;
  structured?: boolean;
  structuredLimited?: boolean;
}
export class LogError extends Error {
  constructor(public code: "size" | "lines" | "binary" | "lineLength") {
    super(code);
  }
}
export function normalizeLevel(value: unknown): LogLevel {
  if (typeof value === "number")
    return (
      ({ 10: "trace", 20: "debug", 30: "info", 40: "warn", 50: "error", 60: "fatal" } as Record<number, LogLevel>)[value] ??
      "unknown"
    );
  const s = String(value ?? "").toLowerCase();
  if (["fatal", "critical", "crit", "emerg", "emergency", "alert"].includes(s)) return "fatal";
  if (["error", "err"].includes(s)) return "error";
  if (["warning", "warn"].includes(s)) return "warn";
  if (["information", "info", "notice"].includes(s)) return "info";
  if (s === "debug" || s === "trace") return s;
  return "unknown";
}
export const MAX_LOG_JSON_DEPTH = 64;
export const MAX_LOG_JSON_TOKENS = 10_000;
export const MAX_LOG_DETAIL_CHARS = 128 * 1024;
const logKeys = new Set([
  "level",
  "severity",
  "log_level",
  "log.level",
  "message",
  "msg",
  "log",
  "timestamp",
  "time",
  "@timestamp",
  "ts",
]);
function skipString(text: string, start: number): number {
  let end = start + 1;
  while (end < text.length && text[end] !== '"') end += text[end] === "\\" ? 2 : 1;
  return end + 1;
}
/** Validated JSON's top-level source fragments; no Number conversion or prototype keys. */
function rawFields(text: string): Map<string, string> {
  const result = new Map<string, string>();
  let i = 0;
  const whitespace = () => {
    while (/\s/u.test(text[i] ?? "") && i < text.length) i++;
  };
  whitespace();
  if (text[i++] !== "{") return result;
  for (;;) {
    whitespace();
    if (i >= text.length || text[i] === "}") return result;
    const keyEnd = skipString(text, i);
    const key = JSON.parse(text.slice(i, keyEnd)) as string;
    i = keyEnd;
    whitespace();
    i++;
    whitespace();
    const start = i;
    let depth = 0;
    while (i < text.length) {
      const char = text[i];
      if (char === '"') {
        i = skipString(text, i);
        continue;
      }
      if (char === "{" || char === "[") depth++;
      else if (char === "}" || char === "]") {
        if (depth === 0) break;
        depth--;
      } else if (char === "," && depth === 0) break;
      i++;
    }
    if (logKeys.has(key)) result.set(key, text.slice(start, i).trim());
    if (text[i] !== ",") return result;
    i++;
  }
}
function firstField(fields: Map<string, string>, keys: string[]): string | undefined {
  for (const key of keys) {
    const value = fields.get(key);
    if (value !== undefined && value !== "null") return value;
  }
  return undefined;
}
function displayRaw(value?: string): string {
  if (value === undefined || value === "null") return "";
  return value.startsWith('"') ? (JSON.parse(value) as string) : value;
}
export function logDetails(entry: LogEntry): { text: string | null; limited: boolean } {
  if (entry.invalidJson || (!entry.structured && !entry.structuredLimited)) return { text: null, limited: false };
  if (entry.structuredLimited) return { text: null, limited: true };
  const text = prettyJson(entry.raw, 2, {
    maxInput: MAX_LINE_LENGTH,
    maxChars: MAX_LOG_DETAIL_CHARS,
    maxDepth: MAX_LOG_JSON_DEPTH,
    maxTokens: MAX_LOG_JSON_TOKENS,
  });
  return { text, limited: text === null };
}
export function parseLogs(
  text: string,
  mode: LogMode = "auto",
): { entries: LogEntry[]; mode: "text" | "jsonl"; blankLines: number } {
  if (text.length > MAX_LOG_BYTES || new TextEncoder().encode(text).byteLength > MAX_LOG_BYTES) throw new LogError("size");
  if (text.includes("\0")) throw new LogError("binary");
  const lines = text.replace(/^\uFEFF/, "").split(/\r\n|\n|\r/, MAX_LOG_LINES + 2);
  if (lines[lines.length - 1] === "") lines.pop();
  if (lines.length > MAX_LOG_LINES) throw new LogError("lines");
  const detected = mode === "auto" ? ((lines.find((s) => s.trim()) ?? "").trim().startsWith("{") ? "jsonl" : "text") : mode;
  const entries: LogEntry[] = [];
  let blankLines = 0;
  lines.forEach((raw, i) => {
    if (raw.length > MAX_LINE_LENGTH) throw new LogError("lineLength");
    if (!raw.trim()) {
      blankLines++;
      return;
    }
    const entry: LogEntry = { line: i + 1, raw, message: raw, level: "unknown", timestamp: "", invalidJson: false };
    if (detected === "jsonl") {
      try {
        if (!jsonShapeWithinBudget(raw, MAX_LOG_JSON_DEPTH, MAX_LOG_JSON_TOKENS)) {
          entry.structuredLimited = true;
        } else {
          JSON.parse(raw); // Validate syntax only; never read Number values from this tree.
          entry.structured = true;
          const fields = rawFields(raw);
          const level = firstField(fields, ["level", "severity", "log_level", "log.level"]);
          entry.level = normalizeLevel(level !== undefined && !level.startsWith('"') ? Number(level) : displayRaw(level));
          const message = firstField(fields, ["message", "msg", "log"]);
          entry.message = message === undefined ? raw : displayRaw(message);
          entry.timestamp = displayRaw(firstField(fields, ["timestamp", "time", "@timestamp", "ts"]));
        }
      } catch {
        entry.invalidJson = true;
      }
    } else {
      const match = raw.match(/\b(FATAL|CRITICAL|ERROR|ERR|WARN(?:ING)?|INFO|NOTICE|DEBUG|TRACE)\b/i);
      entry.level = normalizeLevel(match?.[1]);
      entry.timestamp = raw.match(/^\s*\[?(\d{4}-\d\d-\d\d[T ]\d\d:\d\d:\d\d(?:[.,]\d+)?(?:Z|[+-]\d\d:?\d\d)?)/)?.[1] ?? "";
    }
    entries.push(entry);
  });
  return { entries, mode: detected, blankLines };
}
export function logStats(entries: LogEntry[]) {
  const levels = Object.fromEntries(LEVELS.map((l) => [l, 0])) as Record<LogLevel, number>;
  let invalid = 0;
  let limited = 0;
  for (const entry of entries) {
    levels[entry.level]++;
    if (entry.invalidJson) invalid++;
    if (entry.structuredLimited) limited++;
  }
  return { levels, invalid, limited, total: entries.length };
}
export interface LogFilter {
  query?: string;
  level?: LogLevel | "" | "errors";
  caseSensitive?: boolean;
  invalidOnly?: boolean;
}
export function filterLogs(entries: LogEntry[], options: LogFilter): LogEntry[] {
  const query = options.caseSensitive ? (options.query ?? "") : (options.query ?? "").toLocaleLowerCase();
  return entries.filter(
    (e) =>
      (!options.level ||
        (options.level === "errors" ? e.level === "error" || e.level === "fatal" : e.level === options.level)) &&
      (!options.invalidOnly || e.invalidJson) &&
      (!query || (options.caseSensitive ? e.raw : e.raw.toLocaleLowerCase()).includes(query)),
  );
}
export function exportLogs(entries: LogEntry[], format: "text" | "jsonl"): string {
  return (
    entries
      .map((e) =>
        format === "text"
          ? e.raw
          : JSON.stringify({ line: e.line, level: e.level, timestamp: e.timestamp, message: e.message, raw: e.raw }),
      )
      .join("\n") + (entries.length ? "\n" : "")
  );
}

/** Export the provided live filter snapshot, independent of the debounced preview. */
export function exportLogSelection(
  entries: LogEntry[],
  filter: LogFilter,
  format: "text" | "jsonl",
): { text: string; count: number } {
  const selected = filterLogs(entries, filter);
  return { text: exportLogs(selected, format), count: selected.length };
}
