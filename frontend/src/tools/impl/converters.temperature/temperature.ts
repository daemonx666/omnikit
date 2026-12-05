import { convertAll, type UnitDef } from "../converters.length/units";

// Base unit: kelvin. All conversions are affine, never just a factor.
export const TEMP_UNITS: UnitDef[] = [
  { id: "C", symbol: "°C", toBase: (v) => v + 273.15, fromBase: (k) => k - 273.15 },
  { id: "F", symbol: "°F", toBase: (v) => ((v - 32) * 5) / 9 + 273.15, fromBase: (k) => ((k - 273.15) * 9) / 5 + 32 },
  { id: "K", symbol: "K", toBase: (v) => v, fromBase: (k) => k },
  { id: "R", symbol: "°R", toBase: (v) => (v * 5) / 9, fromBase: (k) => (k * 9) / 5 },
  { id: "Re", symbol: "°Ré", toBase: (v) => (v * 5) / 4 + 273.15, fromBase: (k) => ((k - 273.15) * 4) / 5 },
];

/** True when the value is below absolute zero (with a tolerance for float noise). */
export function belowAbsoluteZero(value: number, unitId: string): boolean {
  const u = TEMP_UNITS.find((x) => x.id === unitId);
  if (!u) return false;
  return u.toBase(value) < -1e-9;
}

export function convertTemperature(value: number, unitId: string): Record<string, number> {
  return convertAll(value, unitId, TEMP_UNITS);
}
