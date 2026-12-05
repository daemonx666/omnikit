import { breakLines, type Measure } from "./linebreak";

export interface TextStyle {
  measure: Measure;
  /** Line box height in px. */
  lineHeight: number;
}

export interface LayoutInput {
  text: string;
  title: string;
  footer: string;
  /** Image width in CSS px. */
  width: number;
  padding: number;
  body: TextStyle;
  titleStyle: TextStyle;
  footerStyle: TextStyle;
  /** Gap between title and body, and between body and footer. */
  gap: number;
  /** Tallest page in CSS px (canvas limit / pixel ratio). */
  maxPageHeight: number;
  /** Short texts are padded to at least this height. */
  minHeight?: number;
}

export interface Page {
  height: number;
  titleLines: string[];
  bodyLines: string[];
  footerLines: string[];
  /** Top of each block, in px from the top of the page. */
  titleTop: number;
  bodyTop: number;
  footerTop: number;
}

export interface Layout {
  width: number;
  pages: Page[];
  /** A page is taller than the limit (a title or footer that alone does not fit). */
  overflow: boolean;
}

/** Longest edge of a canvas that works in every engine we run on. */
export const MAX_CANVAS_PX = 16000;

export function maxPageHeight(pixelRatio: number): number {
  return Math.floor(MAX_CANVAS_PX / pixelRatio);
}

/** Lay text out into one or more pages (each page is one image). */
export function computeLayout(i: LayoutInput): Layout {
  const inner = Math.max(1, i.width - 2 * i.padding);
  const titleLines = i.title.trim() ? breakLines(i.title.trim(), inner, i.titleStyle.measure) : [];
  const footerLines = i.footer.trim() ? breakLines(i.footer.trim(), inner, i.footerStyle.measure) : [];
  const body = breakLines(i.text, inner, i.body.measure);

  const titleBlock = titleLines.length ? titleLines.length * i.titleStyle.lineHeight + i.gap : 0;
  const footerBlock = footerLines.length ? footerLines.length * i.footerStyle.lineHeight + i.gap : 0;
  const lh = i.body.lineHeight;
  const chrome = 2 * i.padding + footerBlock;
  const capacity = (first: boolean) => Math.max(1, Math.floor((i.maxPageHeight - chrome - (first ? titleBlock : 0)) / lh));

  // Split the body into pages at line boundaries.
  const chunks: string[][] = [];
  let pos = 0;
  do {
    const n = capacity(chunks.length === 0);
    let chunk = body.slice(pos, pos + n);
    pos += chunk.length;
    if (chunks.length > 0) {
      while (chunk.length && chunk[0] === "") chunk = chunk.slice(1); // no blank lines at the top of a continuation page
    }
    while (chunk.length > 1 && chunk[chunk.length - 1] === "" && pos < body.length) chunk = chunk.slice(0, -1);
    chunks.push(chunk);
  } while (pos < body.length);
  // trailing blank-only page
  while (chunks.length > 1 && chunks[chunks.length - 1].every((l) => l === "")) chunks.pop();

  let overflow = false;
  const pages = chunks.map((bodyLines, idx) => {
    const first = idx === 0;
    const titleTop = i.padding;
    const bodyTop = i.padding + (first ? titleBlock : 0);
    let height = bodyTop + bodyLines.length * lh + footerBlock + i.padding;
    height = Math.max(height, i.minHeight ?? 0);
    if (height > i.maxPageHeight) overflow = true;
    return {
      height,
      titleLines: first ? titleLines : [],
      bodyLines,
      footerLines,
      titleTop,
      bodyTop,
      // footer sits at the bottom of the page
      footerTop: height - i.padding - footerLines.length * i.footerStyle.lineHeight,
    };
  });
  return { width: i.width, pages, overflow };
}
