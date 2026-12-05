/** Chinese working days via chinese-days (official holidays and 调休 make-up workdays are bundled). */
import { getDayDetail, isWorkday } from "chinese-days";
import data from "chinese-days/dist/chinese-days.json";

export interface Coverage {
  /** First year with complete holiday data. */
  from: number;
  /** Last year with holiday data. */
  to: number;
}

/** Years for which the bundled data lists holidays. Computed from the data, not hard-coded. */
export function coverage(): Coverage {
  const keys = Object.keys(data.holidays).sort();
  const first = keys[0];
  const last = keys[keys.length - 1];
  let from = Number(first.slice(0, 4));
  // The first year may start part-way through (e.g. October): only count it when January has entries.
  if (!keys.some((k) => k.startsWith(`${from}-01`) || k.startsWith(`${from}-02`))) from += 1;
  return { from, to: Number(last.slice(0, 4)) };
}

export function outsideCoverage(ymd: string, cov: Coverage = coverage()): boolean {
  const y = Number(ymd.slice(0, 4));
  return y < cov.from || y > cov.to;
}

const pad = (n: number) => String(n).padStart(2, "0");

export function parseYmd(s: string): { y: number; m: number; d: number } | null {
  const m = /^(\d{4})-(\d{2})-(\d{2})$/.exec(s.trim());
  if (!m) return null;
  const y = Number(m[1]);
  const mo = Number(m[2]);
  const d = Number(m[3]);
  if (mo < 1 || mo > 12 || d < 1 || d > new Date(Date.UTC(y, mo, 0)).getUTCDate()) return null;
  return { y, m: mo, d };
}

export function addDays(ymd: string, n: number): string {
  const p = parseYmd(ymd);
  if (!p) throw new Error("bad date");
  const t = new Date(Date.UTC(p.y, p.m - 1, p.d + n));
  return `${t.getUTCFullYear()}-${pad(t.getUTCMonth() + 1)}-${pad(t.getUTCDate())}`;
}

export function diffDays(a: string, b: string): number {
  const x = parseYmd(a)!;
  const y = parseYmd(b)!;
  return Math.round((Date.UTC(y.y, y.m - 1, y.d) - Date.UTC(x.y, x.m - 1, x.d)) / 86400000);
}

/** 0 = Sunday. */
export function weekdayOf(ymd: string): number {
  const p = parseYmd(ymd)!;
  return new Date(Date.UTC(p.y, p.m - 1, p.d)).getUTCDay();
}

export const MAX_RANGE_DAYS = 366 * 30;
export const MAX_ADD = 20000;

export function isWork(ymd: string): boolean {
  return isWorkday(ymd);
}

export interface SpecialDay {
  date: string;
  /** true: a make-up workday (usually a weekend day worked); false: a holiday. */
  work: boolean;
  zh: string;
  en: string;
  weekday: number;
}

export interface RangeStats {
  start: string;
  end: string;
  swapped: boolean;
  /** Days in the counted range. */
  days: number;
  workdays: number;
  /** Weekends and holidays. */
  restDays: number;
  /** Holidays that fall on Monday to Friday. */
  weekdayHolidays: number;
  /** Make-up workdays on Saturday/Sunday. */
  makeupDays: number;
  specials: SpecialDay[];
}

export interface RangeOptions {
  includeStart: boolean;
  includeEnd: boolean;
}

export type RangeResult = { ok: true; stats: RangeStats } | { ok: false; error: "invalid" | "tooLong" };

function nameParts(name: string): { zh: string; en: string } {
  const parts = name.split(",");
  return parts.length >= 2 ? { en: parts[0], zh: parts[1] } : { en: name, zh: name };
}

export function specialOf(ymd: string): SpecialDay | null {
  const d = getDayDetail(ymd);
  if (!d.name.includes(",")) return null;
  const n = nameParts(d.name);
  return { date: ymd, work: d.work, zh: n.zh, en: n.en, weekday: weekdayOf(ymd) };
}

export function countWorkdays(startIn: string, endIn: string, opts: RangeOptions): RangeResult {
  if (!parseYmd(startIn) || !parseYmd(endIn)) return { ok: false, error: "invalid" };
  const swapped = startIn > endIn;
  const [a, b] = swapped ? [endIn, startIn] : [startIn, endIn];
  // Swapping also swaps which side the include flags refer to.
  const incA = swapped ? opts.includeEnd : opts.includeStart;
  const incB = swapped ? opts.includeStart : opts.includeEnd;
  if (diffDays(a, b) > MAX_RANGE_DAYS) return { ok: false, error: "tooLong" };
  const specials: SpecialDay[] = [];
  let days = 0;
  let workdays = 0;
  let weekdayHolidays = 0;
  let makeupDays = 0;
  for (let cur = a; cur <= b; cur = addDays(cur, 1)) {
    const sp = specialOf(cur);
    // Holidays and make-up days are listed for the whole range, even when an end is excluded from the count.
    if (sp) specials.push(sp);
    if ((cur === a && !incA) || (cur === b && !incB)) continue;
    days++;
    const wd = weekdayOf(cur);
    const work = isWorkday(cur);
    if (work) workdays++;
    if (sp && !sp.work && wd >= 1 && wd <= 5) weekdayHolidays++;
    if (sp && sp.work && (wd === 0 || wd === 6)) makeupDays++;
  }
  return {
    ok: true,
    stats: { start: a, end: b, swapped, days, workdays, restDays: days - workdays, weekdayHolidays, makeupDays, specials },
  };
}

export type AddResult = { ok: true; date: string; weekday: number; skipped: SpecialDay[] } | { ok: false; error: "invalid" | "tooLong" };

/**
 * The date N working days after (N > 0) or before (N < 0) `from`. The start date itself is not counted.
 * N = 0 returns the date itself.
 */
export function addWorkdays(from: string, n: number): AddResult {
  if (!parseYmd(from) || !Number.isInteger(n)) return { ok: false, error: "invalid" };
  if (Math.abs(n) > MAX_ADD) return { ok: false, error: "tooLong" };
  const step = n < 0 ? -1 : 1;
  let left = Math.abs(n);
  let cur = from;
  const skipped: SpecialDay[] = [];
  while (left > 0) {
    cur = addDays(cur, step);
    if (isWorkday(cur)) left--;
    else {
      const sp = specialOf(cur);
      if (sp) skipped.push(sp);
    }
  }
  return { ok: true, date: cur, weekday: weekdayOf(cur), skipped };
}
