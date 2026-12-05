import { linearUnit, type UnitDef } from "./units";

export type LengthGroup = "metric" | "imperial" | "nautical" | "astronomical" | "chinese";

export const LENGTH_GROUPS: LengthGroup[] = ["metric", "imperial", "nautical", "astronomical", "chinese"];

// Base unit: metre.
const AU = 149597870700; // exact (IAU 2012)
const LY = 9460730472580800; // exact: c * Julian year
const PC = (648000 / Math.PI) * AU;

export const LENGTH_UNITS: UnitDef[] = [
  linearUnit("nm", "nm", 1e-9, "metric"),
  linearUnit("um", "µm", 1e-6, "metric"),
  linearUnit("mm", "mm", 1e-3, "metric"),
  linearUnit("cm", "cm", 1e-2, "metric"),
  linearUnit("dm", "dm", 0.1, "metric"),
  linearUnit("m", "m", 1, "metric"),
  linearUnit("km", "km", 1000, "metric"),
  linearUnit("in", "in", 0.0254, "imperial"),
  linearUnit("ft", "ft", 0.3048, "imperial"),
  linearUnit("yd", "yd", 0.9144, "imperial"),
  linearUnit("mi", "mi", 1609.344, "imperial"),
  linearUnit("nmi", "nmi", 1852, "nautical"),
  linearUnit("au", "AU", AU, "astronomical"),
  linearUnit("ly", "ly", LY, "astronomical"),
  linearUnit("pc", "pc", PC, "astronomical"),
  // Modern definitions: 1 尺 = 1/3 m, 1 丈 = 10 尺, 1 寸 = 1/10 尺, 1 分 = 1/10 寸, 1 厘 = 1/10 分, 1 毫 = 1/10 厘, 1 里 = 500 m.
  linearUnit("li", "里", 500, "chinese"),
  linearUnit("zhang", "丈", 10 / 3, "chinese"),
  linearUnit("chi", "尺", 1 / 3, "chinese"),
  linearUnit("cun", "寸", 1 / 30, "chinese"),
  linearUnit("fen", "分", 1 / 300, "chinese"),
  linearUnit("lii", "厘", 1 / 3000, "chinese"),
  linearUnit("hao", "毫", 1 / 30000, "chinese"),
];

export function unitsOfGroup(g: LengthGroup): UnitDef[] {
  return LENGTH_UNITS.filter((u) => u.group === g);
}
