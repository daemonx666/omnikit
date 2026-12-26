/** Unix/Vixie five-field cron. Day fields use OR only when neither starts with *. */
export interface CronField {
  source: string;
  values: number[];
  wildcard: boolean;
}
export interface CronSchedule {
  expression: string;
  fields: CronField[];
}
export class CronError extends Error {
  constructor(
    public code: "fields" | "syntax" | "range" | "step" | "timezone" | "date",
    public field = -1,
  ) {
    super(code);
  }
}
const bounds = [
  [0, 59],
  [0, 23],
  [1, 31],
  [1, 12],
  [0, 7],
] as const;
const names: Record<number, Record<string, number>> = {
  3: { JAN: 1, FEB: 2, MAR: 3, APR: 4, MAY: 5, JUN: 6, JUL: 7, AUG: 8, SEP: 9, OCT: 10, NOV: 11, DEC: 12 },
  4: { SUN: 0, MON: 1, TUE: 2, WED: 3, THU: 4, FRI: 5, SAT: 6 },
};
const macros: Record<string, string> = {
  "@yearly": "0 0 1 1 *",
  "@annually": "0 0 1 1 *",
  "@monthly": "0 0 1 * *",
  "@weekly": "0 0 * * 0",
  "@daily": "0 0 * * *",
  "@midnight": "0 0 * * *",
  "@hourly": "0 * * * *",
};
export function parseCron(input: string): CronSchedule {
  if (input.length > 1024) throw new CronError("syntax");
  const key = input.trim().toLowerCase();
  const expression = Object.hasOwn(macros, key) ? macros[key] : input.trim();
  const parts = expression.split(/\s+/);
  if (parts.length !== 5) throw new CronError("fields");
  const fields = parts.map((source, field) => {
    const [min, max] = bounds[field]!;
    const values = new Set<number>();
    const number = (s: string): number => {
      const n = names[field]?.[s.toUpperCase()] ?? (/^\d{1,2}$/.test(s) ? Number(s) : NaN);
      if (!Number.isInteger(n)) throw new CronError("syntax", field);
      if (n < min || n > max) throw new CronError("range", field);
      return n;
    };
    for (const chunk of source.split(",")) {
      const split = chunk.split("/");
      if (split.length > 2 || !split[0]) throw new CronError("syntax", field);
      const step = split.length === 2 ? Number(split[1]) : 1;
      if (
        split.length === 2 &&
        (!/^\d{1,2}$/.test(split[1]!) || !Number.isInteger(step) || step < 1 || step > max - min + 1)
      )
        throw new CronError("step", field);
      const range = split[0]!.split("-");
      let start: number, end: number;
      if (split[0] === "*") {
        start = min;
        end = max;
      } else if (range.length === 1) {
        start = number(range[0]!);
        end = split.length === 2 ? max : start;
      } else if (range.length === 2) {
        start = number(range[0]!);
        end = number(range[1]!);
      } else throw new CronError("syntax", field);
      if (start > end) throw new CronError("range", field);
      for (let i = start; i <= end; i += step) values.add(field === 4 && i === 7 ? 0 : i);
    }
    return { source, values: [...values].sort((a, b) => a - b), wildcard: source.startsWith("*") };
  });
  return { expression: parts.join(" "), fields };
}
export function parseStartDate(value: string): Date {
  const match = value
    .trim()
    .match(/^(\d{4})-(\d{2})-(\d{2})T(\d{2}):(\d{2})(?::(\d{2})(?:\.\d{1,3})?)?(Z|[+-]\d{2}:\d{2})$/i);
  if (!match) throw new CronError("date");
  const [, year, month, day, hour, minute, second] = match;
  const y = Number(year),
    m = Number(month),
    d = Number(day);
  if (
    y < 1971 ||
    y > 2090 ||
    m < 1 ||
    m > 12 ||
    d < 1 ||
    d > new Date(Date.UTC(y, m, 0)).getUTCDate() ||
    Number(hour) > 23 ||
    Number(minute) > 59 ||
    Number(second ?? 0) > 59
  )
    throw new CronError("date");
  const date = new Date(value.trim());
  if (!Number.isFinite(date.getTime())) throw new CronError("date");
  return date;
}
interface Parts {
  year: number;
  month: number;
  day: number;
  hour: number;
  minute: number;
  second: number;
}
function formatter(timeZone: string) {
  try {
    return new Intl.DateTimeFormat("en-GB", {
      timeZone,
      year: "numeric",
      month: "2-digit",
      day: "2-digit",
      hour: "2-digit",
      minute: "2-digit",
      second: "2-digit",
      hourCycle: "h23",
    });
  } catch {
    throw new CronError("timezone");
  }
}
function partsAt(f: Intl.DateTimeFormat, epoch: number): Parts {
  const p: Record<string, number> = {};
  for (const x of f.formatToParts(new Date(epoch))) if (x.type !== "literal") p[x.type] = Number(x.value);
  return p as unknown as Parts;
}
function utc(p: Parts) {
  return Date.UTC(p.year, p.month - 1, p.day, p.hour, p.minute, p.second);
}
/** Bounded calendar-day search; no second/minute scanning over the full horizon. */
export function nextRuns(schedule: CronSchedule, timeZone: string, after: Date, count = 8): Date[] {
  if (
    !Number.isFinite(after.getTime()) ||
    after.getUTCFullYear() < 1971 ||
    after.getUTCFullYear() > 2090 ||
    !Number.isInteger(count) ||
    count < 1 ||
    count > 50
  )
    throw new CronError("date");
  const f = formatter(timeZone),
    local = partsAt(f, after.getTime());
  const [minute, hour, dom, month, dow] = schedule.fields as [CronField, CronField, CronField, CronField, CronField];
  const found: number[] = [];
  const day = new Date(Date.UTC(local.year, local.month - 1, local.day));
  // Eight years covers leap-day weekday combinations; no unbounded search for impossible dates.
  const limit = Date.UTC(local.year + 8, local.month - 1, local.day);
  for (; day.getTime() <= limit; day.setUTCDate(day.getUTCDate() + 1)) {
    if (!month.values.includes(day.getUTCMonth() + 1)) continue;
    const dm = dom.values.includes(day.getUTCDate()),
      dw = dow.values.includes(day.getUTCDay());
    if (!(dom.wildcard || dow.wildcard ? dm && dw : dm || dw)) continue;
    const noon = day.getTime() + 12 * 3600000;
    const offsets = new Set(
      [-36, -24, -12, 0, 12, 24, 36].map((h) => {
        const instant = noon + h * 3600000;
        return utc(partsAt(f, instant)) - instant;
      }),
    );
    const candidates: number[] = [];
    for (const h of hour.values)
      for (const m of minute.values) {
        const wall = day.getTime() + h * 3600000 + m * 60000;
        for (const offset of offsets) {
          const epoch = wall - offset;
          if (epoch <= after.getTime()) continue;
          const p = partsAt(f, epoch);
          if (
            p.year === day.getUTCFullYear() &&
            p.month === day.getUTCMonth() + 1 &&
            p.day === day.getUTCDate() &&
            p.hour === h &&
            p.minute === m &&
            p.second === 0
          )
            candidates.push(epoch);
        }
      }
    found.push(...[...new Set(candidates)].sort((a, b) => a - b));
    if (found.length >= count) break;
  }
  return found.slice(0, count).map((n) => new Date(n));
}
