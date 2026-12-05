import { diffArrays } from "diff";

export type DiffMode = "lines" | "words" | "chars";

export interface DiffOptions {
  mode: DiffMode;
  ignoreWhitespace: boolean;
  ignoreCase: boolean;
  /** Abort a single diff run after this many ms (default 4000). */
  timeoutMs?: number;
}

export interface Segment {
  type: "eq" | "add" | "del";
  /** Tokens from the old text (eq, del). */
  old: string[];
  /** Tokens from the new text (eq, add). */
  new: string[];
}

export interface DiffResult {
  /** Mode actually used (may differ from the requested one for very large input). */
  mode: DiffMode;
  fellBack: boolean;
  /** The algorithm gave up (texts too different and too big); the result is "all removed, all added". */
  timedOut: boolean;
  segments: Segment[];
  added: number;
  removed: number;
  identical: boolean;
}

/** Limits above which a finer mode falls back to line mode. */
export const MAX_CHARS_FOR_CHAR_DIFF = 30_000;
export const MAX_TOKENS_FOR_WORD_DIFF = 60_000;

const WS = /^\s+$/u;
const WORD_TOKEN = /\s+|\p{Script=Han}|\p{Script=Hiragana}|\p{Script=Katakana}|[\p{L}\p{N}_]+|[^\s\p{L}\p{N}_]/gu;

export function splitLines(text: string): string[] {
  if (text === "") return [];
  const lines = text.split(/\r?\n/);
  if (lines.length > 1 && lines[lines.length - 1] === "") lines.pop();
  return lines;
}

export function splitWords(text: string): string[] {
  return text.match(WORD_TOKEN) ?? [];
}

export function splitChars(text: string): string[] {
  if (typeof Intl !== "undefined" && "Segmenter" in Intl) {
    return Array.from(new Intl.Segmenter(undefined, { granularity: "grapheme" }).segment(text), (s) => s.segment);
  }
  return Array.from(text);
}

function tokenize(text: string, mode: DiffMode): string[] {
  return mode === "lines" ? splitLines(text) : mode === "words" ? splitWords(text) : splitChars(text);
}

function keyOf(token: string, o: DiffOptions): string {
  let k = token;
  if (o.ignoreCase) k = k.toLowerCase();
  if (o.ignoreWhitespace) k = o.mode === "lines" ? k.replace(/\s+/gu, "") : WS.test(k) ? " " : k;
  return k;
}

function diffTokens(a: string[], b: string[], o: DiffOptions): { segments: Segment[]; timedOut: boolean } {
  const ka = a.map((t) => keyOf(t, o));
  const kb = b.map((t) => keyOf(t, o));
  // Trim the common prefix and suffix first: most real edits touch a small part of a long text.
  let start = 0;
  while (start < ka.length && start < kb.length && ka[start] === kb[start]) start++;
  let endA = ka.length;
  let endB = kb.length;
  while (endA > start && endB > start && ka[endA - 1] === kb[endB - 1]) {
    endA--;
    endB--;
  }
  const segments: Segment[] = [];
  const push = (s: Segment) => {
    const last = segments[segments.length - 1];
    if (last && last.type === s.type) {
      last.old.push(...s.old);
      last.new.push(...s.new);
    } else segments.push(s);
  };
  if (start > 0) push({ type: "eq", old: a.slice(0, start), new: b.slice(0, start) });
  let timedOut = false;
  if (endA > start || endB > start) {
    const midA = ka.slice(start, endA);
    const midB = kb.slice(start, endB);
    // Nothing in common: no need to search for an alignment.
    const inB = new Set(midB);
    const shared = midA.some((k) => inB.has(k));
    const parts = shared ? diffArrays(midA, midB, { timeout: o.timeoutMs ?? 2000 }) : undefined;
    if (parts) {
      let i = start;
      let j = start;
      for (const p of parts) {
        const n = p.count ?? p.value.length;
        if (p.added) {
          push({ type: "add", old: [], new: b.slice(j, j + n) });
          j += n;
        } else if (p.removed) {
          push({ type: "del", old: a.slice(i, i + n), new: [] });
          i += n;
        } else {
          push({ type: "eq", old: a.slice(i, i + n), new: b.slice(j, j + n) });
          i += n;
          j += n;
        }
      }
    } else {
      if (shared) timedOut = true;
      if (endA > start) push({ type: "del", old: a.slice(start, endA), new: [] });
      if (endB > start) push({ type: "add", old: [], new: b.slice(start, endB) });
    }
  }
  if (endA < a.length) push({ type: "eq", old: a.slice(endA), new: b.slice(endB) });
  return { segments, timedOut };
}

