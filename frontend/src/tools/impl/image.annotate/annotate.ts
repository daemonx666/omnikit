// Pure logic for the screenshot annotator: shapes, undo history, pixel effects.

export type ToolId = "arrow" | "rect" | "ellipse" | "line" | "pen" | "text" | "badge" | "mosaic" | "blur" | "highlight";

interface Base {
  color: string;
  /** Stroke width in "steps" (1..12); scaled by the image size when drawn. */
  width: number;
}
export interface Segment extends Base {
  kind: "arrow" | "line";
  x1: number;
  y1: number;
  x2: number;
  y2: number;
}
export interface Box extends Base {
  kind: "rect" | "ellipse" | "mosaic" | "blur" | "highlight";
  x: number;
  y: number;
  w: number;
  h: number;
}
export interface Pen extends Base {
  kind: "pen";
  points: [number, number][];
}
export interface Text extends Base {
  kind: "text";
  x: number;
  y: number;
  text: string;
}
export interface Badge extends Base {
  kind: "badge";
  x: number;
  y: number;
  n: number;
}
export type Shape = Segment | Box | Pen | Text | Badge;

/** Drawing scale: strokes and text grow with big screenshots (about 1 at 1000 px). */
export const unitFor = (W: number, H: number) => Math.max(1, Math.max(W, H) / 1000);

/** Next number for a step badge: one more than the highest on the canvas. */
export function nextBadge(shapes: readonly Shape[]): number {
  let n = 0;
  for (const s of shapes) if (s.kind === "badge") n = Math.max(n, s.n);
  return n + 1;
}

/** Normalised rectangle (positive width/height) from two corner points. */
export function rectFrom(x1: number, y1: number, x2: number, y2: number) {
  return { x: Math.min(x1, x2), y: Math.min(y1, y2), w: Math.abs(x2 - x1), h: Math.abs(y2 - y1) };
}

/** The two barbs of an arrow head at (x2, y2). */
export function arrowHead(x1: number, y1: number, x2: number, y2: number, size: number): [[number, number], [number, number]] {
  const a = Math.atan2(y2 - y1, x2 - x1);
  const spread = Math.PI / 7;
  return [
    [x2 - size * Math.cos(a - spread), y2 - size * Math.sin(a - spread)],
    [x2 - size * Math.cos(a + spread), y2 - size * Math.sin(a + spread)],
  ];
}

/** Is a finished shape big enough to keep (a click without dragging should not add a shape)? */
export function worthKeeping(s: Shape, minPx = 3): boolean {
  switch (s.kind) {
    case "arrow":
    case "line":
      return Math.hypot(s.x2 - s.x1, s.y2 - s.y1) >= minPx;
    case "rect":
    case "ellipse":
    case "mosaic":
    case "blur":
    case "highlight":
      return s.w >= minPx && s.h >= minPx;
    case "pen":
      return s.points.length >= 2;
    case "text":
      return s.text.trim().length > 0;
    default:
      return true;
  }
}

/** Undo/redo over immutable snapshots. */
export class History<T> {
  private past: T[] = [];
  private future: T[] = [];
  constructor(private cur: T) {}
  get value(): T {
    return this.cur;
  }
  get canUndo() {
    return this.past.length > 0;
  }
  get canRedo() {
    return this.future.length > 0;
  }
  push(next: T) {
    this.past.push(this.cur);
    this.cur = next;
    this.future = [];
  }
  undo(): T {
    const p = this.past.pop();
    if (p !== undefined) {
      this.future.push(this.cur);
      this.cur = p;
    }
    return this.cur;
  }
  redo(): T {
    const f = this.future.pop();
    if (f !== undefined) {
      this.past.push(this.cur);
      this.cur = f;
    }
    return this.cur;
  }
  reset(v: T) {
    this.past = [];
    this.future = [];
    this.cur = v;
  }
}

/** The part of ImageData the effects need (so they are testable without a canvas). */
export interface Pixels {
  data: Uint8ClampedArray;
  width: number;
  height: number;
}

/** Replace every block×block cell with its average colour. */
export function pixelate(img: Pixels, block: number): void {
  const b = Math.max(2, Math.round(block));
  const { data, width, height } = img;
  for (let by = 0; by < height; by += b) {
    for (let bx = 0; bx < width; bx += b) {
      const x1 = Math.min(bx + b, width);
      const y1 = Math.min(by + b, height);
      let r = 0;
      let g = 0;
      let bl = 0;
      let a = 0;
      let n = 0;
      for (let y = by; y < y1; y++) {
        for (let x = bx; x < x1; x++) {
          const i = (y * width + x) * 4;
          r += data[i];
          g += data[i + 1];
          bl += data[i + 2];
          a += data[i + 3];
          n++;
        }
      }
      r = Math.round(r / n);
      g = Math.round(g / n);
      bl = Math.round(bl / n);
      a = Math.round(a / n);
      for (let y = by; y < y1; y++) {
        for (let x = bx; x < x1; x++) {
          const i = (y * width + x) * 4;
          data[i] = r;
          data[i + 1] = g;
          data[i + 2] = bl;
          data[i + 3] = a;
        }
      }
    }
  }
}

/** Box blur (three passes approximate a Gaussian), edge pixels clamp. */
export function boxBlur(img: Pixels, radius: number, passes = 3): void {
  const r = Math.max(1, Math.round(radius));
  const { data, width, height } = img;
  if (width === 0 || height === 0) return;
  const tmp = new Uint8ClampedArray(data.length);
  const win = 2 * r + 1;
  for (let p = 0; p < passes; p++) {
    // horizontal: data -> tmp
    for (let y = 0; y < height; y++) {
      for (let c = 0; c < 4; c++) {
        let sum = 0;
        for (let k = -r; k <= r; k++) sum += data[(y * width + Math.min(width - 1, Math.max(0, k))) * 4 + c];
        for (let x = 0; x < width; x++) {
          tmp[(y * width + x) * 4 + c] = Math.round(sum / win);
          const add = Math.min(width - 1, x + r + 1);
          const sub = Math.max(0, x - r);
          sum += data[(y * width + add) * 4 + c] - data[(y * width + sub) * 4 + c];
        }
      }
    }
    // vertical: tmp -> data
    for (let x = 0; x < width; x++) {
      for (let c = 0; c < 4; c++) {
        let sum = 0;
        for (let k = -r; k <= r; k++) sum += tmp[(Math.min(height - 1, Math.max(0, k)) * width + x) * 4 + c];
        for (let y = 0; y < height; y++) {
          data[(y * width + x) * 4 + c] = Math.round(sum / win);
          const add = Math.min(height - 1, y + r + 1);
          const sub = Math.max(0, y - r);
          sum += tmp[(add * width + x) * 4 + c] - tmp[(sub * width + x) * 4 + c];
        }
      }
    }
  }
}

/** Clamp a float box to integer canvas bounds; null when nothing is left. */
export function clampBox(b: { x: number; y: number; w: number; h: number }, W: number, H: number) {
  const x0 = Math.max(0, Math.floor(b.x));
  const y0 = Math.max(0, Math.floor(b.y));
  const x1 = Math.min(W, Math.ceil(b.x + b.w));
  const y1 = Math.min(H, Math.ceil(b.y + b.h));
  return x1 > x0 && y1 > y0 ? { x: x0, y: y0, w: x1 - x0, h: y1 - y0 } : null;
}

/** "shot.png" → "shot-annotated.png"; always PNG. */
export function annotatedName(name: string): string {
  const stem = name.replace(/\.[^./\\]+$/, "") || "screenshot";
  return `${stem}-annotated.png`;
}
