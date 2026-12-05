import { computeLayout, maxPageHeight, type Layout, type LayoutInput, type Page } from "./layout";

export type ThemeId = "light" | "dark" | "paper" | "gradient";
export const THEME_IDS: ThemeId[] = ["light", "dark", "paper", "gradient"];

interface Theme {
  /** Page background: a color, or two gradient stops. */
  bg: string | [string, string];
  /** Rounded card drawn on top of the background (gradient theme) and its inset. */
  card?: string;
  border?: string;
  text: string;
  title: string;
  muted: string;
  family: string;
}

const SANS = '-apple-system, BlinkMacSystemFont, "PingFang SC", "Hiragino Sans GB", "Microsoft YaHei", "Noto Sans CJK SC", "Segoe UI", sans-serif';
const SERIF = '"Songti SC", "Noto Serif CJK SC", "SimSun", Georgia, "Times New Roman", serif';

export const THEMES: Record<ThemeId, Theme> = {
  light: { bg: "#ffffff", text: "#2b2b2b", title: "#111111", muted: "#9a9a9a", family: SANS },
  dark: { bg: "#1c1c1e", text: "#d8d8dc", title: "#ffffff", muted: "#7c7c82", family: SANS },
  paper: { bg: "#f4ecd8", border: "#d9ccae", text: "#3b3224", title: "#2a2218", muted: "#9b8d72", family: SERIF },
  gradient: { bg: ["#667eea", "#764ba2"], card: "rgba(255,255,255,0.94)", text: "#232733", title: "#12141c", muted: "#8a8fa0", family: SANS },
};

export interface RenderSettings {
  width: number;
  fontSize: number;
  /** Line height as a multiple of the font size. */
  lineHeight: number;
  padding: number;
  theme: ThemeId;
  title: string;
  footer: string;
}

/** Export pixel ratio: 2 keeps text sharp on high-density screens. */
export const EXPORT_PIXEL_RATIO = 2;

const font = (size: number, weight: number, family: string) => `${weight} ${size}px ${family}`;

export function sizes(s: RenderSettings) {
  const title = Math.round(s.fontSize * 1.45);
  const footer = Math.max(12, Math.round(s.fontSize * 0.6));
  return {
    title,
    titleLine: Math.round(title * 1.4),
    body: s.fontSize,
    bodyLine: Math.round(s.fontSize * s.lineHeight),
    footer,
    footerLine: Math.round(footer * 1.5),
    gap: Math.round(s.fontSize * 1),
  };
}

function measurer(ctx: CanvasRenderingContext2D, f: string) {
  return (text: string) => {
    ctx.font = f;
    return ctx.measureText(text).width;
  };
}

export function layoutFor(ctx: CanvasRenderingContext2D, text: string, s: RenderSettings, pixelRatio = EXPORT_PIXEL_RATIO): Layout {
  const sz = sizes(s);
  const th = THEMES[s.theme];
  const input: LayoutInput = {
    text,
    title: s.title,
    footer: s.footer,
    width: s.width,
    // the gradient card sits inside the padding, so give text a little more room from the card edge
    padding: s.padding,
    body: { measure: measurer(ctx, font(sz.body, 400, th.family)), lineHeight: sz.bodyLine },
    titleStyle: { measure: measurer(ctx, font(sz.title, 700, th.family)), lineHeight: sz.titleLine },
    footerStyle: { measure: measurer(ctx, font(sz.footer, 400, th.family)), lineHeight: sz.footerLine },
    gap: sz.gap,
    maxPageHeight: maxPageHeight(pixelRatio),
    minHeight: Math.round(s.width * 0.5),
  };
  return computeLayout(input);
}

function roundedRect(ctx: CanvasRenderingContext2D, x: number, y: number, w: number, h: number, r: number) {
  ctx.beginPath();
  ctx.moveTo(x + r, y);
  ctx.arcTo(x + w, y, x + w, y + h, r);
  ctx.arcTo(x + w, y + h, x, y + h, r);
  ctx.arcTo(x, y + h, x, y, r);
  ctx.arcTo(x, y, x + w, y, r);
  ctx.closePath();
}

/** Draw one page onto `canvas`, sizing the canvas to `width * pixelRatio`. */
export function drawPage(canvas: HTMLCanvasElement, page: Page, width: number, s: RenderSettings, pixelRatio: number): void {
  const th = THEMES[s.theme];
  const sz = sizes(s);
  canvas.width = Math.round(width * pixelRatio);
  canvas.height = Math.round(page.height * pixelRatio);
  const ctx = canvas.getContext("2d");
  if (!ctx) throw new Error("Canvas 2D is not available");
  ctx.setTransform(pixelRatio, 0, 0, pixelRatio, 0, 0);

  // background
  if (Array.isArray(th.bg)) {
    const g = ctx.createLinearGradient(0, 0, width, page.height);
    g.addColorStop(0, th.bg[0]);
    g.addColorStop(1, th.bg[1]);
    ctx.fillStyle = g;
  } else ctx.fillStyle = th.bg;
  ctx.fillRect(0, 0, width, page.height);
  if (th.card) {
    const m = Math.round(s.padding * 0.35);
    ctx.fillStyle = th.card;
    roundedRect(ctx, m, m, width - 2 * m, page.height - 2 * m, Math.round(s.padding * 0.3));
    ctx.fill();
  }
  if (th.border) {
    const m = Math.round(s.padding * 0.3);
    ctx.strokeStyle = th.border;
    ctx.lineWidth = 2;
    ctx.strokeRect(m, m, width - 2 * m, page.height - 2 * m);
  }

  ctx.textBaseline = "middle";
  ctx.textAlign = "left";
  const x = s.padding;

  ctx.font = font(sz.title, 700, th.family);
  ctx.fillStyle = th.title;
  page.titleLines.forEach((l, i) => ctx.fillText(l, x, page.titleTop + (i + 0.5) * sz.titleLine));

  ctx.font = font(sz.body, 400, th.family);
  ctx.fillStyle = th.text;
  page.bodyLines.forEach((l, i) => l && ctx.fillText(l, x, page.bodyTop + (i + 0.5) * sz.bodyLine));

  if (page.footerLines.length) {
    ctx.strokeStyle = th.muted;
    ctx.globalAlpha = 0.35;
    ctx.lineWidth = 1;
    ctx.beginPath();
    const ry = page.footerTop - sz.gap / 2;
    ctx.moveTo(x, ry);
    ctx.lineTo(width - x, ry);
    ctx.stroke();
    ctx.globalAlpha = 1;
    ctx.font = font(sz.footer, 400, th.family);
    ctx.fillStyle = th.muted;
    ctx.textAlign = "center";
    page.footerLines.forEach((l, i) => ctx.fillText(l, width / 2, page.footerTop + (i + 0.5) * sz.footerLine));
  }
}
