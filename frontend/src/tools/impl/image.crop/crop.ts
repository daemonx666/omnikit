// Pure geometry for the crop tool. All numbers are image pixels.

export interface Rect {
  x: number;
  y: number;
  w: number;
  h: number;
}
export type Handle = "n" | "s" | "e" | "w" | "ne" | "nw" | "se" | "sw";

export const MIN_SIZE = 4;

export const fullRect = (W: number, H: number): Rect => ({ x: 0, y: 0, w: W, h: H });

/** Keep a rect inside the image with integer values and at least `min` size. */
export function clampRect(r: Rect, W: number, H: number, min = 1): Rect {
  const w = Math.min(W, Math.max(Math.min(min, W), Math.round(r.w)));
  const h = Math.min(H, Math.max(Math.min(min, H), Math.round(r.h)));
  const x = Math.min(W - w, Math.max(0, Math.round(r.x)));
  const y = Math.min(H - h, Math.max(0, Math.round(r.y)));
  return { x, y, w, h };
}

export function moveRect(r: Rect, dx: number, dy: number, W: number, H: number): Rect {
  return clampRect({ ...r, x: r.x + dx, y: r.y + dy }, W, H);
}

/** "16:9" → 1.777…; null for "free" or invalid input. */
export function parseRatio(s: string): number | null {
  const m = /^\s*(\d+(?:\.\d+)?)\s*[:：/xX]\s*(\d+(?:\.\d+)?)\s*$/.exec(s);
  if (!m) return null;
  const a = Number(m[1]);
  const b = Number(m[2]);
  return a > 0 && b > 0 ? a / b : null;
}

/** Largest rect with this ratio inside W×H, centred. */
export function fitRatioRect(W: number, H: number, ratio: number): Rect {
  let w = W;
  let h = W / ratio;
  if (h > H) {
    h = H;
    w = H * ratio;
  }
  return clampRect({ x: (W - w) / 2, y: (H - h) / 2, w, h }, W, H);
}

/** Resize `r` by dragging `handle` by (dx, dy). With a ratio the shape stays locked to it. */
export function resizeRect(r: Rect, handle: Handle, dx: number, dy: number, W: number, H: number, ratio: number | null, min = MIN_SIZE): Rect {
  let left = r.x;
  let top = r.y;
  let right = r.x + r.w;
  let bottom = r.y + r.h;
  const hasW = handle.includes("w");
  const hasE = handle.includes("e");
  const hasN = handle.includes("n");
  const hasS = handle.includes("s");

  if (!ratio) {
    if (hasW) left = Math.min(Math.max(0, left + dx), right - min);
    if (hasE) right = Math.max(Math.min(W, right + dx), left + min);
    if (hasN) top = Math.min(Math.max(0, top + dy), bottom - min);
    if (hasS) bottom = Math.max(Math.min(H, bottom + dy), top + min);
    return clampRect({ x: left, y: top, w: right - left, h: bottom - top }, W, H, min);
  }

  const corner = handle.length === 2;
  // Anchor = the opposite corner or edge centre that stays fixed.
  if (corner) {
    const ax = hasW ? right : left;
    const ay = hasN ? bottom : top;
    const maxW = Math.min(hasW ? ax : W - ax, (hasN ? ay : H - ay) * ratio);
    let w = (hasW ? right - (left + dx) : right + dx - left);
    w = Math.min(Math.max(w, min), Math.max(min, maxW));
    // Let vertical movement count too: take the larger of the two requests.
    let h2 = hasN ? bottom - (top + dy) : bottom + dy - top;
    h2 = Math.min(Math.max(h2, min / ratio), Math.max(min / ratio, maxW / ratio));
    if (h2 * ratio > w && Math.abs(dy) > Math.abs(dx)) w = Math.min(h2 * ratio, Math.max(min, maxW));
    const h = w / ratio;
    return clampRect({ x: hasW ? ax - w : ax, y: hasN ? ay - h : ay, w, h }, W, H, min);
  }
  if (hasE || hasW) {
    const ax = hasW ? right : left;
    const cy = r.y + r.h / 2;
    const maxW = Math.min(hasW ? ax : W - ax, 2 * Math.min(cy, H - cy) * ratio);
    let w = hasW ? right - (left + dx) : right + dx - left;
    w = Math.min(Math.max(w, min), Math.max(min, maxW));
    const h = w / ratio;
    return clampRect({ x: hasW ? ax - w : ax, y: cy - h / 2, w, h }, W, H, min);
  }
  const ay = hasN ? bottom : top;
  const cx = r.x + r.w / 2;
  const maxH = Math.min(hasN ? ay : H - ay, (2 * Math.min(cx, W - cx)) / ratio);
  let h = hasN ? bottom - (top + dy) : bottom + dy - top;
  h = Math.min(Math.max(h, min), Math.max(min, maxH));
  const w = h * ratio;
  return clampRect({ x: cx - w / 2, y: hasN ? ay - h : ay, w, h }, W, H, min);
}

/** Change the width of a selection, keeping the ratio when one is set. */
export function setWidth(r: Rect, w: number, W: number, H: number, ratio: number | null): Rect {
  w = Math.min(Math.max(1, Math.round(w)), W);
  if (!ratio) return clampRect({ ...r, w }, W, H);
  let h = Math.round(w / ratio);
  if (h > H) {
    h = H;
    w = Math.round(h * ratio);
  }
  return clampRect({ ...r, w, h }, W, H);
}

export function setHeight(r: Rect, h: number, W: number, H: number, ratio: number | null): Rect {
  h = Math.min(Math.max(1, Math.round(h)), H);
  if (!ratio) return clampRect({ ...r, h }, W, H);
  let w = Math.round(h * ratio);
  if (w > W) {
    w = W;
    h = Math.round(w / ratio);
  }
  return clampRect({ ...r, w, h }, W, H);
}

export type OutFormat = "png" | "jpeg" | "webp";

/** Output format/mime/extension for a file name; formats a canvas cannot write fall back to PNG. */
export function formatFor(name: string): OutFormat {
  const ext = name.split(".").pop()?.toLowerCase() ?? "";
  if (ext === "jpg" || ext === "jpeg") return "jpeg";
  if (ext === "webp") return "webp";
  return "png";
}
export const mimeOf = (f: OutFormat) => `image/${f}`;
export const extOf = (f: OutFormat) => (f === "jpeg" ? "jpg" : f);

/** "photo.heic" → "photo-cropped.png". */
export function outName(name: string, f: OutFormat, suffix = "-cropped"): string {
  const stem = name.replace(/\.[^./\\]+$/, "") || "image";
  return `${stem}${suffix}.${extOf(f)}`;
}
