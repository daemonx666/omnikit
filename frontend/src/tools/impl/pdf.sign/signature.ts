// Helpers that turn drawing or text into a transparent PNG for the signature.

export interface Bounds {
  x: number;
  y: number;
  w: number;
  h: number;
}

/** Bounding box of pixels whose alpha is above `threshold`, or null when the image is empty. */
export function alphaBounds(data: ArrayLike<number>, width: number, height: number, threshold = 8): Bounds | null {
  let x0 = width;
  let y0 = height;
  let x1 = -1;
  let y1 = -1;
  for (let y = 0; y < height; y++) {
    for (let x = 0; x < width; x++) {
      if (data[(y * width + x) * 4 + 3] > threshold) {
        if (x < x0) x0 = x;
        if (x > x1) x1 = x;
        if (y < y0) y0 = y;
        if (y > y1) y1 = y;
      }
    }
  }
  return x1 < 0 ? null : { x: x0, y: y0, w: x1 - x0 + 1, h: y1 - y0 + 1 };
}

export interface Picture {
  dataUrl: string;
  w: number;
  h: number;
}

/** Crop a canvas to its drawn pixels (plus padding) and return it as a PNG data URL. Null when empty. */
export function trimCanvas(canvas: HTMLCanvasElement, pad = 4): Picture | null {
  const ctx = canvas.getContext("2d");
  if (!ctx) return null;
  const img = ctx.getImageData(0, 0, canvas.width, canvas.height);
  const b = alphaBounds(img.data, canvas.width, canvas.height);
  if (!b) return null;
  const x = Math.max(0, b.x - pad);
  const y = Math.max(0, b.y - pad);
  const w = Math.min(canvas.width - x, b.w + 2 * pad);
  const h = Math.min(canvas.height - y, b.h + 2 * pad);
  const out = document.createElement("canvas");
  out.width = w;
  out.height = h;
  out.getContext("2d")!.drawImage(canvas, x, y, w, h, 0, 0, w, h);
  return { dataUrl: out.toDataURL("image/png"), w, h };
}

/** Render text with a CSS font into a transparent picture. */
export function textPicture(text: string, fontFamily: string, color: string, sizePx = 96, italic = false): Picture | null {
  const line = text.trim();
  if (!line) return null;
  const font = `${italic ? "italic " : ""}${sizePx}px ${fontFamily}`;
  const probe = document.createElement("canvas").getContext("2d")!;
  probe.font = font;
  const width = Math.ceil(probe.measureText(line).width) + sizePx;
  const canvas = document.createElement("canvas");
  canvas.width = Math.min(width, 8000);
  canvas.height = Math.ceil(sizePx * 1.8);
  const ctx = canvas.getContext("2d")!;
  ctx.font = font;
  ctx.fillStyle = color;
  ctx.textBaseline = "alphabetic";
  ctx.fillText(line, sizePx / 2, sizePx * 1.2);
  return trimCanvas(canvas, 6);
}

/** Today's date as YYYY-MM-DD in local time. */
export function todayISO(now = new Date()): string {
  const p = (n: number) => String(n).padStart(2, "0");
  return `${now.getFullYear()}-${p(now.getMonth() + 1)}-${p(now.getDate())}`;
}

/** Pen colours for drawing. */
export const PEN_COLORS = ["#111111", "#1f3fbf", "#b3261e"] as const;

/** Signature fonts to try, in preference order; the browser falls back to cursive. */
export const SIGNATURE_FONTS = [
  { id: "script", css: `"Snell Roundhand", "Segoe Script", "Brush Script MT", "Apple Chancery", cursive` },
  { id: "chancery", css: `"Apple Chancery", "Lucida Calligraphy", "Zapfino", cursive` },
  { id: "hand", css: `"Bradley Hand", "Segoe Print", "Comic Sans MS", cursive` },
  { id: "sans", css: `system-ui, "PingFang SC", "Microsoft YaHei", sans-serif` },
] as const;
