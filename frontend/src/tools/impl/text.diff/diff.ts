import { createTwoFilesPatch, diffArrays } from "diff";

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
export const MAX_CHARS_FOR_WORD_DIFF = 120_000;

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
      for (const token of s.old) last.old.push(token);
      for (const token of s.new) last.new.push(token);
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
  if (mode === "words" && oldText.length + newText.length > MAX_CHARS_FOR_WORD_DIFF) {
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
  // Thousands of alternating spans are expensive to mount even when the algorithm is fast.
  if (mode !== "lines" && segments.length > 2000) {
    return { ...computeDiff(oldText, newText, { ...options, mode: "lines" }), fellBack: true };
  }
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
    if (s.type === "del") for (const token of s.old) dels.push(token);
    else if (s.type === "add") for (const token of s.new) adds.push(token);
    else {
      flush();
      for (let i = 0; i < s.new.length; i++)
        rows.push({ kind: "eq", oldNo: oldNo++, newNo: newNo++, oldText: s.old[i], newText: s.new[i] });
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

// ---------- desktop comparison workflow ----------

export const MAX_FILE_BYTES = 2 * 1024 * 1024;
export const MAX_INPUT_LINES = 50_000;
export type InputErrorCode = "tooLarge" | "tooManyLines" | "invalidUtf8" | "binaryFile" | "duplicate";

export class DiffInputError extends Error {
  constructor(public readonly code: InputErrorCode) {
    super(code);
    this.name = "DiffInputError";
  }
}

export function validateText(text: string): void {
  if (text.length > MAX_FILE_BYTES || new TextEncoder().encode(text).byteLength > MAX_FILE_BYTES)
    throw new DiffInputError("tooLarge");
  if (text.includes("\0")) throw new DiffInputError("binaryFile");
  let lines = text ? 1 : 0;
  for (let i = 0; i < text.length; i++) {
    if (text.charCodeAt(i) === 10 && i < text.length - 1 && ++lines > MAX_INPUT_LINES)
      throw new DiffInputError("tooManyLines");
  }
}

/** Reject a wrong encoding instead of silently replacing bytes and corrupting the comparison. */
export function decodeTextFile(bytes: Uint8Array): string {
  if (bytes.byteLength > MAX_FILE_BYTES) throw new DiffInputError("tooLarge");
  let text: string;
  try {
    text = new TextDecoder("utf-8", { fatal: true }).decode(bytes);
  } catch {
    throw new DiffInputError("invalidUtf8");
  }
  validateText(text);
  return text;
}

/**
 * Canonical display only: never replaces either editor's source. Object keys are
 * sorted recursively; array order and exact number literals remain significant.
 * Parsing number tokens ourselves avoids rounding 64-bit IDs through JS Number.
 */
export function canonicalJson(source: string): string {
  JSON.parse(source); // Let the platform report syntax errors and reject trailing content.
  const tokens =
    source.match(/"(?:\\.|[^"\\])*"|-?(?:0|[1-9]\d*)(?:\.\d+)?(?:[eE][+-]?\d+)?|true|false|null|[{}\[\],:]/g) ?? [];
  let cursor = 0;
  // Bound expansion while formatting, before a deeply indented array allocates its output.
  let indentation = 0;
  let lines = 1;
  const indent = (depth: number) => {
    if (++lines > MAX_INPUT_LINES) throw new DiffInputError("tooManyLines");
    indentation += 2 * depth;
    if (indentation > MAX_FILE_BYTES) throw new DiffInputError("tooLarge");
    return "  ".repeat(depth);
  };
  function value(depth: number): string {
    if (depth > 128) throw new Error("JSON nesting exceeds 128 levels");
    const token = tokens[cursor++];
    if (token === "{") {
      const entries = new Map<string, string>();
      while (tokens[cursor] !== "}") {
        const key = JSON.parse(tokens[cursor++]) as string;
        cursor++; // colon; syntax was already validated
        if (entries.has(key)) throw new DiffInputError("duplicate");
        entries.set(key, value(depth + 1));
        if (tokens[cursor] !== ",") break;
        cursor++;
      }
      cursor++;
      if (!entries.size) return "{}";
      return (
        "{\n" +
        [...entries.keys()]
          .sort()
          .map((key) => `${indent(depth + 1)}${JSON.stringify(key)}: ${entries.get(key)}`)
          .join(",\n") +
        "\n" +
        indent(depth) +
        "}"
      );
    }
    if (token === "[") {
      const items: string[] = [];
      while (tokens[cursor] !== "]") {
        items.push(indent(depth + 1) + value(depth + 1));
        if (tokens[cursor] !== ",") break;
        cursor++;
      }
      cursor++;
      return items.length ? "[\n" + items.join(",\n") + "\n" + indent(depth) + "]" : "[]";
    }
    return token.startsWith('"') ? JSON.stringify(JSON.parse(token)) : token;
  }
  return value(0);
}

export interface ChangeBlock {
  id: number;
  oldStart: number;
  oldEnd: number;
  newStart: number;
  newEnd: number;
  oldLine: number;
  newLine: number;
  oldCount: number;
  newCount: number;
  sideRow: number;
  inlineRow: number;
  eof?: boolean;
}

function lineOffsets(text: string): number[] {
  const offsets = [0];
  for (let i = 0; i < text.length; i++) if (text.charCodeAt(i) === 10) offsets.push(i + 1);
  return offsets;
}

export function finalNewline(text: string): string {
  return text.endsWith("\r\n") ? "\r\n" : text.endsWith("\n") ? "\n" : "";
}

/** Exact source offsets let adoption preserve untouched whitespace and line endings. */
export function changeBlocks(segments: Segment[], oldText: string, newText: string): ChangeBlock[] {
  const oldOffsets = lineOffsets(oldText);
  const newOffsets = lineOffsets(newText);
  const blocks: ChangeBlock[] = [];
  let oldLine = 0;
  let newLine = 0;
  let sideRow = 0;
  let inlineRow = 0;
  let i = 0;
  while (i < segments.length) {
    const s = segments[i];
    if (s.type === "eq") {
      oldLine += s.old.length;
      newLine += s.new.length;
      sideRow += s.new.length;
      inlineRow += s.new.length;
      i++;
      continue;
    }
    const block: ChangeBlock = {
      id: blocks.length,
      oldStart: oldOffsets[oldLine] ?? oldText.length,
      oldEnd: 0,
      newStart: newOffsets[newLine] ?? newText.length,
      newEnd: 0,
      oldLine: oldLine + 1,
      newLine: newLine + 1,
      oldCount: 0,
      newCount: 0,
      sideRow,
      inlineRow,
    };
    while (i < segments.length && segments[i].type !== "eq") {
      block.oldCount += segments[i].old.length;
      block.newCount += segments[i].new.length;
      i++;
    }
    oldLine += block.oldCount;
    newLine += block.newCount;
    block.oldEnd = oldOffsets[oldLine] ?? oldText.length;
    block.newEnd = newOffsets[newLine] ?? newText.length;
    blocks.push(block);
    sideRow += Math.max(block.oldCount, block.newCount);
    inlineRow += block.oldCount + block.newCount;
  }
  // A missing final newline is a real source change, invisible to splitLines.
  if (
    Boolean(finalNewline(oldText)) !== Boolean(finalNewline(newText)) &&
    !blocks.some((block) => block.oldEnd === oldText.length && block.newEnd === newText.length)
  ) {
    blocks.push({
      id: blocks.length,
      oldStart: oldText.length - finalNewline(oldText).length,
      oldEnd: oldText.length,
      newStart: newText.length - finalNewline(newText).length,
      newEnd: newText.length,
      oldLine: Math.max(1, oldLine),
      newLine: Math.max(1, newLine),
      oldCount: 0,
      newCount: 0,
      sideRow,
      inlineRow,
      eof: true,
    });
  }
  return blocks;
}

/** Caller must recompute blocks after each edit; the snapshot guard prevents stale adoption. */
export function adoptBlock(oldText: string, newText: string, block: ChangeBlock, target: "old" | "new"): string {
  const source = target === "old" ? newText : oldText;
  const destination = target === "old" ? oldText : newText;
  const start = target === "old" ? block.oldStart : block.newStart;
  const end = target === "old" ? block.oldEnd : block.newEnd;
  const from = target === "old" ? block.newStart : block.oldStart;
  const to = target === "old" ? block.newEnd : block.oldEnd;
  let replacement = source.slice(from, to);
  // An insertion at an unterminated EOF needs a separator; a middle insertion
  // from an unterminated source needs one before the following destination line.
  const eol = destination.includes("\r\n") ? "\r\n" : "\n";
  if (!block.eof && replacement && start === end && start > 0 && destination[start - 1] !== "\n")
    replacement = eol + replacement;
  if (!block.eof && replacement && end < destination.length && !replacement.endsWith("\n")) replacement += eol;
  let output = destination.slice(0, start) + replacement + destination.slice(end);
  if (end === destination.length && to === source.length && !finalNewline(source)) output = output.replace(/\r?\n$/, "");
  return output;
}

/** Patch is always based on original bytes, independent of display / ignore options. */
export function exactPatch(oldText: string, newText: string, oldName = "original.txt", newName = "modified.txt"): string {
  if (oldText === newText) return "";
  const safe = (name: string) => name.replace(/[\r\n\t]/g, "_");
  const patch = createTwoFilesPatch(safe(oldName), safe(newName), oldText, newText, undefined, undefined, {
    context: 3,
    timeout: 1000,
  });
  if (patch === undefined) throw new Error("PATCH_TIMEOUT");
  return patch;
}