export function computeDiff(oldText: string, newText: string, options: DiffOptions): DiffResult {
  let mode = options.mode;
  let fellBack = false;
  let a: string[] | undefined;
  let b: string[] | undefined;
  if (mode === "chars" && oldText.length + newText.length > MAX_CHARS_FOR_CHAR_DIFF) {
    mode = "lines";
    fellBack = true;
  }
  if (mode === "words") {
    a = splitWords(oldText);
    b = splitWords(newText);
    if (a.length + b.length > MAX_TOKENS_FOR_WORD_DIFF) {
      mode = "lines";
      fellBack = true;
      a = b = undefined;
    }
  }
  const o = { ...options, mode };
  a ??= tokenize(oldText, mode);
  b ??= tokenize(newText, mode);
  const { segments, timedOut } = diffTokens(a, b, o);
  const count = (tokens: string[]) => (mode === "words" ? tokens.filter((t) => !WS.test(t)).length : tokens.length);
  let added = 0;
  let removed = 0;
  for (const s of segments) {
    if (s.type === "add") added += count(s.new);
    else if (s.type === "del") removed += count(s.old);
  }
  const wsOnly = (tokens: string[]) => tokens.every((t) => WS.test(t));
  const identical = segments.every(
    (s) => s.type === "eq" || (options.ignoreWhitespace && mode !== "lines" && wsOnly(s.type === "add" ? s.new : s.old)),
  );
  return { mode, fellBack, timedOut, segments, added, removed, identical };
}

// ---------- line rows ----------

export interface SideRow {
  kind: "eq" | "add" | "del" | "mod";
  oldNo?: number;
  newNo?: number;
  oldText?: string;
  newText?: string;
}

export interface InlineRow {
  kind: "eq" | "add" | "del";
  oldNo?: number;
  newNo?: number;
  text: string;
}

/** Side-by-side rows: a removed block and the added block right after it are paired line by line. */
export function sideRows(segments: Segment[]): SideRow[] {
  const rows: SideRow[] = [];
  let oldNo = 1;
  let newNo = 1;
  let dels: string[] = [];
  let adds: string[] = [];
  const flush = () => {
    const n = Math.max(dels.length, adds.length);
    for (let i = 0; i < n; i++) {
      const hasOld = i < dels.length;
      const hasNew = i < adds.length;
      rows.push({
        kind: hasOld && hasNew ? "mod" : hasOld ? "del" : "add",
        oldNo: hasOld ? oldNo++ : undefined,
        newNo: hasNew ? newNo++ : undefined,
        oldText: hasOld ? dels[i] : undefined,
        newText: hasNew ? adds[i] : undefined,
      });
    }
    dels = [];
    adds = [];
  };
  for (const s of segments) {
    if (s.type === "del") dels.push(...s.old);
    else if (s.type === "add") adds.push(...s.new);
    else {
      flush();
      for (let i = 0; i < s.new.length; i++) rows.push({ kind: "eq", oldNo: oldNo++, newNo: newNo++, oldText: s.old[i], newText: s.new[i] });
    }
  }
  flush();
  return rows;
}

/** Unified (inline) rows: removed lines first, then added lines, like a patch. */
export function inlineRows(segments: Segment[]): InlineRow[] {
  const rows: InlineRow[] = [];
  let oldNo = 1;
  let newNo = 1;
  for (const s of segments) {
    if (s.type === "del") for (const t of s.old) rows.push({ kind: "del", oldNo: oldNo++, text: t });
    else if (s.type === "add") for (const t of s.new) rows.push({ kind: "add", newNo: newNo++, text: t });
    else for (let i = 0; i < s.new.length; i++) rows.push({ kind: "eq", oldNo: oldNo++, newNo: newNo++, text: s.new[i] });
  }
  return rows;
}

