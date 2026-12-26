import { parsePath } from "../data.json-query/logic";
import { compactFieldNode, readFieldSource, type FieldChange, type FieldNode } from "./fields";

export type FieldTarget = "old" | "new";
export type FieldAdoptionCode = "stale" | "path" | "arrayGap" | "arrayShift";
export class FieldAdoptionError extends Error {
  constructor(public readonly code: FieldAdoptionCode) {
    super(code);
    this.name = "FieldAdoptionError";
  }
}
export type FieldRule = Partial<Record<FieldTarget, "arrayGap" | "arrayShift">>;

/** Rules use the complete comparison, never a filtered or paged subset. */
export function fieldAdoptionRules(rows: readonly FieldChange[]): Map<string, FieldRule> {
  const groups = new Map<string, { min: number; max: number }>();
  for (const row of rows) {
    if (row.kind === "change") continue;
    const match = /\[(0|[1-9]\d*)\]$/.exec(row.path);
    if (!match) continue;
    const key = row.kind + row.path.slice(0, match.index);
    const index = Number(match[1]);
    const range = groups.get(key);
    if (range) {
      range.min = Math.min(range.min, index);
      range.max = Math.max(range.max, index);
    } else groups.set(key, { min: index, max: index });
  }
  const rules = new Map<string, FieldRule>();
  for (const row of rows) {
    if (row.kind === "change") continue;
    const match = /\[(0|[1-9]\d*)\]$/.exec(row.path);
    if (!match) continue;
    const index = Number(match[1]);
    const range = groups.get(row.kind + row.path.slice(0, match.index))!;
    const appendTarget: FieldTarget = row.kind === "add" ? "old" : "new";
    const removeTarget: FieldTarget = row.kind === "add" ? "new" : "old";
    const rule: FieldRule = {};
    if (index !== range.min) rule[appendTarget] = "arrayGap";
    if (index !== range.max) rule[removeTarget] = "arrayShift";
    rules.set(row.path, rule);
  }
  return rules;
}

type Token = { kind: "key"; key: string } | { kind: "index"; index: number };
function tokens(path: string): Token[] {
  try {
    const result = parsePath(path);
    if (result.some((token) => token.kind === "wildcard")) throw new FieldAdoptionError("path");
    return result as Token[];
  } catch {
    throw new FieldAdoptionError("path");
  }
}
interface Located {
  node?: FieldNode;
  parent?: FieldNode;
  key?: string | number;
}
function locate(root: FieldNode, steps: Token[]): Located {
  let node: FieldNode | undefined = root;
  let parent: FieldNode | undefined;
  let key: string | number | undefined;
  for (let i = 0; i < steps.length; i++) {
    parent = node;
    const token = steps[i];
    key = token.kind === "key" ? token.key : token.index;
    if (!parent) return {};
    if (token.kind === "key" && parent.t === "obj") node = parent.lookup.get(token.key);
    else if (token.kind === "index" && parent.t === "arr") node = parent.items[token.index];
    else return {};
    if (!node && i < steps.length - 1) return {};
  }
  return { node, parent, key };
}
function objectIndex(node: Extract<FieldNode, { t: "obj" }>, key: string): number {
  return node.entries.findIndex(([raw]) => JSON.parse(raw) === key);
}
function indentAt(text: string, offset: number): string {
  return /^[\t ]*/.exec(text.slice(text.lastIndexOf("\n", offset - 1) + 1, offset))?.[0] ?? "";
}
function childIndent(text: string, node: FieldNode): string {
  const first = /(?:\r?\n)([\t ]+)\S/.exec(text)?.[1];
  const unit = first?.includes("\t") ? "\t" : " ".repeat(Math.min(8, first?.length || 2));
  return indentAt(text, node.start) + unit;
}
function append(text: string, parent: FieldNode, value: string, propertyKey?: string): string {
  if (parent.t === "lit") throw new FieldAdoptionError("stale");
  const children = parent.t === "arr" ? parent.items : parent.entries.map((entry) => entry[1]);
  const starts = parent.t === "arr" ? parent.items.map((item) => item.start) : parent.keyStarts;
  let colon = ":";
  if (parent.t === "obj" && parent.entries.length) {
    const last = parent.entries.length - 1;
    colon = text.slice(parent.keyStarts[last] + parent.entries[last][0].length, parent.entries[last][1].start);
  }
  const content = propertyKey === undefined ? value : propertyKey + colon + value;
  if (children.length) {
    const last = children.length - 1;
    const gap = last ? text.slice(children[last - 1].end, starts[last]) : "";
    const spacing = last ? gap.slice(gap.indexOf(",") + 1) : text.slice(parent.start + 1, starts[0]);
    const at = children[last].end;
    return text.slice(0, at) + "," + spacing + content + text.slice(at);
  }
  const whitespace = text.slice(parent.start + 1, parent.end - 1);
  const eol = whitespace.includes("\r\n") ? "\r\n" : "\n";
  const prefix = whitespace.includes("\n") ? eol + childIndent(text, parent) : whitespace;
  const at = parent.start + 1;
  return text.slice(0, at) + prefix + content + text.slice(at);
}
function remove(text: string, location: Located): string {
  const { parent, node, key } = location;
  if (!parent || !node) throw new FieldAdoptionError("stale");
  if (parent.t === "arr") {
    if (typeof key !== "number" || key !== parent.items.length - 1) throw new FieldAdoptionError("arrayShift");
    const start = key ? parent.items[key - 1].end : node.start;
    return text.slice(0, start) + text.slice(node.end);
  }
  if (parent.t !== "obj" || typeof key !== "string") throw new FieldAdoptionError("stale");
  const index = objectIndex(parent, key);
  if (index < 0) throw new FieldAdoptionError("stale");
  const start = index ? parent.entries[index - 1][1].end : parent.keyStarts[0];
  const end = index === 0 && parent.entries.length > 1 ? parent.keyStarts[1] : node.end;
  return text.slice(0, start) + text.slice(end);
}

