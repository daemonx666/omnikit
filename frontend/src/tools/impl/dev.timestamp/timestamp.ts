/** Time-zone and timestamp helpers. Intl only; no tables of our own. */

export type TsUnit = "s" | "ms" | "us" | "ns";

export const UNIT_MS: Record<TsUnit, number> = { s: 1000, ms: 1, us: 0.001, ns: 0.000001 };

/** The IANA zones the runtime knows, plus UTC. */
export function listTimeZones(): string[] {
  let zones: string[] = [];
  try {
    zones = (Intl as unknown as { supportedValuesOf(k: string): string[] }).supportedValuesOf("timeZone");
  } catch {
    zones = [];
  }
  if (!zones.includes("UTC")) zones = ["UTC", ...zones];
  return zones;
}

export function localZone(): string {
  try {
    return Intl.DateTimeFormat().resolvedOptions().timeZone || "UTC";
  } catch {
    return "UTC";
  }
}

export function isValidZone(zone: string): boolean {
  try {
    new Intl.DateTimeFormat("en-US", { timeZone: zone });
    return true;
  } catch {
    return false;
  }
}

export interface Parts {
  year: number;
  month: number;
  day: number;
  hour: number;
  minute: number;
  second: number;
  weekday: number; // 0 = Sunday
}

const fmtCache = new Map<string, Intl.DateTimeFormat>();
function dtf(zone: string): Intl.DateTimeFormat {
  let f = fmtCache.get(zone);
  if (!f) {
    f = new Intl.DateTimeFormat("en-US", {
      timeZone: zone,
      hourCycle: "h23",
      year: "numeric",
      month: "numeric",
      day: "numeric",
      hour: "numeric",
      minute: "numeric",
      second: "numeric",
      weekday: "short",
      era: "short",
    });
    fmtCache.set(zone, f);
  }
  return f;
}

const WEEKDAYS = ["Sun", "Mon", "Tue", "Wed", "Thu", "Fri", "Sat"];
const MONTHS = ["Jan", "Feb", "Mar", "Apr", "May", "Jun", "Jul", "Aug", "Sep", "Oct", "Nov", "Dec"];

/** Wall-clock fields of an instant in a zone. */
export function zonedParts(ms: number, zone: string): Parts {
  const p: Record<string, string> = {};
  for (const part of dtf(zone).formatToParts(new Date(ms))) p[part.type] = part.value;
  let year = Number(p.year);
  if (p.era === "B") year = 1 - year;
  return {
    year,
    month: Number(p.month),
    day: Number(p.day),
    hour: Number(p.hour) % 24,
    minute: Number(p.minute),
    second: Number(p.second),
    weekday: WEEKDAYS.indexOf(p.weekday),
  };
}

/** UTC offset in minutes (east positive) at an instant. */
export function tzOffsetMinutes(ms: number, zone: string): number {
  const p = zonedParts(Math.floor(ms / 1000) * 1000, zone);
  const asUtc = Date.UTC(p.year, p.month - 1, p.day, p.hour, p.minute, p.second);
  return Math.round((asUtc - Math.floor(ms / 1000) * 1000) / 60000);
}

/** "UTC+8", "UTC-3:30", "UTC". */
export function offsetLabel(min: number): string {
  if (min === 0) return "UTC";
  const sign = min > 0 ? "+" : "-";
  const a = Math.abs(min);
  const h = Math.floor(a / 60);
  const m = a % 60;
  return `UTC${sign}${h}${m ? ":" + String(m).padStart(2, "0") : ""}`;
}

/** "+08:00" or "+0800" (or "Z" when asked). */
export function offsetIso(min: number, colon = true, z = false): string {
  if (min === 0 && z) return "Z";
  const sign = min < 0 ? "-" : "+";
  const a = Math.abs(min);
  const hh = String(Math.floor(a / 60)).padStart(2, "0");
  const mm = String(a % 60).padStart(2, "0");
  return `${sign}${hh}${colon ? ":" : ""}${mm}`;
}

/** Wall-clock fields in a zone -> instant (ms). Gaps resolve forward, overlaps to the earlier instant. */
export function zonedToMs(
  y: number,
  mo: number,
  d: number,
  h: number,
  mi: number,
  s: number,
  zone: string,
  msPart = 0,
): number {
  const asUtc = Date.UTC(y, mo - 1, d, h, mi, s, msPart);
  const off1 = tzOffsetMinutes(asUtc, zone);
  let guess = asUtc - off1 * 60000;
  const off2 = tzOffsetMinutes(guess, zone);
  if (off2 !== off1) {
    const alt = asUtc - off2 * 60000;
    // Take the alternative only if it really maps back to the requested wall time.
    const back = zonedParts(Math.floor(alt / 1000) * 1000, zone);
    if (back.hour === h && back.minute === mi && back.day === d) guess = alt;
  }
  return guess;
}

const pad = (n: number, w = 2) => String(n).padStart(w, "0");

