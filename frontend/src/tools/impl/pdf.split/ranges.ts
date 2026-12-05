// Page range syntax shared by the PDF tools: "1-3,5,8-" (the Go side parses the same syntax).
//   5 → page 5   3-7 → pages 3 to 7   8- → page 8 to the end   -4 → pages 1 to 4

export interface PageRange {
  from: number;
  to: number;
}

export type RangeError = "empty" | "invalid" | "zero" | "backwards" | "beyond";

export type RangeResult = { ok: true; ranges: PageRange[] } | { ok: false; error: RangeError; token: string };

/**
 * Parse a page range list. With `total` pages are checked against the document;
 * without it only the syntax is checked ("8-" then stands for 8..Infinity).
 */
export function parseRanges(spec: string, total?: number): RangeResult {
  const items = spec.split(/[,;，；、]/);
  const ranges: PageRange[] = [];
  const fail = (error: RangeError, token: string): RangeResult => ({ ok: false, error, token: token.trim() });
  const last = total ?? Number.POSITIVE_INFINITY;
  for (const raw of items) {
    const tok = raw.replace(/\s+/g, "").replace(/[–—－~～]/g, "-");
    if (!tok) continue;
    const num = (s: string) => (/^\d+$/.test(s) ? Number(s) : NaN);
    let from: number;
    let to: number;
    const i = tok.indexOf("-");
    if (i < 0) {
      from = to = num(tok);
      if (Number.isNaN(from)) return fail("invalid", raw);
    } else {
      const a = tok.slice(0, i);
      const b = tok.slice(i + 1);
      if (b.includes("-") || (!a && !b)) return fail("invalid", raw);
      from = a ? num(a) : 1;
      to = b ? num(b) : last;
      if (Number.isNaN(from) || Number.isNaN(to)) return fail("invalid", raw);
    }
    if (from < 1 || to < 1) return fail("zero", raw);
    if (from > to) return fail("backwards", raw);
    if (to > last || from > last) return fail("beyond", raw);
    ranges.push({ from, to });
  }
  if (!ranges.length) return fail("empty", spec);
  return { ok: true, ranges };
}

/** Pages of the ranges in order, each once. Needs a finite `total` when a range is open-ended. */
export function expandPages(ranges: PageRange[], total: number): number[] {
  const seen = new Set<number>();
  const out: number[] = [];
  for (const r of ranges) {
    for (let p = r.from; p <= Math.min(r.to, total); p++) {
      if (!seen.has(p)) {
        seen.add(p);
        out.push(p);
      }
    }
  }
  return out;
}
