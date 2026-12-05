import { describe, expect, it } from "vitest";
import {
  detectUnit,
  formatInZone,
  listTimeZones,
  offsetLabel,
  parseLocalDateTime,
  parseTimestamp,
  relativeTime,
  toIso8601,
  toRfc2822,
  tzOffsetMinutes,
  zonedToMs,
} from "./timestamp";

describe("timestamp", () => {
  it("detects units", () => {
    expect(detectUnit(1700000000)).toBe("s");
    expect(detectUnit(1700000000123)).toBe("ms");
    expect(detectUnit(1700000000123456)).toBe("us");
    expect(detectUnit(1700000000123456789)).toBe("ns");
    expect(detectUnit(0)).toBe("s");
    expect(detectUnit(-1700000000)).toBe("s");
  });
  it("parses timestamps", () => {
    expect(parseTimestamp("1700000000")?.ms).toBe(1700000000000);
    expect(parseTimestamp("1700000000123")?.ms).toBe(1700000000123);
    expect(parseTimestamp("1,700,000,000")?.unit).toBe("s");
    expect(parseTimestamp("1700000000", "ms")?.ms).toBe(1700000000);
    expect(parseTimestamp("1700000000.5")?.ms).toBe(1700000000500);
    expect(parseTimestamp("abc")).toBeNull();
    expect(parseTimestamp("")).toBeNull();
    expect(parseTimestamp("99999999999999999999999", "s")).toBeNull();
  });
  it("formats in zones", () => {
    const ms = 1700000000000;
    expect(formatInZone(ms, "UTC")).toBe("2023-11-14 22:13:20.000");
    expect(formatInZone(ms, "Asia/Shanghai", false)).toBe("2023-11-15 06:13:20");
    expect(toIso8601(ms, "UTC")).toBe("2023-11-14T22:13:20.000Z");
    expect(toIso8601(ms, "Asia/Shanghai")).toBe("2023-11-15T06:13:20.000+08:00");
    expect(toRfc2822(ms, "Asia/Shanghai")).toBe("Wed, 15 Nov 2023 06:13:20 +0800");
    expect(toRfc2822(ms, "UTC")).toBe("Tue, 14 Nov 2023 22:13:20 +0000");
  });
  it("handles DST offsets", () => {
    expect(tzOffsetMinutes(Date.UTC(2024, 0, 15), "America/New_York")).toBe(-300);
    expect(tzOffsetMinutes(Date.UTC(2024, 6, 15), "America/New_York")).toBe(-240);
    expect(tzOffsetMinutes(Date.UTC(2024, 0, 15), "Asia/Kolkata")).toBe(330);
    expect(offsetLabel(330)).toBe("UTC+5:30");
    expect(offsetLabel(-300)).toBe("UTC-5");
    expect(offsetLabel(0)).toBe("UTC");
  });
  it("converts wall time to instant", () => {
    expect(zonedToMs(2024, 7, 1, 12, 0, 0, "America/New_York")).toBe(Date.UTC(2024, 6, 1, 16));
    expect(zonedToMs(2024, 1, 1, 12, 0, 0, "America/New_York")).toBe(Date.UTC(2024, 0, 1, 17));
    expect(zonedToMs(2023, 11, 15, 6, 13, 20, "Asia/Shanghai")).toBe(1700000000000);
    // Round trip around a DST change
    const ms = zonedToMs(2024, 3, 10, 3, 30, 0, "America/New_York");
    expect(formatInZone(ms, "America/New_York", false)).toBe("2024-03-10 03:30:00");
  });
  it("parses date-time text", () => {
    expect(parseLocalDateTime("2024-02-29T10:20:30")).toMatchObject({ y: 2024, mo: 2, d: 29, h: 10, mi: 20, s: 30 });
    expect(parseLocalDateTime("2023-02-29 10:20")).toBeNull();
    expect(parseLocalDateTime("2024-13-01")).toBeNull();
    expect(parseLocalDateTime("2024-01-01 10:20:30.5")?.ms).toBe(500);
  });
  it("formats relative time in both languages", () => {
    const now = Date.UTC(2024, 5, 10, 12);
    expect(relativeTime(now - 3 * 86400000, now, "en")).toBe("3 days ago");
    expect(relativeTime(now - 3 * 86400000, now, "zh-CN")).toBe("3天前");
    expect(relativeTime(now + 2 * 3600000, now, "en")).toBe("in 2 hours");
    expect(relativeTime(now, now, "en")).toBe("now");
  });
  it("lists zones", () => {
    const z = listTimeZones();
    expect(z).toContain("Asia/Shanghai");
    expect(z).toContain("UTC");
  });
});
