import { describe, expect, it } from "vitest";
import { addDays, addWorkdays, countWorkdays, coverage, diffDays, isWork, outsideCoverage, parseYmd, specialOf, weekdayOf } from "./workday";

describe("coverage", () => {
  it("reports the bundled range", () => {
    const c = coverage();
    expect(c.from).toBe(2004);
    expect(c.to).toBeGreaterThanOrEqual(2026);
    expect(outsideCoverage("2003-05-01", c)).toBe(true);
    expect(outsideCoverage("2004-05-01", c)).toBe(false);
    expect(outsideCoverage("2024-05-01", c)).toBe(false);
    expect(outsideCoverage("2099-05-01", c)).toBe(true);
  });
});

describe("date helpers", () => {
  it("adds and diffs days across months and leap years", () => {
    expect(addDays("2024-02-28", 2)).toBe("2024-03-01");
    expect(addDays("2023-02-28", 1)).toBe("2023-03-01");
    expect(addDays("2024-01-01", -1)).toBe("2023-12-31");
    expect(diffDays("2024-01-01", "2024-12-31")).toBe(365);
    expect(weekdayOf("2024-10-01")).toBe(2);
    expect(parseYmd("2023-02-29")).toBeNull();
  });
});

describe("official calendar", () => {
  it("knows holidays and 调休 make-up days (2024)", () => {
    expect(isWork("2024-10-01")).toBe(false); // National Day
    expect(isWork("2024-09-29")).toBe(true); // Sunday make-up day
    expect(isWork("2024-10-12")).toBe(true); // Saturday make-up day
    expect(isWork("2024-10-08")).toBe(true); // first Tuesday after the break
    expect(isWork("2024-06-08")).toBe(false); // ordinary Saturday
    expect(specialOf("2024-10-01")).toMatchObject({ work: false, zh: "国庆节", en: "National Day" });
    expect(specialOf("2024-09-29")).toMatchObject({ work: true });
    expect(specialOf("2024-06-08")).toBeNull();
  });
});

describe("countWorkdays", () => {
  it("counts a normal week and inclusive/exclusive ends", () => {
    const both = countWorkdays("2024-06-03", "2024-06-09", { includeStart: true, includeEnd: true });
    expect(both.ok && both.stats.workdays).toBe(5);
    expect(both.ok && both.stats.days).toBe(7);
    expect(both.ok && both.stats.restDays).toBe(2);
    const noStart = countWorkdays("2024-06-03", "2024-06-07", { includeStart: false, includeEnd: true });
    expect(noStart.ok && noStart.stats.workdays).toBe(4);
    const noEnd = countWorkdays("2024-06-03", "2024-06-07", { includeStart: true, includeEnd: false });
    expect(noEnd.ok && noEnd.stats.workdays).toBe(4);
    const neither = countWorkdays("2024-06-03", "2024-06-07", { includeStart: false, includeEnd: false });
    expect(neither.ok && neither.stats.workdays).toBe(3);
  });
  it("handles National Day 2024 with make-up days", () => {
    const r = countWorkdays("2024-09-23", "2024-10-13", { includeStart: true, includeEnd: true });
    if (!r.ok) throw new Error("fail");
    // Sep 23-27 (5) + Sep 29 make-up (1) + Sep 30 (1) + Oct 8-11 (4) + Oct 12 make-up (1) = 12
    expect(r.stats.workdays).toBe(12);
    expect(r.stats.makeupDays).toBe(2);
    expect(r.stats.weekdayHolidays).toBe(5); // Oct 1-4 and 7
    const holidays = r.stats.specials.filter((s) => !s.work).map((s) => s.date);
    expect(holidays).toContain("2024-10-01");
    expect(holidays).toContain("2024-10-07");
    expect(r.stats.specials.filter((s) => s.work).map((s) => s.date)).toEqual(["2024-09-29", "2024-10-12"]);
  });
  it("counts the full year 2024 as 251 working days", () => {
    // 262 weekdays - 19 weekday holidays + 8 make-up weekend days
    const r = countWorkdays("2024-01-01", "2024-12-31", { includeStart: true, includeEnd: true });
    expect(r.ok && r.stats.workdays).toBe(251);
  });
  it("swaps reversed ranges", () => {
    const r = countWorkdays("2024-06-09", "2024-06-03", { includeStart: true, includeEnd: true });
    expect(r.ok && r.stats.swapped).toBe(true);
    expect(r.ok && r.stats.workdays).toBe(5);
  });
  it("same day and invalid input", () => {
    const r = countWorkdays("2024-06-03", "2024-06-03", { includeStart: true, includeEnd: true });
    expect(r.ok && r.stats.workdays).toBe(1);
    const e = countWorkdays("2024-06-03", "2024-06-03", { includeStart: false, includeEnd: false });
    expect(e.ok && e.stats.days).toBe(0);
    expect(countWorkdays("x", "2024-06-03", { includeStart: true, includeEnd: true })).toEqual({ ok: false, error: "invalid" });
    expect(countWorkdays("1000-01-01", "2024-06-03", { includeStart: true, includeEnd: true })).toEqual({ ok: false, error: "tooLong" });
  });
});

describe("addWorkdays", () => {
  it("skips weekends", () => {
    const r = addWorkdays("2024-06-07", 1); // Friday; Mon 10 June is Dragon Boat Festival
    expect(r.ok && r.date).toBe("2024-06-11");
    expect(addWorkdays("2024-05-31", 1)).toMatchObject({ ok: true, date: "2024-06-03" });
    expect(addWorkdays("2024-06-07", 5)).toMatchObject({ ok: true, date: "2024-06-17" });
    expect(addWorkdays("2024-06-10", -1)).toMatchObject({ ok: true, date: "2024-06-07" });
    expect(addWorkdays("2024-06-10", 0)).toMatchObject({ ok: true, date: "2024-06-10" });
  });
  it("skips holidays and lands on make-up days", () => {
    const r = addWorkdays("2024-09-30", 1);
    expect(r).toMatchObject({ ok: true, date: "2024-10-08" });
    expect(r.ok && r.skipped.some((s) => s.date === "2024-10-01")).toBe(true);
    expect(addWorkdays("2024-09-27", 1)).toMatchObject({ ok: true, date: "2024-09-29" }); // Sunday make-up day
    expect(addWorkdays("2024-10-08", -1)).toMatchObject({ ok: true, date: "2024-09-30" });
  });
  it("is consistent with counting", () => {
    const r = addWorkdays("2024-01-01", 100);
    if (!r.ok) throw new Error("fail");
    const c = countWorkdays("2024-01-01", r.date, { includeStart: false, includeEnd: true });
    expect(c.ok && c.stats.workdays).toBe(100);
  });
  it("rejects bad input", () => {
    expect(addWorkdays("nope", 3)).toEqual({ ok: false, error: "invalid" });
    expect(addWorkdays("2024-01-01", 1.5)).toEqual({ ok: false, error: "invalid" });
    expect(addWorkdays("2024-01-01", 1e6)).toEqual({ ok: false, error: "tooLong" });
  });
});
