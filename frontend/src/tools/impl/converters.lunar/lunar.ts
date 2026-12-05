/** Gregorian <-> Chinese lunar calendar on top of lunar-javascript (loaded lazily). */

// The library ships no types.
/* eslint-disable @typescript-eslint/no-explicit-any */
export interface LunarLib {
  Solar: any;
  Lunar: any;
  LunarYear: any;
  LunarMonth: any;
}

export async function loadLunarLib(): Promise<LunarLib> {
  const m: any = await import("lunar-javascript");
  return m.default?.Solar ? m.default : m;
}

export const MIN_YEAR = 1900;
export const MAX_YEAR = 2100;

export interface DayInfo {
  solar: { year: number; month: number; day: number; weekday: number };
  lunar: {
    year: number;
    month: number; // 1..12
    day: number;
    isLeap: boolean;
    yearText: string; // 二〇二四
    monthText: string; // 正月 / 闰二月
    dayText: string; // 初一
  };
  ganzhi: { year: string; month: string; day: string };
  zodiac: string;
  /** Solar term that starts on this very day, if any. */
  termToday: string;
  nextTerm: { name: string; date: string; days: number };
  prevTerm: { name: string; date: string };
  /** Traditional (lunar) festivals on this day. */
  festivals: string[];
  /** Gregorian public festivals on this day. */
  solarFestivals: string[];
}

export type LunarError =
  | { code: "solarRange" }
  | { code: "lunarRange" }
  | { code: "badSolar" }
  | { code: "badMonth" }
  | { code: "noLeap"; year: number; month: number; leap: number }
  | { code: "badDay"; max: number };

export type LunarResult = { ok: true; info: DayInfo } | { ok: false; error: LunarError };

const pad = (n: number) => String(n).padStart(2, "0");
const ymd = (y: number, m: number, d: number) => `${y}-${pad(m)}-${pad(d)}`;

function describe(lib: LunarLib, solar: any): DayInfo {
  const l = solar.getLunar();
  const month: number = l.getMonth();
  const isLeap = month < 0;
  const next = l.getNextJieQi(true);
  const prev = l.getPrevJieQi(true);
  const ns = next.getSolar();
  const ps = prev.getSolar();
  const days = Math.round(
    (Date.UTC(ns.getYear(), ns.getMonth() - 1, ns.getDay()) - Date.UTC(solar.getYear(), solar.getMonth() - 1, solar.getDay())) / 86400000,
  );
  return {
    solar: { year: solar.getYear(), month: solar.getMonth(), day: solar.getDay(), weekday: solar.getWeek() },
    lunar: {
      year: l.getYear(),
      month: Math.abs(month),
      day: l.getDay(),
      isLeap,
      yearText: l.getYearInChinese(),
      monthText: `${l.getMonthInChinese()}月`,
      dayText: l.getDayInChinese(),
    },
    ganzhi: { year: l.getYearInGanZhi(), month: l.getMonthInGanZhi(), day: l.getDayInGanZhi() },
    zodiac: l.getYearShengXiao(),
    termToday: l.getJieQi() || "",
    nextTerm: { name: next.getName(), date: ymd(ns.getYear(), ns.getMonth(), ns.getDay()), days },
    prevTerm: { name: prev.getName(), date: ymd(ps.getYear(), ps.getMonth(), ps.getDay()) },
    festivals: [...l.getFestivals(), ...l.getOtherFestivals()],
    solarFestivals: solar.getFestivals(),
  };
}

function validSolar(y: number, m: number, d: number): boolean {
  if (![y, m, d].every(Number.isInteger) || m < 1 || m > 12 || d < 1) return false;
  return d <= new Date(Date.UTC(y, m, 0)).getUTCDate();
}

export function solarToLunar(lib: LunarLib, y: number, m: number, d: number): LunarResult {
  if (!validSolar(y, m, d)) return { ok: false, error: { code: "badSolar" } };
  if (y < MIN_YEAR || y > MAX_YEAR) return { ok: false, error: { code: "solarRange" } };
  return { ok: true, info: describe(lib, lib.Solar.fromYmd(y, m, d)) };
}

