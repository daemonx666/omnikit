import { print } from "../dev.json-format/json";

export type FieldChange = {
  path: string;
  kind: "add" | "remove" | "change";
  before?: string;
  after?: string;
};

export class FieldError extends Error {
  constructor(
    public readonly code: "duplicate" | "invalid" | "limit",
    public readonly side: "old" | "new" | "both",
    public readonly path?: string,
  ) {
    super(
      code === "duplicate" ? "Duplicate JSON key" : code === "invalid" ? "Invalid JSON" : "JSON comparison limit exceeded",
    );
    this.name = "FieldError";
  }
}

// Align source size / node budgets with the existing JSON tools. Output paths
// must also fit data.json-query's 512-character / 64-step parser limits.
const MAX_SOURCE_BYTES = 2 * 1024 * 1024;
const MAX_NODES = 50_000;
const MAX_DEPTH = 128;
const MAX_CHANGES = 20_000;
const MAX_PATH_LENGTH = 512;
const MAX_PATH_STEPS = 64;
const MAX_OUTPUT_CHARS = 8 * 1024 * 1024;

// The formatter's lossless printer accepts this structural AST; lookup is
// private metadata, never a plain object populated from user-controlled keys.
export type FieldNode = (
  | { t: "obj"; entries: [string, FieldNode][]; lookup: Map<string, FieldNode>; keyStarts: number[] }
  | { t: "arr"; items: FieldNode[] }
  | { t: "lit"; raw: string }
) & { start: number; end: number };
type Node = FieldNode;
interface Location {
  path?: string;
  steps: number;
  lastValid: string;
}
const root: Location = { path: "$", steps: 0, lastValid: "$" };

function childLocation(parent: Location, key: string | number): Location {
  const steps = parent.steps + 1;
  const lastValid = parent.path ?? parent.lastValid;
  if (!parent.path || steps > MAX_PATH_STEPS || (typeof key === "string" && key.length > MAX_PATH_LENGTH)) {
    return { steps, lastValid };
  }
  const suffix =
    typeof key === "number" ? `[${key}]` : /^[$A-Za-z_][$\w]*$/u.test(key) ? `.${key}` : `[${JSON.stringify(key)}]`;
  const path = parent.path + suffix;
  return path.length <= MAX_PATH_LENGTH ? { path, steps, lastValid: path } : { steps, lastValid };
}

/** Strict, bounded lossless parsing. Numbers never pass through JS Number. */
function read(source: string, side: "old" | "new"): Node {
  if (source.length > MAX_SOURCE_BYTES || new TextEncoder().encode(source).byteLength > MAX_SOURCE_BYTES) {
    throw new FieldError("limit", side, "$");
  }
  let offset = source.charCodeAt(0) === 0xfeff ? 1 : 0;
  let nodes = 0;
  function fail(code: "duplicate" | "invalid" | "limit", location: Location): never {
    throw new FieldError(code, side, location.path ?? location.lastValid);
  }
  function whitespace() {
    while (offset < source.length && " \t\n\r".includes(source[offset])) offset++;
  }
  function string(location: Location): string {
    const start = offset++;
    while (offset < source.length) {
      const char = source[offset++];
      if (char === '"') return source.slice(start, offset);
      if (char === "\\") {
        const escape = source[offset++];
        if (escape === "u") {
          if (!/^[0-9a-fA-F]{4}$/.test(source.slice(offset, offset + 4))) fail("invalid", location);
          offset += 4;
        } else if (escape === undefined || !'"\\/bfnrt'.includes(escape)) fail("invalid", location);
      } else if (char.charCodeAt(0) < 0x20) fail("invalid", location);
    }
    return fail("invalid", location);
  }
  const digit = (at: number) => at < source.length && source.charCodeAt(at) >= 48 && source.charCodeAt(at) <= 57;
  function number(location: Location): string {
    const start = offset;
    if (source[offset] === "-") offset++;
    if (source[offset] === "0") offset++;
    else {
      if (!digit(offset) || source[offset] === "0") return fail("invalid", location);
      while (digit(offset)) offset++;
    }
    if (source[offset] === ".") {
      offset++;
      if (!digit(offset)) fail("invalid", location);
      while (digit(offset)) offset++;
    }
    if (source[offset] === "e" || source[offset] === "E") {
      offset++;
      if (source[offset] === "+" || source[offset] === "-") offset++;
      if (!digit(offset)) fail("invalid", location);
      while (digit(offset)) offset++;
    }
    return source.slice(start, offset);
  }
  function value(depth: number, location: Location): Node {
    if (++nodes > MAX_NODES) fail("limit", location);
    whitespace();
    const start = offset;
    const char = source[offset];
    if (char === "{" || char === "[") {
      if (depth >= MAX_DEPTH) fail("limit", location);
      offset++;
      whitespace();
      if (char === "{") {
        const entries: [string, Node][] = [];
        const lookup = new Map<string, Node>();
        const keyStarts: number[] = [];
        if (source[offset] === "}") {
          offset++;
          return { t: "obj", entries, lookup, keyStarts, start, end: offset };
        }
        for (;;) {
          whitespace();
          if (source[offset] !== '"') fail("invalid", location);
          const keyStart = offset;
          const rawKey = string(location);
          const key = JSON.parse(rawKey) as string;
          const child = childLocation(location, key);
          whitespace();
          if (source[offset++] !== ":") fail("invalid", child);
          if (lookup.has(key)) fail("duplicate", child);
          const node = value(depth + 1, child);
          entries.push([rawKey, node]);
          keyStarts.push(keyStart);
          lookup.set(key, node);
          whitespace();
          if (source[offset] === "}") {
            offset++;
            return { t: "obj", entries, lookup, keyStarts, start, end: offset };
          }
          if (source[offset++] !== ",") fail("invalid", location);
        }
      }
      const items: Node[] = [];
      if (source[offset] === "]") {
        offset++;
        return { t: "arr", items, start, end: offset };
      }
      for (;;) {
        items.push(value(depth + 1, childLocation(location, items.length)));
        whitespace();
        if (source[offset] === "]") {
          offset++;
          return { t: "arr", items, start, end: offset };
        }
        if (source[offset++] !== ",") fail("invalid", location);
      }
    }
    if (char === '"') {
      const raw = string(location);
      return { t: "lit", raw, start, end: offset };
    }
    for (const keyword of ["true", "false", "null"]) {
      if (source.startsWith(keyword, offset)) {
        offset += keyword.length;
        return { t: "lit", raw: keyword, start, end: offset };
      }
    }
    const raw = number(location);
    return { t: "lit", raw, start, end: offset };
  }
  const node = value(0, root);
  whitespace();
  if (offset !== source.length) fail("invalid", root);
  return node;
}

