// Pure helpers for the screenshot tool and its overlay / pin float windows.

export interface CaptureInfo {
  path: string;
  width: number;
  height: number;
  /** Unix milliseconds. */
  at: number;
}

/** Newest first, no duplicate paths, at most `max` items. */
export function addRecent(list: readonly CaptureInfo[], item: CaptureInfo, max = 12): CaptureInfo[] {
  return [item, ...list.filter((c) => c.path !== item.path)].slice(0, max);
}

const p2 = (n: number) => String(n).padStart(2, "0");

/** "screenshot-20261205-143007.png" in local time. */
export function captureFileName(at: number): string {
  const d = new Date(at);
  const date = `${d.getFullYear()}${p2(d.getMonth() + 1)}${p2(d.getDate())}`;
  const time = `${p2(d.getHours())}${p2(d.getMinutes())}${p2(d.getSeconds())}`;
  return `screenshot-${date}-${time}.png`;
}

export interface Rect {
  x: number;
  y: number;
  w: number;
  h: number;
}

/** Rectangle between two corners, any order. */
export function rectBetween(x0: number, y0: number, x1: number, y1: number): Rect {
  return { x: Math.min(x0, x1), y: Math.min(y0, y1), w: Math.abs(x1 - x0), h: Math.abs(y1 - y0) };
}

/** Keep a rectangle inside 0..W × 0..H. Returns null when nothing is left. */
export function clampRect(r: Rect, W: number, H: number): Rect | null {
  const x0 = Math.max(0, r.x);
  const y0 = Math.max(0, r.y);
  const x1 = Math.min(W, r.x + r.w);
  const y1 = Math.min(H, r.y + r.h);
  return x1 > x0 && y1 > y0 ? { x: x0, y: y0, w: x1 - x0, h: y1 - y0 } : null;
}

/** A rectangle in CSS pixels of a box W×H as fractions (0..1) of that box; this is what Go expects. */
export function toFractions(r: Rect, W: number, H: number): [number, number, number, number] {
  if (W <= 0 || H <= 0) return [0, 0, 0, 0];
  const f = (v: number, d: number) => Math.min(1, Math.max(0, v / d));
  return [f(r.x, W), f(r.y, H), f(r.x + r.w, W), f(r.y + r.h, H)];
}

/** Size in image pixels of a selection made in CSS pixels over an image shown stretched to W×H. */
export function selectionPixels(r: Rect, W: number, H: number, imgW: number, imgH: number): { w: number; h: number } {
  if (W <= 0 || H <= 0) return { w: 0, h: 0 };
  return { w: Math.max(1, Math.round((r.w / W) * imgW)), h: Math.max(1, Math.round((r.h / H) * imgH)) };
}

/**
 * The square of image pixels (side `n`, odd) the loupe shows around the cursor at
 * (fx, fy) (fractions of the overlay). The source square may reach beyond the image;
 * the loupe fills those pixels with the edge color or leaves them empty.
 */
export function loupeSource(fx: number, fy: number, imgW: number, imgH: number, n = 11): { x: number; y: number; n: number; cx: number; cy: number } {
  const cx = Math.min(imgW - 1, Math.max(0, Math.floor(fx * imgW)));
  const cy = Math.min(imgH - 1, Math.max(0, Math.floor(fy * imgH)));
  const half = Math.floor(n / 2);
  return { x: cx - half, y: cy - half, n, cx, cy };
}

/** Where to put a loupe of `size` px near the cursor so it stays inside the screen (flips at the edges). */
export function loupePlacement(px: number, py: number, W: number, H: number, size: number, gap = 18): { left: number; top: number } {
  let left = px + gap;
  let top = py + gap;
  if (left + size > W) left = px - gap - size;
  if (top + size > H) top = py - gap - size;
  return { left: Math.max(0, left), top: Math.max(0, top) };
}

export function toHexRgb(r: number, g: number, b: number): string {
  const h = (v: number) => Math.min(255, Math.max(0, Math.round(v))).toString(16).padStart(2, "0");
  return `#${h(r)}${h(g)}${h(b)}`.toUpperCase();
}
