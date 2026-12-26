import { computeDiff, type DiffOptions } from "./diff";

export interface InlinePart {
  text: string;
  changed: boolean;
}
export interface LineHighlight {
  left: InlinePart[];
  right: InlinePart[];
}
export interface HighlightLine {
  id: string;
  oldText: string;
  newText: string;
}
export interface OverviewChange {
  id: number;
  start: number;
  end: number;
  kind: "add" | "del" | "mod";
}
export interface OverviewMark extends OverviewChange {
  lastId: number;
  count: number;
}

const INLINE_LIMIT = 4000;

/** Keep surrogate pairs intact in a bounded fallback for long or expensive lines. */
function coarseHighlight(oldText: string, newText: string): LineHighlight {
  let start = 0;
  const max = Math.min(oldText.length, newText.length);
  while (start < max && oldText[start] === newText[start]) start++;
  if (start && /[\uDC00-\uDFFF]/.test(oldText[start] ?? "")) start--;
  let endA = oldText.length;
  let endB = newText.length;
  while (endA > start && endB > start && oldText[endA - 1] === newText[endB - 1]) {
    endA--;
    endB--;
  }
  if (endA < oldText.length && /[\uDC00-\uDFFF]/.test(oldText[endA] ?? "")) {
    endA++;
    endB++;
  }
  const parts = (text: string, end: number): InlinePart[] =>
    [
      { text: text.slice(0, start), changed: false },
      { text: text.slice(start, end), changed: true },
      { text: text.slice(end), changed: false },
    ].filter((part) => part.text !== "");
  return { left: parts(oldText, endA), right: parts(newText, endB) };
}

/** Each side reconstructs its exact source; comparisons never round or rewrite text. */
export function highlightLine(
  oldText: string,
  newText: string,
  options: Pick<DiffOptions, "ignoreCase" | "ignoreWhitespace">,
  fine = true,
): LineHighlight {
  if (oldText === newText) return { left: [{ text: oldText, changed: false }], right: [{ text: newText, changed: false }] };
  if (!fine || oldText.length + newText.length > INLINE_LIMIT) return coarseHighlight(oldText, newText);
  const result = computeDiff(oldText, newText, { mode: "chars", ...options, timeoutMs: 10 });
  if (result.timedOut || result.fellBack || result.segments.length > 200) return coarseHighlight(oldText, newText);
  const left: InlinePart[] = [];
  const right: InlinePart[] = [];
  for (const segment of result.segments) {
    if (segment.type !== "add") {
      const text = segment.old.join("");
      left.push({ text, changed: segment.type === "del" && !(options.ignoreWhitespace && /^\s+$/u.test(text)) });
    }
    if (segment.type !== "del") {
      const text = segment.new.join("");
      right.push({ text, changed: segment.type === "add" && !(options.ignoreWhitespace && /^\s+$/u.test(text)) });
    }
  }
  return { left, right };
}

/** Bound both token work and the number of resulting DOM nodes for a visible page. */
export function highlightLines(
  lines: HighlightLine[],
  options: Pick<DiffOptions, "ignoreCase" | "ignoreWhitespace">,
  budgetMs = 160,
): Record<string, LineHighlight> {
  const output: Record<string, LineHighlight> = Object.create(null);
  const deadline = performance.now() + budgetMs;
  let nodes = 0;
  for (const line of lines.slice(0, 600)) {
    const highlight = highlightLine(line.oldText, line.newText, options, performance.now() < deadline && nodes < 2400);
    nodes += highlight.left.length + highlight.right.length;
    output[line.id] = highlight;
  }
  return output;
}

export function clipParts(parts: InlinePart[], max: number): InlinePart[] {
  const output: InlinePart[] = [];
  let remaining = max;
  for (const part of parts) {
    if (!remaining) {
      output.push({ text: "…", changed: false });
      break;
    }
    if (part.text.length <= remaining) {
      output.push(part);
      remaining -= part.text.length;
      continue;
    }
    let end = remaining;
    if (/[\uD800-\uDBFF]/.test(part.text[end - 1] ?? "")) end--;
    output.push({ text: part.text.slice(0, end), changed: part.changed }, { text: "…", changed: false });
    break;
  }
  return output;
}

/** Bucket dense changes into at most 100 marks; the rail never mounts one node per line. */
export function overviewMarks(changes: OverviewChange[], buckets = 100): OverviewMark[] {
  const count = Math.max(1, Math.min(200, Math.trunc(buckets) || 1));
  const marks: OverviewMark[] = [];
  let bucket = -1;
  for (const change of changes) {
    const start = Math.max(0, Math.min(1, change.start));
    const end = Math.max(start, Math.min(1, change.end));
    const current = Math.min(count - 1, Math.floor(start * count));
    const last = marks[marks.length - 1];
    if (current === bucket && last) {
      last.end = Math.max(last.end, end);
      last.lastId = change.id;
      last.count++;
      if (last.kind !== change.kind) last.kind = "mod";
    } else {
      marks.push({ ...change, start, end, lastId: change.id, count: 1 });
      bucket = current;
    }
  }
  return marks;
}

export function nearestChange(changes: OverviewChange[], fraction: number): number {
  if (!changes.length) return -1;
  const position = Math.max(0, Math.min(1, fraction));
  let low = 0;
  let high = changes.length;
  while (low < high) {
    const mid = (low + high) >>> 1;
    if (changes[mid].start < position) low = mid + 1;
    else high = mid;
  }
  if (!low) return changes[0].id;
  if (low === changes.length) return changes[low - 1].id;
  return position - changes[low - 1].start <= changes[low].start - position ? changes[low - 1].id : changes[low].id;
}

export function scrollRatio(position: number, scrollSize: number, viewport: number): number {
  const extent = scrollSize - viewport;
  return !Number.isFinite(position) || !Number.isFinite(extent) || extent <= 0
    ? 0
    : Math.max(0, Math.min(1, position / extent));
}

/** Textareas expose LF offsets even when an untouched file retains CRLF in memory. */
export function editorText(source: string): string {
  return source.replace(/\r\n?/g, "\n");
}
function sourceOffset(source: string, viewOffset: number): number {
  let view = 0;
  let index = 0;
  while (index < source.length && view < viewOffset) {
    if (source[index] === "\r" && source[index + 1] === "\n") index++;
    index++;
    view++;
  }
  return index;
}
export function replaceEditorSelection(source: string, start: number, end: number, insertion: string): string {
  const firstLf = source.indexOf("\n");
  const eol = firstLf > 0 && source[firstLf - 1] === "\r" ? "\r\n" : "\n";
  const text = editorText(insertion).replace(/\n/g, eol);
  return (
    source.slice(0, sourceOffset(source, Math.max(0, start))) +
    text +
    source.slice(sourceOffset(source, Math.max(start, end)))
  );
}
export function reconcileEditorText(source: string, nextView: string): string {
  if (!source.includes("\r")) return nextView;
  const previousView = editorText(source);
  let start = 0;
  const max = Math.min(previousView.length, nextView.length);
  while (start < max && previousView[start] === nextView[start]) start++;
  let oldEnd = previousView.length;
  let newEnd = nextView.length;
  while (oldEnd > start && newEnd > start && previousView[oldEnd - 1] === nextView[newEnd - 1]) {
    oldEnd--;
    newEnd--;
  }
  return replaceEditorSelection(source, start, oldEnd, nextView.slice(start, newEnd));
}
