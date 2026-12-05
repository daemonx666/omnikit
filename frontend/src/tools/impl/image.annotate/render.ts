// Canvas drawing for the annotator (browser only; the geometry lives in annotate.ts).
import { arrowHead, boxBlur, clampBox, pixelate, unitFor, type Shape } from "./annotate";

const FONT = `system-ui, -apple-system, "Segoe UI", "PingFang SC", "Microsoft YaHei", sans-serif`;

export const textSize = (s: { width: number }, unit: number) => (14 + s.width * 3) * unit;

function drawShape(ctx: CanvasRenderingContext2D, s: Shape, unit: number) {
  const lw = Math.max(1, s.width * unit);
  ctx.save();
  ctx.lineWidth = lw;
  ctx.lineCap = "round";
  ctx.lineJoin = "round";
  ctx.strokeStyle = s.color;
  ctx.fillStyle = s.color;
  switch (s.kind) {
    case "line":
      ctx.beginPath();
      ctx.moveTo(s.x1, s.y1);
      ctx.lineTo(s.x2, s.y2);
      ctx.stroke();
      break;
    case "arrow": {
      const head = lw * 4 + 6 * unit;
      const [a, b] = arrowHead(s.x1, s.y1, s.x2, s.y2, head);
      // Stop the shaft inside the head so the tip stays sharp.
      const mx = (a[0] + b[0]) / 2;
      const my = (a[1] + b[1]) / 2;
      ctx.beginPath();
      ctx.moveTo(s.x1, s.y1);
      ctx.lineTo(mx, my);
      ctx.stroke();
      ctx.beginPath();
      ctx.moveTo(s.x2, s.y2);
      ctx.lineTo(a[0], a[1]);
      ctx.lineTo(b[0], b[1]);
      ctx.closePath();
      ctx.fill();
      break;
    }
    case "rect":
      ctx.strokeRect(s.x, s.y, s.w, s.h);
      break;
    case "ellipse":
      ctx.beginPath();
      ctx.ellipse(s.x + s.w / 2, s.y + s.h / 2, Math.max(0.5, s.w / 2), Math.max(0.5, s.h / 2), 0, 0, Math.PI * 2);
      ctx.stroke();
      break;
    case "highlight":
      ctx.globalCompositeOperation = "multiply";
      ctx.globalAlpha = 0.6;
      ctx.fillRect(s.x, s.y, s.w, s.h);
      break;
    case "pen":
      ctx.beginPath();
      s.points.forEach(([x, y], i) => (i ? ctx.lineTo(x, y) : ctx.moveTo(x, y)));
      if (s.points.length === 1) ctx.lineTo(s.points[0][0] + 0.01, s.points[0][1]);
      ctx.stroke();
      break;
    case "text": {
      const size = textSize(s, unit);
      ctx.font = `600 ${size}px ${FONT}`;
      ctx.textBaseline = "top";
      s.text.split("\n").forEach((line, i) => ctx.fillText(line, s.x, s.y + i * size * 1.25));
      break;
    }
    case "badge": {
      const r = (10 + s.width * 2) * unit;
      ctx.beginPath();
      ctx.arc(s.x, s.y, r, 0, Math.PI * 2);
      ctx.fill();
      ctx.lineWidth = Math.max(1, unit * 1.5);
      ctx.strokeStyle = "#fff";
      ctx.stroke();
      ctx.fillStyle = "#fff";
      ctx.font = `700 ${r * 1.15}px ${FONT}`;
      ctx.textAlign = "center";
      ctx.textBaseline = "middle";
      ctx.fillText(String(s.n), s.x, s.y + r * 0.05);
      break;
    }
    case "mosaic":
    case "blur": {
      const box = clampBox(s, ctx.canvas.width, ctx.canvas.height);
      if (!box) break;
      const data = ctx.getImageData(box.x, box.y, box.w, box.h);
      const size = (6 + s.width * 2) * unit;
      if (s.kind === "mosaic") pixelate(data, size);
      else boxBlur(data, size / 2);
      ctx.putImageData(data, box.x, box.y);
      break;
    }
  }
  ctx.restore();
}

/** Draw the base image and every shape (plus an optional in-progress one) onto ctx. */
export function render(ctx: CanvasRenderingContext2D, base: CanvasImageSource, shapes: readonly Shape[], draft?: Shape | null) {
  const { width: W, height: H } = ctx.canvas;
  ctx.clearRect(0, 0, W, H);
  ctx.drawImage(base, 0, 0);
  const unit = unitFor(W, H);
  for (const s of shapes) drawShape(ctx, s, unit);
  if (draft) drawShape(ctx, draft, unit);
}
