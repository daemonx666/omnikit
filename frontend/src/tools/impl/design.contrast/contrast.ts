import { clampChroma, converter, parse } from "culori";

export interface Rgb {
  r: number; // 0..1
  g: number;
  b: number;
  a: number;
}

const toRgb = converter("rgb");
const toOklch = converter("oklch");
const clamp01 = (n: number) => (Number.isFinite(n) ? Math.min(1, Math.max(0, n)) : 0);

export function parseRgb(input: string): Rgb | null {
  let s = input.trim();
  if (!s) return null;
  let c = parse(s);
  if (!c && /^[0-9a-f]{3,8}$/i.test(s) && [3, 4, 6, 8].includes(s.length)) c = parse("#" + s);
  if (!c) return null;
  const rgb = toRgb(c);
  return { r: clamp01(rgb.r), g: clamp01(rgb.g), b: clamp01(rgb.b), a: clamp01(rgb.alpha ?? 1) };
}

const h2 = (n: number) => Math.round(clamp01(n) * 255).toString(16).padStart(2, "0");
export const toHex = (c: Rgb) => "#" + h2(c.r) + h2(c.g) + h2(c.b) + (c.a < 1 ? h2(c.a) : "");

/** Composite `top` over an opaque `base`. */
export function over(top: Rgb, base: Rgb): Rgb {
  const a = top.a;
  return { r: top.r * a + base.r * (1 - a), g: top.g * a + base.g * (1 - a), b: top.b * a + base.b * (1 - a), a: 1 };
}

const lin = (v: number) => (v <= 0.04045 ? v / 12.92 : ((v + 0.055) / 1.055) ** 2.4);

/** WCAG 2.x relative luminance. */
export function luminance(c: { r: number; g: number; b: number }): number {
  return 0.2126 * lin(c.r) + 0.7152 * lin(c.g) + 0.0722 * lin(c.b);
}

/** WCAG 2.x contrast ratio, 1..21. */
export function contrastRatio(a: { r: number; g: number; b: number }, b: { r: number; g: number; b: number }): number {
  const la = luminance(a);
  const lb = luminance(b);
  return (Math.max(la, lb) + 0.05) / (Math.min(la, lb) + 0.05);
}

export const LEVELS = {
  aaNormal: 4.5,
  aaLarge: 3,
  aaaNormal: 7,
  aaaLarge: 4.5,
  nonText: 3,
} as const;
export type LevelKey = keyof typeof LEVELS;

export function checks(ratio: number): Record<LevelKey, boolean> {
  // Compare on the displayed (2 decimals, truncated) value would hide failures; use the raw ratio.
  const out = {} as Record<LevelKey, boolean>;
  for (const k of Object.keys(LEVELS) as LevelKey[]) out[k] = ratio >= LEVELS[k];
  return out;
}

/**
 * Ratio as shown: rounded to 2 decimals, except where rounding would reach a WCAG threshold
 * the real value misses (4.496 must not read "4.50" while failing 4.5), then truncated.
 */
export function formatRatio(ratio: number): string {
  const rounded = Math.round(ratio * 100) / 100;
  const crosses = [3, 4.5, 7].some((t) => ratio < t && rounded >= t);
  return (crosses ? Math.floor(ratio * 100) / 100 : rounded).toFixed(2);
}

/**
 * Nearest foreground (by OKLCH lightness, keeping hue and chroma where the gamut allows)
 * that reaches `target` contrast against `bg`. Returns null when impossible.
 */
export function suggestForeground(fg: Rgb, bg: Rgb, target: number): Rgb | null {
  const base = over(bg, { r: 1, g: 1, b: 1, a: 1 });
  const ok = toOklch({ mode: "rgb", r: fg.r, g: fg.g, b: fg.b });
  const l0 = ok.l ?? 0;
  const make = (l: number): Rgb => {
    const col = clampChroma({ mode: "oklch", l, c: ok.c ?? 0, h: ok.h ?? 0 }, "oklch");
    const rgb = toRgb(col);
    return { r: clamp01(rgb.r), g: clamp01(rgb.g), b: clamp01(rgb.b), a: 1 };
  };
  const STEP = 0.0025;
  for (let d = 0; d <= 1 + STEP; d += STEP) {
    for (const l of [l0 - d, l0 + d]) {
      if (l < 0 || l > 1) continue;
      const c = make(l);
      // Round-trip through 8-bit hex so the suggestion still passes once displayed.
      const q = { r: Math.round(c.r * 255) / 255, g: Math.round(c.g * 255) / 255, b: Math.round(c.b * 255) / 255, a: 1 };
      if (contrastRatio(q, base) >= target) return { ...q, a: 1 };
    }
  }
  return null;
}
