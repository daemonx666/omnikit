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
  parsed?: unknown;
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
function display(value: unknown): string {
  return typeof value === "string" ? value : value == null ? "" : JSON.stringify(value);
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
        const parsed: unknown = JSON.parse(raw);
        entry.parsed = parsed;
        if (parsed && typeof parsed === "object" && !Array.isArray(parsed)) {
          const obj = parsed as Record<string, unknown>;
          entry.level = normalizeLevel(obj.level ?? obj.severity ?? obj.log_level ?? obj["log.level"]);
          entry.message = display(obj.message ?? obj.msg ?? obj.log ?? raw);
          entry.timestamp = display(obj.timestamp ?? obj.time ?? obj["@timestamp"] ?? obj.ts);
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
  for (const entry of entries) {
    levels[entry.level]++;
    if (entry.invalidJson) invalid++;
  }
  return { levels, invalid, total: entries.length };
}
export function filterLogs(
  entries: LogEntry[],
  options: { query?: string; level?: LogLevel | ""; caseSensitive?: boolean; invalidOnly?: boolean },
): LogEntry[] {
  const query = options.caseSensitive ? (options.query ?? "") : (options.query ?? "").toLocaleLowerCase();
  return entries.filter(
    (e) =>
      (!options.level || e.level === options.level) &&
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
