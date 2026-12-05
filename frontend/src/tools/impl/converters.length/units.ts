/** A small generic unit engine. Linear units use a factor to the base unit; affine ones give toBase/fromBase. */

export interface UnitDef {
  id: string;
  /** Short symbol shown next to the value. */
  symbol: string;
  group?: string;
  toBase: (v: number) => number;
  fromBase: (v: number) => number;
}

export function linearUnit(id: string, symbol: string, factor: number, group?: string): UnitDef {
  return { id, symbol, group, toBase: (v) => v * factor, fromBase: (v) => v / factor };
}

/** Remove binary float noise: 212.00000000000003 -> 212. */
export function clean(v: number): number {
  if (!Number.isFinite(v) || v === 0) return v;
  return Number(v.toPrecision(15));
}

/** Convert a value to every unit. Results are cleaned of float noise. */
export function convertAll(value: number, fromId: string, units: UnitDef[]): Record<string, number> {
  const from = units.find((u) => u.id === fromId);
  if (!from) throw new Error(`unknown unit ${fromId}`);
  const base = from.toBase(value);
  const out: Record<string, number> = {};
  for (const u of units) out[u.id] = u.id === fromId ? value : clean(u.fromBase(base));
  return out;
}

/** Parse a typed number: tolerates thousands separators, spaces, the unicode minus and exponent notation. */
export function parseNumber(text: string): number | null {
  const s = text.trim().replace(/[,\s_]/g, "").replace(/[−–]/g, "-");
  if (!s || !/^[+-]?(\d+\.?\d*|\.\d+)(e[+-]?\d+)?$/i.test(s)) return null;
  const n = Number(s);
  return Number.isFinite(n) ? n : null;
}

/**
 * Format with N significant digits. Very large or small magnitudes use scientific notation.
 * `grouping` adds locale thousands separators (off for values meant to be copied).
 */
export function formatQuantity(v: number, digits: number, locale: string, grouping = true): string {
  if (!Number.isFinite(v)) return "—";
  if (v === 0) return "0";
  const a = Math.abs(v);
  if (a >= 1e15 || a < 1e-6) {
    const [m, e] = v.toExponential(Math.max(0, digits - 1)).split("e");
    const mant = m.includes(".") ? m.replace(/0+$/, "").replace(/\.$/, "") : m;
    return `${mant}e${e.replace("+", "")}`;
  }
  return new Intl.NumberFormat(locale, { maximumSignificantDigits: digits, useGrouping: grouping }).format(v);
}
