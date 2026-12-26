import { parse } from "../dev.json-format/json";

// Keep the original lexeme for values JSON.parse/JSON.stringify would round or rewrite.
class Decimal {
  constructor(readonly raw: string) {}
  toString() {
    return this.raw;
  }
}
export type Json = Decimal | null | boolean | number | string | Json[] | { [key: string]: Json };
export class QueryError extends Error {
  constructor(
    public code: "invalidJson" | "tooLarge" | "tooDeep" | "tooManyNodes" | "invalidPath" | "tooManyMatches",
    public detail = "",
  ) {
    super(code);
  }
}
export const MAX_BYTES = 2_000_000;
export function parseJson(source: string): { value: Json; nodes: number; unsafeIntegers: number } {
  if (source.length > MAX_BYTES || new TextEncoder().encode(source).length > MAX_BYTES) throw new QueryError("tooLarge");
  let nodes = 0,
    unsafeIntegers = 0;
  function read(node: ReturnType<typeof parse>, depth: number): Json {
    if (++nodes > 50_000) throw new QueryError("tooManyNodes");
    if (depth > 100) throw new QueryError("tooDeep");
    if (node.t === "arr") return node.items.map((item) => read(item, depth + 1));
    if (node.t === "obj") {
      const out: Record<string, Json> = Object.create(null);
      for (const [raw, child] of node.entries) out[JSON.parse(raw)] = read(child, depth + 1);
      return out;
    }
    const val = JSON.parse(node.raw);
    if (
      typeof val === "number" &&
      (!Number.isFinite(val) || !Number.isSafeInteger(val) || JSON.stringify(val) !== node.raw)
    ) {
      if (!Number.isFinite(val) || (Number.isInteger(val) && !Number.isSafeInteger(val))) unsafeIntegers++;
      return new Decimal(node.raw);
    }
    return val;
  }
  try {
    const value = read(parse(source), 0);
    return { value, nodes, unsafeIntegers };
  } catch (e) {
    if (e instanceof QueryError) throw e;
    throw new QueryError("invalidJson", e instanceof Error ? e.message : String(e));
  }
}
type Token = { kind: "key"; key: string } | { kind: "index"; index: number } | { kind: "wildcard" };
export function parsePath(input: string): Token[] {
  const path = input.trim();
  if (path.length > 512 || path[0] !== "$") throw new QueryError("invalidPath");
  let i = 1;
  const tokens: Token[] = [];
  while (i < path.length) {
    if (tokens.length >= 64) throw new QueryError("invalidPath");
    if (path[i] === ".") {
      i++;
      if (path[i] === "*") {
        tokens.push({ kind: "wildcard" });
        i++;
        continue;
      }
      const match = /^[$A-Za-z_\u0080-\uffff][$\w\u0080-\uffff]*/u.exec(path.slice(i));
      if (!match) throw new QueryError("invalidPath");
      tokens.push({ kind: "key", key: match[0] });
      i += match[0].length;
    } else if (path[i] === "[") {
      i++;
      if (path[i] === '"') {
        const start = i++;
        while (i < path.length) {
          if (path[i] === "\\") {
            i += 2;
            continue;
          }
          if (path[i] === '"') break;
          i++;
        }
        if (i >= path.length) throw new QueryError("invalidPath");
        let key: string;
        try {
          key = JSON.parse(path.slice(start, ++i));
        } catch {
          throw new QueryError("invalidPath");
        }
        if (path[i++] !== "]") throw new QueryError("invalidPath");
        tokens.push({ kind: "key", key });
      } else {
        const end = path.indexOf("]", i);
        if (end < 0) throw new QueryError("invalidPath");
        const content = path.slice(i, end);
        if (content === "*") tokens.push({ kind: "wildcard" });
        else if (/^(0|[1-9]\d*)$/.test(content) && Number.isSafeInteger(Number(content)))
          tokens.push({ kind: "index", index: Number(content) });
        else throw new QueryError("invalidPath");
        i = end + 1;
      }
    } else throw new QueryError("invalidPath");
  }
  return tokens;
}
export interface Match {
  path: string;
  value: Json;
}
export function childPath(parent: string, key: string | number): string {
  return typeof key === "number" ? `${parent}[${key}]` : `${parent}[${JSON.stringify(key)}]`;
}
export function queryJson(value: Json, path: string): Match[] {
  let matches: Match[] = [{ path: "$", value }];
  for (const token of parsePath(path)) {
    const next: Match[] = [];
    const append = (parent: string, key: string | number, child: Json) => {
      if (next.length >= 5000) throw new QueryError("tooManyMatches");
      next.push({ path: childPath(parent, key), value: child });
    };
    for (const match of matches) {
      const node = match.value;
      if (node === null || node instanceof Decimal || typeof node !== "object") continue;
      if (token.kind === "wildcard") {
        for (const key of Object.keys(node))
          append(match.path, Array.isArray(node) ? Number(key) : key, (node as Record<string, Json>)[key]);
      } else if (token.kind === "index") {
        if (Array.isArray(node) && token.index < node.length) append(match.path, token.index, node[token.index]);
      } else if (!Array.isArray(node) && Object.prototype.hasOwnProperty.call(node, token.key))
        append(match.path, token.key, node[token.key]);
    }
    matches = next;
  }
  return matches;
}
export interface TreeNode extends Match {
  label: string;
  depth: number;
  expandable: boolean;
  type: string;
  preview: string;
}
export function flattenTree(value: Json, expanded: Set<string>, limit = 500): { nodes: TreeNode[]; more: boolean } {
  const pending: { value: Json; path: string; label: string; depth: number }[] = [
    { value, path: "$", label: "$", depth: 0 },
  ];
  const nodes: TreeNode[] = [];
  while (pending.length && nodes.length < limit) {
    const item = pending.pop()!,
      object = item.value !== null && !(item.value instanceof Decimal) && typeof item.value === "object";
    const keys = object ? Object.keys(item.value as object) : [];
    const type =
      item.value instanceof Decimal
        ? "number"
        : item.value === null
          ? "null"
          : Array.isArray(item.value)
            ? "array"
            : typeof item.value;
    const preview = object
      ? type === "array"
        ? `[${keys.length}]`
        : `{${keys.length}}`
      : typeof item.value === "string"
        ? JSON.stringify(item.value.slice(0, 160)) + (item.value.length > 160 ? "…" : "")
        : String(item.value);
    nodes.push({ ...item, expandable: keys.length > 0, type, preview });
    if (object && expanded.has(item.path))
      for (let i = keys.length - 1; i >= 0; i--) {
        const key = keys[i],
          child = (item.value as Record<string, Json>)[key];
        pending.push({
          value: child,
          path: childPath(item.path, Array.isArray(item.value) ? Number(key) : key),
          label: key,
          depth: item.depth + 1,
        });
      }
  }
  return { nodes, more: pending.length > 0 };
}
export function serializeValue(value: Json, rawString = false): string {
  if (rawString && typeof value === "string") return value;
  function encode(item: Json, depth: number): string {
    if (item instanceof Decimal) return item.raw;
    if (item === null || typeof item !== "object") return JSON.stringify(item);
    const array = Array.isArray(item);
    const open = array ? "[" : "{",
      close = array ? "]" : "}";
    const rows = array
      ? item.map((child) => encode(child, depth + 1))
      : Object.entries(item).map(([key, child]) => JSON.stringify(key) + ": " + encode(child, depth + 1));
    if (!rows.length) return open + close;
    const indent = "  ".repeat(depth + 1);
    return open + "\n" + indent + rows.join(",\n" + indent) + "\n" + "  ".repeat(depth) + close;
  }
  return encode(value, 0);
}
