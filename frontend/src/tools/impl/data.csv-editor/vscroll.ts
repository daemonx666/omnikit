// Virtual scrolling maths for a table of millions of rows. The scroller holds a spacer whose height is capped
// (browsers fail on elements taller than ~10–30 million px); a sticky viewport shows only the visible rows.
// scrollTop is mapped linearly onto the row range, so the first and last row are always reachable.

export const MAX_SCROLL_HEIGHT = 10_000_000;

export interface VWindow {
  /** First row to render (includes overscan). */
  first: number;
  /** One past the last row to render. */
  end: number;
  /** translateY (px) for the rendered block so rows line up with the fractional scroll position. */
  offsetPx: number;
  /** Height of the scroll spacer (px). */
  contentHeight: number;
  /** Row position (fractional) at the top of the viewport. */
  rowPos: number;
}

export function contentHeight(total: number, rowH: number, viewportH: number): number {
  return Math.max(viewportH, Math.min(total * rowH, MAX_SCROLL_HEIGHT + viewportH));
}

export function virtualWindow(scrollTop: number, viewportH: number, total: number, rowH: number, overscan = 3): VWindow {
  const ch = contentHeight(total, rowH, viewportH);
  const maxScroll = Math.max(0, ch - viewportH);
  const viewRows = viewportH / rowH;
  const span = Math.max(0, total - viewRows);
  const rowPos = maxScroll > 0 ? Math.min(span, (Math.max(0, scrollTop) / maxScroll) * span) : 0;
  const base = Math.floor(rowPos);
  const first = Math.max(0, base - overscan);
  const end = Math.min(total, Math.ceil(rowPos + viewRows) + overscan);
  return { first, end, offsetPx: (first - rowPos) * rowH, contentHeight: ch, rowPos };
}

/** scrollTop that puts `row` at the top of the viewport. */
export function scrollTopForRow(row: number, viewportH: number, total: number, rowH: number): number {
  const ch = contentHeight(total, rowH, viewportH);
  const maxScroll = Math.max(0, ch - viewportH);
  const span = Math.max(0, total - viewportH / rowH);
  if (span <= 0 || maxScroll <= 0) return 0;
  return Math.max(0, Math.min(maxScroll, (row / span) * maxScroll));
}

/** Scroll so `row` is visible, moving as little as possible. Returns the new scrollTop. */
export function ensureRowVisible(row: number, scrollTop: number, viewportH: number, total: number, rowH: number): number {
  const w = virtualWindow(scrollTop, viewportH, total, rowH, 0);
  const viewRows = viewportH / rowH;
  if (row >= w.rowPos && row + 1 <= w.rowPos + viewRows) return scrollTop;
  if (row < w.rowPos) return scrollTopForRow(row, viewportH, total, rowH);
  return scrollTopForRow(row + 1 - viewRows, viewportH, total, rowH);
}

/** Chunk indexes (of `size` rows) covering rows [first, end). */
export function chunksFor(first: number, end: number, size: number): number[] {
  if (end <= first) return [];
  const out: number[] = [];
  for (let c = Math.floor(first / size); c <= Math.floor((end - 1) / size); c++) out.push(c);
  return out;
}