/** Parse "YYYY-MM-DD[ T]HH:mm[:ss[.SSS]]" typed or from datetime-local. */
export function parseLocalDateTime(
  text: string,
): { y: number; mo: number; d: number; h: number; mi: number; s: number; ms: number } | null {
  const m = text.trim().match(/^(\d{4})-(\d{1,2})-(\d{1,2})(?:[T ](\d{1,2}):(\d{2})(?::(\d{2})(?:\.(\d{1,3}))?)?)?$/);
  if (!m) return null;
  const [y, mo, d] = [Number(m[1]), Number(m[2]), Number(m[3])];
  const h = Number(m[4] ?? 0);
  const mi = Number(m[5] ?? 0);
  const s = Number(m[6] ?? 0);
  const ms = m[7] ? Number(m[7].padEnd(3, "0")) : 0;
  if (mo < 1 || mo > 12 || d < 1 || h > 23 || mi > 59 || s > 59) return null;
  const dim = new Date(Date.UTC(y, mo, 0)).getUTCDate();
  if (d > dim) return null;
  return { y, mo, d, h, mi, s, ms };
}

/** Auto-detect s / ms / µs / ns from magnitude. */
export function detectUnit(n: number): TsUnit {
  const a = Math.abs(n);
  if (a < 1e11) return "s";
  if (a < 1e14) return "ms";
  if (a < 1e17) return "us";
  return "ns";
}

export interface ParsedStamp {
  ms: number;
  unit: TsUnit;
  auto: boolean;
}

/** A millisecond clock value represented in the requested input unit, without floating-point scaling. */
export function currentTimestamp(unit: TsUnit | "auto" = "auto", nowMs = Date.now()): string {
  if (!Number.isSafeInteger(nowMs) || Math.abs(nowMs) > 8.64e15) throw new RangeError("Invalid clock value");
  if (unit === "auto" || unit === "s") return String(Math.floor(nowMs / 1000));
  const scale = { ms: 1n, us: 1000n, ns: 1000000n }[unit];
  return String(BigInt(nowMs) * scale);
}

/** Parse a timestamp text ("1700000000", "1700000000.5", "1,700,000,000"). */
export function parseTimestamp(text: string, unit: TsUnit | "auto" = "auto"): ParsedStamp | null {
  const clean = text.trim().replace(/[,_\s]/g, "");
  if (!/^[+-]?\d+(\.\d+)?$/.test(clean)) return null;
  const n = Number(clean);
  if (!Number.isFinite(n)) return null;
  const u = unit === "auto" ? detectUnit(n) : unit;
  let ms = n * UNIT_MS[u];
  if (!clean.includes(".")) {
    const exact = BigInt(clean);
    if (u === "s") ms = Number(exact * 1000n);
    else if (u === "ms") ms = Number(exact);
    else {
      const divisor = u === "us" ? 1000n : 1000000n;
      ms = Number(exact / divisor) + Number(exact % divisor) / Number(divisor);
    }
  }
  if (Math.abs(ms) > 8.64e15) return null;
  return { ms, unit: u, auto: unit === "auto" };
}

/** "2023-11-14 22:13:20.000" in a zone. */
export function formatInZone(ms: number, zone: string, withMs = true): string {
  const p = zonedParts(ms, zone);
  const frac = withMs ? "." + pad(((Math.floor(ms) % 1000) + 1000) % 1000, 3) : "";
  return `${p.year < 0 ? "-" : ""}${pad(Math.abs(p.year), 4)}-${pad(p.month)}-${pad(p.day)} ${pad(p.hour)}:${pad(p.minute)}:${pad(p.second)}${frac}`;
}

/** Value for <input type="datetime-local" step="1">. */
export function toInputValue(ms: number, zone: string): string {
  return formatInZone(ms, zone, false).replace(" ", "T");
}

export function toIso8601(ms: number, zone: string): string {
  const off = tzOffsetMinutes(ms, zone);
  const s = formatInZone(ms, zone, true).replace(" ", "T");
  return s + offsetIso(off, true, true);
}

export function toRfc2822(ms: number, zone: string): string {
  const p = zonedParts(ms, zone);
  const off = tzOffsetMinutes(ms, zone);
  return `${WEEKDAYS[p.weekday]}, ${pad(p.day)} ${MONTHS[p.month - 1]} ${p.year} ${pad(p.hour)}:${pad(p.minute)}:${pad(p.second)} ${offsetIso(off, false)}`;
}

export function toLocalized(ms: number, zone: string, locale: string): string {
  try {
    return new Intl.DateTimeFormat(locale, { timeZone: zone, dateStyle: "full", timeStyle: "long" }).format(new Date(ms));
  } catch {
    return formatInZone(ms, zone);
  }
}

const REL_UNITS: [Intl.RelativeTimeFormatUnit, number][] = [
  ["year", 365 * 86400],
  ["month", 30 * 86400],
  ["week", 7 * 86400],
  ["day", 86400],
  ["hour", 3600],
  ["minute", 60],
  ["second", 1],
];

/** "3 days ago" / "3 天前" via Intl.RelativeTimeFormat. */
export function relativeTime(ms: number, nowMs: number, locale: string): string {
  const diffSec = (ms - nowMs) / 1000;
  const rtf = new Intl.RelativeTimeFormat(locale, { numeric: "auto" });
  const abs = Math.abs(diffSec);
  for (const [unit, secs] of REL_UNITS) {
    if (abs >= secs || unit === "second") {
      return rtf.format(Math.trunc(diffSec / secs), unit);
    }
  }
  return rtf.format(0, "second");
}
