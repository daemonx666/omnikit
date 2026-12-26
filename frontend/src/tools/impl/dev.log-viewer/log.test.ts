import { describe, it, expect } from "vitest";
import {
  parseLogs,
  filterLogs,
  logStats,
  exportLogs,
  MAX_LOG_BYTES,
  MAX_LOG_LINES,
  MAX_LINE_LENGTH,
  normalizeLevel,
} from "./log";
describe("local log viewer", () => {
  it("parses text levels and timestamps without losing original line numbers", () => {
    const result = parseLogs("2026-12-26T10:00:00Z [INFO] Ready\r\n\r\n[ERROR] Failed\n");
    expect(result.mode).toBe("text");
    expect(result.blankLines).toBe(1);
    expect(result.entries.map((e) => e.line)).toEqual([1, 3]);
    expect(result.entries[0]!.timestamp).toBe("2026-12-26T10:00:00Z");
    expect(result.entries[1]!.level).toBe("error");
  });
  it("detects JSONL, preserves malformed records and normalizes numeric levels", () => {
    const { entries, mode } = parseLogs(
      '\uFEFF{"level":30,"msg":"Ready","time":123}\ninvalid\n{"severity":"warning","message":{"code":42}}',
    );
    expect(mode).toBe("jsonl");
    expect(entries[0]!.level).toBe("info");
    expect(entries[0]!.message).toBe("Ready");
    expect(entries[1]!.invalidJson).toBe(true);
    expect(entries[2]!.level).toBe("warn");
    expect(entries[2]!.message).toBe('{"code":42}');
    expect(logStats(entries).invalid).toBe(1);
  });
  it("supports explicit formats and retains JSON primitives", () => {
    expect(parseLogs("{not-json}", "text").entries[0]!.invalidJson).toBe(false);
    expect(parseLogs('null\n42\n"hello"', "jsonl").entries.every((e) => !e.invalidJson)).toBe(true);
    expect(normalizeLevel(60)).toBe("fatal");
    expect(normalizeLevel("wArNiNg")).toBe("warn");
  });
  it("filters literal strings safely with severity, case and malformed-only options", () => {
    const { entries } = parseLogs("[INFO] a+b\n[ERROR] A+B\n[WARN] other", "text");
    expect(filterLogs(entries, { query: "a+b" })).toHaveLength(2);
    expect(filterLogs(entries, { query: "a+b", caseSensitive: true })).toHaveLength(1);
    expect(filterLogs(entries, { level: "error" })).toHaveLength(1);
    expect(filterLogs(parseLogs("{}\nbad", "jsonl").entries, { invalidOnly: true })).toHaveLength(1);
  });
  it("exports every filtered original row or valid normalized JSONL", () => {
    const { entries } = parseLogs("[INFO] hi\n[ERROR] fail");
    expect(exportLogs(filterLogs(entries, { level: "error" }), "text")).toBe("[ERROR] fail\n");
    expect(JSON.parse(exportLogs(entries, "jsonl").split("\n")[0]!).message).toBe("[INFO] hi");
  });
  it("rejects oversized input, too many lines, binary content and oversized rows", () => {
    expect(() => parseLogs("x".repeat(MAX_LOG_BYTES + 1))).toThrow("size");
    expect(() => parseLogs("x\n".repeat(MAX_LOG_LINES + 1))).toThrow("lines");
    expect(() => parseLogs("\0")).toThrow("binary");
    expect(() => parseLogs("x".repeat(MAX_LINE_LENGTH + 1))).toThrow("lineLength");
    expect(parseLogs("x\n".repeat(MAX_LOG_LINES)).entries).toHaveLength(MAX_LOG_LINES);
  });
});
