export interface FindOptions {
  regex: boolean;
  caseSensitive: boolean;
  wholeWord: boolean;
  multiline: boolean;
}

export interface FindRequest {
  id: number;
  text: string;
  pattern: string;
  replacement: string;
  options: FindOptions;
  /** Highlight ranges are capped to keep the preview light. */
  maxRanges?: number;
}

export interface Range {
  start: number;
  end: number;
}

export type FindResult =
  | { id: number; ok: true; count: number; ranges: Range[]; truncated: boolean; replaced: string }
  | { id: number; ok: false; error: string };

export const MAX_RANGES = 3000;

export function escapeRegex(s: string): string {
  return s.replace(/[.*+?^${}()|[\]\\]/g, "\\$&");
}

/** Build a global RegExp from user input. Throws SyntaxError for an invalid pattern. */
export function buildRegex(pattern: string, o: FindOptions): RegExp {
  const flags = (o.caseSensitive ? "" : "i") + (o.multiline ? "m" : "") + "g";
  const source = o.regex ? pattern : escapeRegex(pattern);
  const make = (unicode: boolean) => {
    const word = unicode ? "[\\p{L}\\p{N}_]" : "\\w";
    const src = o.wholeWord ? `(?<!${word})(?:${source})(?!${word})` : source;
    return new RegExp(src, unicode ? flags + "u" : flags);
  };
  try {
    return make(true);
  } catch (e) {
    // Some legacy patterns (like \- or lone braces) are invalid in unicode mode but fine without it.
    if (!o.regex) throw e;
    return make(false);
  }
}

/** All matches (non-empty ones become highlight ranges, up to `maxRanges`). */
export function findMatches(text: string, re: RegExp, maxRanges = MAX_RANGES): { count: number; ranges: Range[]; truncated: boolean } {
  re.lastIndex = 0;
  const ranges: Range[] = [];
  let count = 0;
  let truncated = false;
  let m: RegExpExecArray | null;
  while ((m = re.exec(text))) {
    count++;
    if (m[0].length === 0) {
      re.lastIndex++; // avoid an endless loop on empty matches
      continue;
    }
    if (ranges.length < maxRanges) ranges.push({ start: m.index, end: m.index + m[0].length });
    else truncated = true;
  }
  return { count, ranges, truncated };
}

export function replaceAll(text: string, re: RegExp, replacement: string, o: FindOptions): string {
  re.lastIndex = 0;
  // Plain mode: the replacement is literal text, `$` has no special meaning.
  return o.regex ? text.replace(re, replacement) : text.replace(re, () => replacement);
}

/** The whole job; runs inside the worker (and directly in tests). */
export function runFind(req: FindRequest): FindResult {
  if (req.pattern === "") return { id: req.id, ok: true, count: 0, ranges: [], truncated: false, replaced: req.text };
  try {
    const re = buildRegex(req.pattern, req.options);
    const { count, ranges, truncated } = findMatches(req.text, re, req.maxRanges ?? MAX_RANGES);
    const replaced = replaceAll(req.text, re, req.replacement, req.options);
    return { id: req.id, ok: true, count, ranges, truncated, replaced };
  } catch (e) {
    return { id: req.id, ok: false, error: e instanceof Error ? e.message : String(e) };
  }
}

export interface Piece {
  text: string;
  hit: boolean;
}

/** Split text into plain and highlighted pieces for the preview. */
export function toPieces(text: string, ranges: Range[]): Piece[] {
  const out: Piece[] = [];
  let pos = 0;
  for (const r of ranges) {
    if (r.start > pos) out.push({ text: text.slice(pos, r.start), hit: false });
    out.push({ text: text.slice(r.start, r.end), hit: true });
    pos = r.end;
  }
  if (pos < text.length) out.push({ text: text.slice(pos), hit: false });
  return out;
}
