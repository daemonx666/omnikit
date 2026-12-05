// Pure helpers for the color picker page; they reuse the color helpers of the M1 design tools.
import { formatAll, parseColor, type Rgba } from "../design.color-convert/color";
import { checks, contrastRatio, formatRatio } from "../design.contrast/contrast";

export interface ColorEntry {
  hex: string;
  /** Unix milliseconds. */
  at: number;
}

export interface Described {
  hex: string;
  rgb: string;
  hsl: string;
  oklch: string;
}

export interface ContrastRow {
  /** The reference color: "#FFFFFF" or "#000000". */
  against: string;
  ratio: string;
  /** WCAG level reached by normal text: "AAA", "AA" or "" (fails). */
  level: "AAA" | "AA" | "";
  /** Large text (>= 24 px or 19 px bold) passes AA. */
  large: boolean;
}

const WHITE: Rgba = { r: 1, g: 1, b: 1, a: 1 };
const BLACK: Rgba = { r: 0, g: 0, b: 0, a: 1 };

/** Parse "#RRGGBB" (any case); null when it is not a color. */
export function parseHex(hex: string): Rgba | null {
  return /^#[0-9a-f]{6}$/i.test(hex.trim()) ? parseColor(hex.trim()) : null;
}

/** HEX, RGB, HSL and OKLCH strings for a picked color (HEX in upper case). */
export function describe(hex: string): Described | null {
  const c = parseHex(hex);
  if (!c) return null;
  const all = Object.fromEntries(formatAll(c).map((f) => [f.key, f.value]));
  return { hex: hex.trim().toUpperCase(), rgb: all.rgb, hsl: all.hsl, oklch: all.oklch };
}

/** Contrast of the color used as text on white and on black (or the reverse; the ratio is symmetric). */
export function contrastRows(hex: string): ContrastRow[] {
  const c = parseHex(hex);
  if (!c) return [];
  return [
    { against: "#FFFFFF", ref: WHITE },
    { against: "#000000", ref: BLACK },
  ].map(({ against, ref }) => {
    const ratio = contrastRatio(c, ref);
    const ok = checks(ratio);
    return { against, ratio: formatRatio(ratio), level: ok.aaaNormal ? "AAA" : ok.aaNormal ? "AA" : "", large: ok.aaLarge };
  });
}

/** Black or white, whichever reads better on top of the color. */
export function readableOn(hex: string): "#000000" | "#FFFFFF" {
  const c = parseHex(hex);
  if (!c) return "#000000";
  return contrastRatio(c, WHITE) >= contrastRatio(c, BLACK) ? "#FFFFFF" : "#000000";
}

/** Keep history sane when it comes from storage: valid colors only, newest first, capped. */
export function cleanHistory(list: readonly ColorEntry[] | null | undefined, max = 50): ColorEntry[] {
  const seen = new Set<string>();
  const out: ColorEntry[] = [];
  for (const e of list ?? []) {
    if (!e || !parseHex(e.hex)) continue;
    const hex = e.hex.toUpperCase();
    if (seen.has(hex)) continue;
    seen.add(hex);
    out.push({ hex, at: Number(e.at) || 0 });
    if (out.length === max) break;
  }
  return out;
}
