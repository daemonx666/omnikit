/** Pure regex matching. Runs inside a Web Worker (see worker.ts) so a runaway pattern can be killed. */

export const FLAG_CHARS = ["g", "i", "m", "s", "u", "y"] as const;
export const MAX_MATCHES = 5000;

export interface GroupInfo {
  /** 1-based group number */
  n: number;
  name?: string;
  value: string | undefined;
  start?: number;
  end?: number;
}

export interface MatchInfo {
  index: number;
  end: number;
  value: string;
  groups: GroupInfo[];
}

export interface MatchRequest {
  pattern: string;
  flags: string;
  text: string;
  replacement: string;
}

export type MatchResponse =
  | { ok: true; matches: MatchInfo[]; truncated: boolean; replaced: string; groupNames: (string | undefined)[] }
  | { ok: false; error: string };

const hasIndices = (() => {
  try {
    return "hasIndices" in RegExp.prototype;
  } catch {
    return false;
  }
})();

/** Names of capture groups in order (undefined for unnamed), derived from the source. */
export function groupNamesOf(source: string): (string | undefined)[] {
  const names: (string | undefined)[] = [];
  let inClass = false;
  for (let i = 0; i < source.length; i++) {
    const c = source[i];
    if (c === "\\") {
      i++;
      continue;
    }
    if (inClass) {
      if (c === "]") inClass = false;
      continue;
    }
    if (c === "[") inClass = true;
    else if (c === "(") {
      if (source[i + 1] !== "?") names.push(undefined);
      else if (source[i + 2] === "<" && source[i + 3] !== "=" && source[i + 3] !== "!") {
        const end = source.indexOf(">", i + 3);
        if (end > 0) names.push(source.slice(i + 3, end));
      }
    }
  }
  return names;
}

export function cleanFlags(flags: string): string {
  return FLAG_CHARS.filter((f) => flags.includes(f)).join("");
}

export function runMatches(req: MatchRequest): MatchResponse {
  let re: RegExp;
  try {
    re = new RegExp(req.pattern, cleanFlags(req.flags) + (hasIndices ? "d" : ""));
  } catch (e) {
    return { ok: false, error: (e instanceof Error ? e.message : String(e)).replace(/^Invalid regular expression: /, "") };
  }
  const text = req.text;
  const names = groupNamesOf(req.pattern);
  const global = re.global || re.sticky;
  const matches: MatchInfo[] = [];
  let truncated = false;
  re.lastIndex = 0;
  for (;;) {
    const m = re.exec(text);
    if (!m) break;
    const indices = (m as RegExpExecArray & { indices?: ([number, number] | undefined)[] }).indices;
    const groups: GroupInfo[] = [];
    for (let n = 1; n < m.length; n++) {
      const ix = indices?.[n];
      groups.push({ n, name: names[n - 1], value: m[n], start: ix?.[0], end: ix?.[1] });
    }
    matches.push({ index: m.index, end: m.index + m[0].length, value: m[0], groups });
    if (!global) break;
    if (matches.length >= MAX_MATCHES) {
      truncated = true;
      break;
    }
    if (m[0] === "") {
      // advance past empty matches; by code point when the u flag is on
      const cp = re.unicode ? text.codePointAt(re.lastIndex) : undefined;
      re.lastIndex += cp !== undefined && cp > 0xffff ? 2 : 1;
      if (re.lastIndex > text.length) break;
    }
  }
  let replaced = "";
  try {
    const r2 = new RegExp(req.pattern, cleanFlags(req.flags));
    replaced = text.replace(r2, req.replacement);
  } catch {
    replaced = "";
  }
  return { ok: true, matches, truncated, replaced, groupNames: names };
}

export interface Segment {
  text: string;
  /** index into the matches array, or -1 for plain text */
  match: number;
}

/** Split text into plain and matched parts for highlighting. Zero-length matches produce no segment. */
export function segments(text: string, matches: MatchInfo[]): Segment[] {
  const out: Segment[] = [];
  let pos = 0;
  matches.forEach((m, i) => {
    if (m.end === m.index || m.index < pos) return;
    if (m.index > pos) out.push({ text: text.slice(pos, m.index), match: -1 });
    out.push({ text: text.slice(m.index, m.end), match: i });
    pos = m.end;
  });
  if (pos < text.length) out.push({ text: text.slice(pos), match: -1 });
  return out;
}

/** 1-based line and column of an offset. */
export function lineColumn(text: string, offset: number) {
  let line = 1;
  let last = -1;
  for (let i = text.indexOf("\n"); i !== -1 && i < offset; i = text.indexOf("\n", i + 1)) {
    line++;
    last = i;
  }
  return { line, column: offset - last };
}