/** One source edit. Everything outside the affected value / member range is byte-for-byte unchanged. */
export function adoptJsonField(left: string, right: string, row: FieldChange, target: FieldTarget): string {
  if (target !== "old" && target !== "new") throw new FieldAdoptionError("stale");
  const oldRoot = readFieldSource(left, "old");
  const newRoot = readFieldSource(right, "new");
  const steps = tokens(row.path);
  const old = locate(oldRoot, steps);
  const next = locate(newRoot, steps);
  const actualBefore = old.node ? compactFieldNode(old.node) : undefined;
  const actualAfter = next.node ? compactFieldNode(next.node) : undefined;
  const actualKind = old.node && next.node ? "change" : old.node ? "remove" : next.node ? "add" : undefined;
  if (row.kind !== actualKind || row.before !== actualBefore || row.after !== actualAfter)
    throw new FieldAdoptionError("stale");
  const destination = target === "old" ? old : next;
  const source = target === "old" ? next : old;
  const destinationText = target === "old" ? left : right;
  const sourceText = target === "old" ? right : left;
  let output: string;
  if (source.node && destination.node) {
    output =
      destinationText.slice(0, destination.node.start) +
      sourceText.slice(source.node.start, source.node.end) +
      destinationText.slice(destination.node.end);
  } else if (!source.node) {
    output = remove(destinationText, destination);
  } else {
    const { parent, key } = destination;
    if (!parent) throw new FieldAdoptionError("stale");
    if (parent.t === "arr") {
      if (typeof key !== "number" || key !== parent.items.length) throw new FieldAdoptionError("arrayGap");
      output = append(destinationText, parent, sourceText.slice(source.node.start, source.node.end));
    } else if (parent.t === "obj" && typeof key === "string") {
      if (!source.parent || source.parent.t !== "obj") throw new FieldAdoptionError("stale");
      const index = objectIndex(source.parent, key);
      if (index < 0) throw new FieldAdoptionError("stale");
      output = append(
        destinationText,
        parent,
        sourceText.slice(source.node.start, source.node.end),
        source.parent.entries[index][0],
      );
    } else throw new FieldAdoptionError("stale");
  }
  // Re-parse before returning: combined documents can exceed either original's
  // size / node budget, and invalid punctuation must never reach an editor.
  readFieldSource(output, target);
  return output;
}