/** Leap month of a lunar year (0 if none). */
export function leapMonthOf(lib: LunarLib, year: number): number {
  return lib.LunarYear.fromYear(year).getLeapMonth();
}

export function lunarToSolar(lib: LunarLib, y: number, m: number, isLeap: boolean, d: number): LunarResult {
  if (![y, m, d].every(Number.isInteger) || d < 1) return { ok: false, error: { code: "badDay", max: 30 } };
  if (y < MIN_YEAR || y > MAX_YEAR) return { ok: false, error: { code: "lunarRange" } };
  if (m < 1 || m > 12) return { ok: false, error: { code: "badMonth" } };
  const leap = leapMonthOf(lib, y);
  if (isLeap && leap !== m) return { ok: false, error: { code: "noLeap", year: y, month: m, leap } };
  const signed = isLeap ? -m : m;
  const max: number = lib.LunarMonth.fromYm(y, signed).getDayCount();
  if (d > max) return { ok: false, error: { code: "badDay", max } };
  const solar = lib.Lunar.fromYmd(y, signed, d).getSolar();
  if (solar.getYear() > MAX_YEAR) return { ok: false, error: { code: "lunarRange" } };
  return { ok: true, info: describe(lib, solar) };
}

export const ZODIAC_EN: Record<string, string> = {
  鼠: "Rat", 牛: "Ox", 虎: "Tiger", 兔: "Rabbit", 龙: "Dragon", 蛇: "Snake",
  马: "Horse", 羊: "Goat", 猴: "Monkey", 鸡: "Rooster", 狗: "Dog", 猪: "Pig",
};

export const TERM_EN: Record<string, string> = {
  立春: "Start of Spring", 雨水: "Rain Water", 惊蛰: "Awakening of Insects", 春分: "Spring Equinox",
  清明: "Pure Brightness", 谷雨: "Grain Rain", 立夏: "Start of Summer", 小满: "Grain Buds",
  芒种: "Grain in Ear", 夏至: "Summer Solstice", 小暑: "Minor Heat", 大暑: "Major Heat",
  立秋: "Start of Autumn", 处暑: "End of Heat", 白露: "White Dew", 秋分: "Autumn Equinox",
  寒露: "Cold Dew", 霜降: "Frost Descent", 立冬: "Start of Winter", 小雪: "Minor Snow",
  大雪: "Major Snow", 冬至: "Winter Solstice", 小寒: "Minor Cold", 大寒: "Major Cold",
};

export const FESTIVAL_EN: Record<string, string> = {
  春节: "Spring Festival", 除夕: "Lunar New Year's Eve", 元宵节: "Lantern Festival", 龙抬头: "Dragon Head Raising Day",
  端午节: "Dragon Boat Festival", 七夕节: "Qixi Festival", 中元节: "Ghost Festival", 中秋节: "Mid-Autumn Festival",
  重阳节: "Double Ninth Festival", 腊八节: "Laba Festival", 下元节: "Xiayuan Festival", 上元节: "Shangyuan Festival",
  寒食节: "Cold Food Festival", 小年: "Little New Year", 北方小年: "Little New Year (north)", 南方小年: "Little New Year (south)",
  元旦节: "New Year's Day", 元旦: "New Year's Day", 劳动节: "Labour Day", 国庆节: "National Day", 妇女节: "Women's Day",
  青年节: "Youth Day", 儿童节: "Children's Day", 教师节: "Teachers' Day", 植树节: "Arbor Day", 情人节: "Valentine's Day",
  圣诞节: "Christmas", 建军节: "Army Day", 中和节: "Zhonghe Festival", 清明: "Qingming Festival",
};

export function tr(map: Record<string, string>, key: string, zh: boolean): string {
  if (zh) return key;
  return map[key] ? `${map[key]} (${key})` : key;
}
