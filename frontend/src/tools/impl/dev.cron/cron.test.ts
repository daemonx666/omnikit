import { describe, expect, it } from "vitest";
import { parseCron, parseStartDate, nextRuns } from "./cron";
const next = (s: string, after: string, tz = "UTC", count = 3) =>
  nextRuns(parseCron(s), tz, new Date(after), count).map((d) => d.toISOString());
describe("Unix cron", () => {
  it("parses lists, ranges, steps, names, Sunday aliases and macros", () => {
    expect(parseCron("*/15 9-17 * JAN,MAR MON-FRI").fields[0]!.values).toEqual([0, 15, 30, 45]);
    expect(parseCron("0 0 * * 0,7").fields[4]!.values).toEqual([0]);
    expect(parseCron("@daily").expression).toBe("0 0 * * *");
    expect(parseCron("5/20 * * * *").fields[0]!.values).toEqual([5, 25, 45]);
  });
  it("rejects Quartz fields, invalid ranges and malformed steps", () => {
    for (const s of [
      "0 0 0 * * *",
      "60 * * * *",
      "*/0 * * * *",
      "* 20-2 * * *",
      "* * ? * MON",
      "* * * * 8",
      "1,,2 * * * *",
      "*/ * * * *",
      "1-2-3 * * * *",
    ])
      expect(() => parseCron(s)).toThrow();
  });
  it("uses strict future times and Unix day OR semantics", () => {
    expect(next("0 0 * * *", "2026-01-01T00:00:00Z", "UTC", 1)).toEqual(["2026-01-02T00:00:00.000Z"]);
    expect(next("0 0 13 * MON", "2026-01-11T00:00:00Z")).toEqual([
      "2026-01-12T00:00:00.000Z",
      "2026-01-13T00:00:00.000Z",
      "2026-01-19T00:00:00.000Z",
    ]);
  });
  it("handles leap days and impossible calendar dates within a finite horizon", () => {
    expect(next("0 0 29 2 *", "2026-01-01T00:00:00Z", "UTC", 1)).toEqual(["2028-02-29T00:00:00.000Z"]);
    expect(next("0 0 30 2 *", "2026-01-01T00:00:00Z")).toEqual([]);
  });
  it("skips DST gaps and preserves both overlap occurrences in timestamp order", () => {
    expect(next("30 2 * * *", "2026-03-08T00:00:00Z", "America/New_York", 1)).toEqual(["2026-03-09T06:30:00.000Z"]);
    expect(next("0,1 1 * * *", "2026-11-01T00:00:00Z", "America/New_York", 4)).toEqual([
      "2026-11-01T05:00:00.000Z",
      "2026-11-01T05:01:00.000Z",
      "2026-11-01T06:00:00.000Z",
      "2026-11-01T06:01:00.000Z",
    ]);
  });
  it("validates calendar input without Date normalization", () => {
    expect(() => parseStartDate("2026-02-30T00:00:00Z")).toThrow("date");
    expect(() => parseStartDate("2026-01-01T00:00:00")).toThrow("date");
    expect(() => parseStartDate("2026-01-01T24:00:00Z")).toThrow("date");
    expect(parseStartDate("2028-02-29T09:00:00+08:00").toISOString()).toBe("2028-02-29T01:00:00.000Z");
  });
  it("keeps a stepped wildcard day intersected with weekday (Vixie semantics)", () => {
    expect(next("0 0 */2 * MON", "2026-01-01T00:00:00Z", "UTC", 2)).toEqual([
      "2026-01-05T00:00:00.000Z",
      "2026-01-19T00:00:00.000Z",
    ]);
  });
  it("validates timezone and preview limits", () => {
    expect(() => next("* * * * *", "2026-01-01T00:00:00Z", "No/Such")).toThrow("timezone");
    expect(() => nextRuns(parseCron("* * * * *"), "UTC", new Date("invalid"))).toThrow("date");
    expect(() => nextRuns(parseCron("* * * * *"), "UTC", new Date("2026-01-01"), 51)).toThrow("date");
  });
});
