import { clampChroma, converter, parse } from "culori";

/** sRGB channels 0..1 plus alpha 0..1. */
export interface Rgba {
  r: number;
  g: number;
  b: number;
  a: number;
}

const toRgb = converter("rgb");
const toHsl = converter("hsl");
const toHsv = converter("hsv");
const toHwb = converter("hwb");
const toOklch = converter("oklch");
const toLab = converter("lab");

const clamp01 = (n: number) => (Number.isFinite(n) ? Math.min(1, Math.max(0, n)) : 0);

export function round(n: number, digits = 0): number {
  const f = 10 ** digits;
  const v = Math.round((Number.isFinite(n) ? n : 0) * f) / f;
  return Object.is(v, -0) ? 0 : v;
}

/** Parse any CSS color (also hex without "#"). Out-of-gamut colors are clamped to sRGB. */
export function parseColor(input: string): Rgba | null {
  let s = input.trim();
  if (!s) return null;
  let c = parse(s);
  if (!c && /^[0-9a-f]{3,8}$/i.test(s) && [3, 4, 6, 8].includes(s.length)) c = parse("#" + s);
  if (!c) return null;
  const rgb = toRgb(c);
  if (!rgb) return null;
  return { r: clamp01(rgb.r), g: clamp01(rgb.g), b: clamp01(rgb.b), a: clamp01(rgb.alpha ?? 1) };
}

const hex2 = (n: number) => Math.round(clamp01(n) * 255).toString(16).padStart(2, "0");

export function toHex(c: Rgba, withAlpha = c.a < 1): string {
  return "#" + hex2(c.r) + hex2(c.g) + hex2(c.b) + (withAlpha ? hex2(c.a) : "");
}

const alphaPart = (c: Rgba, sep: string) => (c.a < 1 ? `${sep}${round(c.a, 3)}` : "");

export interface ColorFormat {
  key: "hex" | "rgb" | "hsl" | "hsv" | "hwb" | "oklch" | "lab" | "cmyk";
  value: string;
}

export function formatAll(c: Rgba): ColorFormat[] {
  const rgb = { mode: "rgb" as const, r: c.r, g: c.g, b: c.b };
  const hsl = toHsl(rgb);
  const hsv = toHsv(rgb);
  const hwb = toHwb(rgb);
  const ok = toOklch(rgb);
  const lab = toLab(rgb);
  const R = Math.round(c.r * 255);
  const G = Math.round(c.g * 255);
  const B = Math.round(c.b * 255);
  const pct = (n: number) => `${round((n ?? 0) * 100, 1)}%`;
  const hue = (h: number | undefined) => round(h ?? 0, 1);
  const k = 1 - Math.max(c.r, c.g, c.b);
  const cmyk = k >= 1 ? [0, 0, 0, 1] : [(1 - c.r - k) / (1 - k), (1 - c.g - k) / (1 - k), (1 - c.b - k) / (1 - k), k];
  return [
    { key: "hex", value: toHex(c) },
    { key: "rgb", value: c.a < 1 ? `rgba(${R}, ${G}, ${B}, ${round(c.a, 3)})` : `rgb(${R}, ${G}, ${B})` },
    {
      key: "hsl",
      value: `${c.a < 1 ? "hsla" : "hsl"}(${hue(hsl.h)}, ${pct(hsl.s)}, ${pct(hsl.l)}${alphaPart(c, ", ")})`,
    },
    { key: "hsv", value: `hsv(${hue(hsv.h)}, ${pct(hsv.s)}, ${pct(hsv.v)}${alphaPart(c, ", ")})` },
    { key: "hwb", value: `hwb(${hue(hwb.h)} ${pct(hwb.w)} ${pct(hwb.b)}${alphaPart(c, " / ")})` },
    {
      key: "oklch",
      value: `oklch(${round((ok.l ?? 0) * 100, 2)}% ${round(ok.c ?? 0, 4)} ${round(ok.h ?? 0, 2)}${alphaPart(c, " / ")})`,
    },
    { key: "lab", value: `lab(${round(lab.l, 2)} ${round(lab.a, 2)} ${round(lab.b, 2)}${alphaPart(c, " / ")})` },
    { key: "cmyk", value: `cmyk(${cmyk.map((v) => `${round(v * 100, 1)}%`).join(", ")})` },
  ];
}

/** Lighter-to-darker steps with the same hue and chroma (OKLCH lightness, chroma clamped to sRGB). */
export function shades(c: Rgba, steps = 11): Rgba[] {
  const ok = toOklch({ mode: "rgb", r: c.r, g: c.g, b: c.b });
  const out: Rgba[] = [];
  for (let i = 0; i < steps; i++) {
    const l = 0.97 - (0.77 * i) / (steps - 1);
    const col = clampChroma({ mode: "oklch", l, c: ok.c ?? 0, h: ok.h ?? 0 }, "oklch");
    const rgb = toRgb(col);
    out.push({ r: clamp01(rgb.r), g: clamp01(rgb.g), b: clamp01(rgb.b), a: c.a });
  }
  return out;
}

export const SAMPLE_COLOR = "oklch(62% 0.19 255)";