/** Source positions are UTF-16 offsets, directly usable with String.slice. */
export function readFieldSource(source: string, side: "old" | "new"): FieldNode {
  return read(source, side);
}

function sameLiteral(left: string, right: string): boolean {
  if (left === right) return true;
  return left.startsWith('"') && right.startsWith('"') && JSON.parse(left) === JSON.parse(right);
}

export function compactFieldNode(node: FieldNode): string {
  // The shared lossless printer keeps number lexemes and string quotes. Escape
  // Unicode line separators too, so every copied value occupies one display line.
  return print(node, { indent: 0, sortKeys: false })
    .replace(/\u2028/g, "\\u2028")
    .replace(/\u2029/g, "\\u2029");
}

/**
 * Object order and equivalent string escapes are ignored; arrays use indices.
 * Add/remove/type changes emit whole subtrees once. A limit always throws;
 * callers never receive a partial list or ambiguous / unusable JSONPath.
 */
export function compareJsonFields(left: string, right: string): FieldChange[] {
  const before = read(left, "old");
  const after = read(right, "new");
  const changes: FieldChange[] = [];
  let outputChars = 0;
  function emit(location: Location, kind: FieldChange["kind"], oldNode?: Node, newNode?: Node) {
    if (!location.path || changes.length >= MAX_CHANGES)
      throw new FieldError("limit", "both", location.path ?? location.lastValid);
    const oldValue = oldNode ? compactFieldNode(oldNode) : undefined;
    const newValue = newNode ? compactFieldNode(newNode) : undefined;
    outputChars += location.path.length + (oldValue?.length ?? 0) + (newValue?.length ?? 0);
    if (outputChars > MAX_OUTPUT_CHARS) throw new FieldError("limit", "both", location.path);
    const change: FieldChange = { path: location.path, kind };
    if (oldValue !== undefined) change.before = oldValue;
    if (newValue !== undefined) change.after = newValue;
    changes.push(change);
  }
  function walk(oldNode: Node, newNode: Node, location: Location) {
    if (oldNode.t === "obj" && newNode.t === "obj") {
      const keys = new Set(oldNode.lookup.keys());
      for (const key of newNode.lookup.keys()) keys.add(key);
      for (const key of [...keys].sort()) {
        const child = childLocation(location, key);
        const oldChild = oldNode.lookup.get(key);
        const newChild = newNode.lookup.get(key);
        if (!oldChild) emit(child, "add", undefined, newChild);
        else if (!newChild) emit(child, "remove", oldChild);
        else walk(oldChild, newChild, child);
      }
    } else if (oldNode.t === "arr" && newNode.t === "arr") {
      for (let i = 0; i < Math.max(oldNode.items.length, newNode.items.length); i++) {
        const child = childLocation(location, i);
        if (i >= oldNode.items.length) emit(child, "add", undefined, newNode.items[i]);
        else if (i >= newNode.items.length) emit(child, "remove", oldNode.items[i]);
        else walk(oldNode.items[i], newNode.items[i], child);
      }
    } else if (oldNode.t !== "lit" || newNode.t !== "lit" || !sameLiteral(oldNode.raw, newNode.raw)) {
      emit(location, "change", oldNode, newNode);
    }
  }
  walk(before, after, root);
  return changes;
}
