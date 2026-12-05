import { beforeAll, describe, expect, it } from "vitest";
import { leapMonthOf, loadLunarLib, lunarToSolar, solarToLunar, type LunarLib } from "./lunar";

let lib: LunarLib;
beforeAll(async () => {
  lib = await loadLunarLib();
});

describe("solar -> lunar", () => {
  it("2024-02-10 is Spring Festival, year of the Dragon", () => {
    const r = solarToLunar(lib, 2024, 2, 10);
    if (!r.ok) throw new Error("fail");
    expect(r.info.lunar).toMatchObject({ year: 2024, month: 1, day: 1, isLeap: false, monthText: "正月", dayText: "初一", yearText: "二〇二四" });
    expect(r.info.ganzhi).toEqual({ year: "甲辰", month: "丙寅", day: "甲辰" });
    expect(r.info.zodiac).toBe("龙");
    expect(r.info.festivals).toContain("春节");
    expect(r.info.solar.weekday).toBe(6);
  });
  it("finds the next solar term", () => {
    const r = solarToLunar(lib, 2024, 2, 10);
    if (!r.ok) throw new Error("fail");
    expect(r.info.nextTerm).toEqual({ name: "雨水", date: "2024-02-19", days: 9 });
    expect(r.info.prevTerm.name).toBe("立春");
    const q = solarToLunar(lib, 2024, 4, 4);
    if (!q.ok) throw new Error("fail");
    expect(q.info.termToday).toBe("清明");
  });
  it("handles New Year's Eve and Mid-Autumn", () => {
    const e = solarToLunar(lib, 2024, 2, 9);
    if (!e.ok) throw new Error("fail");
    expect(e.info.festivals).toContain("除夕");
    expect(e.info.lunar.year).toBe(2023);
    const m = solarToLunar(lib, 2024, 9, 17);
    if (!m.ok) throw new Error("fail");
    expect(m.info.festivals).toContain("中秋节");
  });
  it("marks leap months", () => {
    const r = solarToLunar(lib, 2023, 4, 1);
    if (!r.ok) throw new Error("fail");
    expect(r.info.lunar).toMatchObject({ month: 2, isLeap: true, monthText: "闰二月" });
  });
  it("rejects bad or out-of-range dates", () => {
    expect(solarToLunar(lib, 2023, 2, 29)).toEqual({ ok: false, error: { code: "badSolar" } });
    expect(solarToLunar(lib, 2200, 1, 1)).toEqual({ ok: false, error: { code: "solarRange" } });
  });
});

describe("lunar -> solar", () => {
  it("converts a regular date", () => {
    const r = lunarToSolar(lib, 2024, 1, false, 1);
    if (!r.ok) throw new Error("fail");
    expect(r.info.solar).toMatchObject({ year: 2024, month: 2, day: 10 });
  });
  it("converts a leap-month date", () => {
    const r = lunarToSolar(lib, 2023, 2, true, 10);
    if (!r.ok) throw new Error("fail");
    expect(r.info.solar).toMatchObject({ year: 2023, month: 3, day: 31 });
    expect(r.info.lunar.isLeap).toBe(true);
  });
  it("round trips over many days", () => {
    for (let i = 0; i < 400; i++) {
      const d = new Date(Date.UTC(2023, 0, 1 + i * 3));
      const s = solarToLunar(lib, d.getUTCFullYear(), d.getUTCMonth() + 1, d.getUTCDate());
      if (!s.ok) throw new Error("fail");
      const back = lunarToSolar(lib, s.info.lunar.year, s.info.lunar.month, s.info.lunar.isLeap, s.info.lunar.day);
      if (!back.ok) throw new Error("fail back");
      expect(back.info.solar).toMatchObject({ year: d.getUTCFullYear(), month: d.getUTCMonth() + 1, day: d.getUTCDate() });
    }
  });
  it("errors on a non-existent leap month", () => {
    expect(leapMonthOf(lib, 2024)).toBe(0);
    expect(lunarToSolar(lib, 2024, 2, true, 1)).toEqual({ ok: false, error: { code: "noLeap", year: 2024, month: 2, leap: 0 } });
    expect(lunarToSolar(lib, 2023, 3, true, 1)).toMatchObject({ ok: false, error: { code: "noLeap", leap: 2 } });
  });
  it("errors on a day beyond the month length", () => {
    const r = lunarToSolar(lib, 2023, 2, true, 30);
    expect(r).toMatchObject({ ok: false, error: { code: "badDay", max: 29 } });
    expect(lunarToSolar(lib, 2023, 2, false, 31)).toMatchObject({ ok: false, error: { code: "badDay" } });
    expect(lunarToSolar(lib, 2023, 13, false, 1)).toEqual({ ok: false, error: { code: "badMonth" } });
    expect(lunarToSolar(lib, 1800, 1, false, 1)).toEqual({ ok: false, error: { code: "lunarRange" } });
  });
});
