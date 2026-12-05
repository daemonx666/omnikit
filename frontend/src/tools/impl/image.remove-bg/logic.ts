// Pure pre/post-processing for the ONNX background remover. No DOM, no onnxruntime: unit-tested.

export interface ModelSpec {
  /** Square input side the model was trained with. */
  size: number;
  mean: [number, number, number];
  std: [number, number, number];
}

/** Preprocessing per model, from the original projects / rembg (RGB, x / max(x), then (x - mean) / std). */
export const MODEL_SPECS: Record<string, ModelSpec> = {
  "isnet-general-use": { size: 1024, mean: [0.5, 0.5, 0.5], std: [1, 1, 1] },
  u2netp: { size: 320, mean: [0.485, 0.456, 0.406], std: [0.229, 0.224, 0.225] },
};

/** RGBA pixels (already resized to size×size) → CHW float tensor data. */
export function preprocess(rgba: ArrayLike<number>, size: number, mean: ModelSpec["mean"], std: ModelSpec["std"]): Float32Array {
  const n = size * size;
  let max = 0;
  for (let i = 0; i < n; i++) {
    const m = Math.max(rgba[i * 4], rgba[i * 4 + 1], rgba[i * 4 + 2]);
    if (m > max) max = m;
  }
  const scale = 1 / Math.max(max, 1e-6);
  const out = new Float32Array(3 * n);
  for (let i = 0; i < n; i++) {
    for (let c = 0; c < 3; c++) out[c * n + i] = (rgba[i * 4 + c] * scale - mean[c]) / std[c];
  }
  return out;
}

/** Model output (probabilities or logits-like values) → 0..255 alpha by min-max normalization. */
export function maskFromOutput(data: ArrayLike<number>, n: number): Uint8Array {
  let lo = Infinity;
  let hi = -Infinity;
  for (let i = 0; i < n; i++) {
    const v = data[i];
    if (v < lo) lo = v;
    if (v > hi) hi = v;
  }
  const out = new Uint8Array(n);
  const range = hi - lo;
  if (!(range > 1e-9)) return out; // flat output: nothing found
  for (let i = 0; i < n; i++) out[i] = Math.round(((data[i] - lo) / range) * 255);
  return out;
}

/** Smoothstep between lo and hi (0..1): removes faint noise and fully keeps the confident core. */
export function refineAlpha(alpha: Uint8Array | Uint8ClampedArray, lo = 0.05, hi = 0.95): void {
  const a = lo * 255;
  const b = hi * 255;
  for (let i = 0; i < alpha.length; i++) {
    const t = Math.min(1, Math.max(0, (alpha[i] - a) / (b - a)));
    alpha[i] = Math.round(t * t * (3 - 2 * t) * 255);
  }
}

/** Multiply the alpha channel of RGBA pixels by a mask of the same pixel count. */
export function applyAlpha(rgba: Uint8ClampedArray, mask: ArrayLike<number>): void {
  const n = mask.length;
  if (rgba.length !== n * 4) throw new Error("mask size does not match the image");
  for (let i = 0; i < n; i++) rgba[i * 4 + 3] = Math.round((rgba[i * 4 + 3] * mask[i]) / 255);
}

export interface Rect {
  x: number;
  y: number;
  w: number;
  h: number;
}

/** Bounding box of pixels with alpha > thresh, or null if there are none. */
export function alphaBounds(rgba: ArrayLike<number>, w: number, h: number, thresh = 8): Rect | null {
  let x0 = w;
  let y0 = h;
  let x1 = -1;
  let y1 = -1;
  for (let y = 0; y < h; y++) {
    for (let x = 0; x < w; x++) {
      if (rgba[(y * w + x) * 4 + 3] > thresh) {
        if (x < x0) x0 = x;
        if (x > x1) x1 = x;
        if (y < y0) y0 = y;
        y1 = y;
      }
    }
  }
  return x1 < 0 ? null : { x: x0, y: y0, w: x1 - x0 + 1, h: y1 - y0 + 1 };
}

/** "#rrggbb" → [r,g,b], or null when the text is not a color. */
export function parseHex(s: string): [number, number, number] | null {
  const m = /^#([0-9a-f]{2})([0-9a-f]{2})([0-9a-f]{2})$/i.exec(s.trim());
  return m ? [parseInt(m[1], 16), parseInt(m[2], 16), parseInt(m[3], 16)] : null;
}

/** Composite RGBA pixels over a solid color in place; the result is fully opaque. */
export function flattenOnColor(rgba: Uint8ClampedArray, color: [number, number, number]): void {
  for (let i = 0; i < rgba.length; i += 4) {
    const a = rgba[i + 3] / 255;
    for (let c = 0; c < 3; c++) rgba[i + c] = Math.round(rgba[i + c] * a + color[c] * (1 - a));
    rgba[i + 3] = 255;
  }
}

/** Fill color for the output: null keeps transparency (PNG only); JPEG without a color gets white. */
export function fillFor(background: string, format: "png" | "jpg"): [number, number, number] | null {
  const c = parseHex(background);
  if (c) return c;
  return format === "jpg" ? [255, 255, 255] : null;
}

export function bytesToBase64(bytes: Uint8Array): string {
  let s = "";
  for (let i = 0; i < bytes.length; i += 0x8000) s += String.fromCharCode(...bytes.subarray(i, i + 0x8000));
  return btoa(s);
}