export type Folded<T> = { fold: false; row: T } | { fold: true; id: number; rows: T[] };

/** Collapse runs of unchanged rows longer than 2 * context + 2, keeping `context` rows next to changes. */
export function foldRows<T extends { kind: string }>(rows: T[], context = 3): Folded<T>[] {
  const out: Folded<T>[] = [];
  let i = 0;
  let id = 0;
  while (i < rows.length) {
    if (rows[i].kind !== "eq") {
      out.push({ fold: false, row: rows[i++] });
      continue;
    }
    let j = i;
    while (j < rows.length && rows[j].kind === "eq") j++;
    const atStart = i === 0;
    const atEnd = j === rows.length;
    const keepHead = atStart ? 0 : context;
    const keepTail = atEnd ? 0 : context;
    if (j - i > keepHead + keepTail + 1) {
      for (let k = i; k < i + keepHead; k++) out.push({ fold: false, row: rows[k] });
      out.push({ fold: true, id: id++, rows: rows.slice(i + keepHead, j - keepTail) });
      for (let k = j - keepTail; k < j; k++) out.push({ fold: false, row: rows[k] });
    } else for (let k = i; k < j; k++) out.push({ fold: false, row: rows[k] });
    i = j;
  }
  return out;
}

// ---------- word / char spans ----------

export interface Span {
  type: "eq" | "add" | "del";
  text: string;
}

export function inlineSpans(segments: Segment[]): Span[] {
  return segments.map((s) => ({ type: s.type, text: (s.type === "del" ? s.old : s.new).join("") }));
}

export function sideSpans(segments: Segment[]): { left: Span[]; right: Span[] } {
  const left: Span[] = [];
  const right: Span[] = [];
  for (const s of segments) {
    if (s.type !== "add") left.push({ type: s.type, text: s.old.join("") });
    if (s.type !== "del") right.push({ type: s.type, text: s.new.join("") });
  }
  return { left, right };
}

// ---------- unified patch ----------

interface Op {
  c: " " | "-" | "+";
  text: string;
}

/** Unified patch text from a line-mode diff. Returns "" when there are no changes. */
export function unifiedPatch(segments: Segment[], oldName = "a.txt", newName = "b.txt", context = 3): string {
  const ops: Op[] = [];
  for (const s of segments) {
    if (s.type === "del") for (const t of s.old) ops.push({ c: "-", text: t });
    else if (s.type === "add") for (const t of s.new) ops.push({ c: "+", text: t });
    else for (const t of s.new) ops.push({ c: " ", text: t });
  }
  const changed: number[] = [];
  ops.forEach((o, i) => o.c !== " " && changed.push(i));
  if (!changed.length) return "";
  // Group changes whose context windows touch or overlap.
  const groups: [number, number][] = [];
  for (const idx of changed) {
    const last = groups[groups.length - 1];
    if (last && idx - last[1] <= 2 * context) last[1] = idx;
    else groups.push([idx, idx]);
  }
  const oldBefore = new Array<number>(ops.length + 1);
  const newBefore = new Array<number>(ops.length + 1);
  oldBefore[0] = newBefore[0] = 0;
  ops.forEach((o, i) => {
    oldBefore[i + 1] = oldBefore[i] + (o.c === "+" ? 0 : 1);
    newBefore[i + 1] = newBefore[i] + (o.c === "-" ? 0 : 1);
  });
  let out = `--- ${oldName}\n+++ ${newName}\n`;
  for (const [first, last] of groups) {
    const s = Math.max(0, first - context);
    const e = Math.min(ops.length, last + context + 1);
    const oldLen = oldBefore[e] - oldBefore[s];
    const newLen = newBefore[e] - newBefore[s];
    const oldStart = oldLen === 0 ? oldBefore[s] : oldBefore[s] + 1;
    const newStart = newLen === 0 ? newBefore[s] : newBefore[s] + 1;
    out += `@@ -${oldStart}${oldLen === 1 ? "" : `,${oldLen}`} +${newStart}${newLen === 1 ? "" : `,${newLen}`} @@\n`;
    for (let i = s; i < e; i++) out += `${ops[i].c}${ops[i].text}\n`;
  }
  return out;
}
