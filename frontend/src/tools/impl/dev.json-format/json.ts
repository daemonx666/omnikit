/**
 * JSON formatting that never changes values.
 *
 * JSON.parse turns 12345678901234567890 into 12345678901234567000 and
 * rewrites string escapes. This module keeps numbers and strings exactly as
 * written, keeps duplicate keys, and reports errors with a line and column on
 * every WebView engine.
 */

type Node =
  | { t: "obj"; entries: [string, Node][] } // key is the raw JSON string including quotes
  | { t: "arr"; items: Node[] }
  | { t: "lit"; raw: string }; // string, number, true, false, null

export class JsonError extends Error {
  constructor(message: string, readonly offset: number, readonly line: number, readonly column: number) {
    super(message);
  }
}

function position(src: string, offset: number) {
  let line = 1;
  let col = 1;
  for (let i = 0; i < offset && i < src.length; i++) {
    if (src[i] === "\n") {
      line++;
      col = 1;
    } else col++;
  }
  return { line, column: col };
}

const MAX_DEPTH = 1000;

export function parse(src: string): Node {
  let i = 0;
  let depth = 0;
  const fail = (msg: string, at = i): never => {
    const p = position(src, at);
    throw new JsonError(msg, at, p.line, p.column);
  };
  const ws = () => {
    while (i < src.length && (src[i] === " " || src[i] === "\t" || src[i] === "\n" || src[i] === "\r")) i++;
  };
  const describe = () => (i >= src.length ? "end of input" : JSON.stringify(src[i]));

  const str = (): string => {
    const start = i;
    i++; // opening quote
    while (i < src.length) {
      const c = src[i];
      if (c === '"') {
        i++;
        return src.slice(start, i);
      }
      if (c === "\\") {
        const e = src[i + 1];
        if (e === "u") {
          if (!/^[0-9a-fA-F]{4}$/.test(src.slice(i + 2, i + 6))) fail("invalid \\u escape", i);
          i += 6;
        } else if (e !== undefined && '"\\/bfnrt'.includes(e)) i += 2;
        else fail("invalid escape", i);
        continue;
      }
      if (c.charCodeAt(0) < 0x20) fail("control character in string", i);
      i++;
    }
    return fail("unterminated string", start);
  };

  const num = (): string => {
    const m = /^-?(0|[1-9]\d*)(\.\d+)?([eE][+-]?\d+)?/.exec(src.slice(i, i + 400));
    if (!m) return fail(`unexpected ${describe()}`);
    i += m[0].length;
    return m[0];
  };

  const value = (): Node => {
    ws();
    const c = src[i];
    if (c === "{") {
      if (++depth > MAX_DEPTH) fail("nesting too deep");
      i++;
      const entries: [string, Node][] = [];
      ws();
      if (src[i] === "}") {
        i++;
        depth--;
        return { t: "obj", entries };
      }
      for (;;) {
        ws();
        if (src[i] !== '"') fail(`expected a property name, got ${describe()}`);
        const key = str();
        ws();
        if (src[i] !== ":") fail(`expected ":", got ${describe()}`);
        i++;
        entries.push([key, value()]);
        ws();
        if (src[i] === ",") {
          i++;
          continue;
        }
        if (src[i] === "}") {
          i++;
          depth--;
          return { t: "obj", entries };
        }
        fail(`expected "," or "}", got ${describe()}`);
      }
    }
    if (c === "[") {
      if (++depth > MAX_DEPTH) fail("nesting too deep");
      i++;
      const items: Node[] = [];
      ws();
      if (src[i] === "]") {
        i++;
        depth--;
        return { t: "arr", items };
      }
      for (;;) {
        items.push(value());
        ws();
        if (src[i] === ",") {
          i++;
          continue;
        }
        if (src[i] === "]") {
          i++;
          depth--;
          return { t: "arr", items };
        }
        fail(`expected "," or "]", got ${describe()}`);
      }
    }
    if (c === '"') return { t: "lit", raw: str() };
    for (const kw of ["true", "false", "null"]) {
      if (src.startsWith(kw, i)) {
        i += kw.length;
        return { t: "lit", raw: kw };
      }
    }
    return { t: "lit", raw: num() };
  };

  if (src.charCodeAt(0) === 0xfeff) i = 1; // BOM
  const root = value();
  ws();
  if (i < src.length) fail(`unexpected ${describe()} after the end of the JSON value`);
  return root;
}

export type Indent = 2 | 4 | "tab" | 0;

export interface FormatOptions {
  indent: Indent;
  sortKeys: boolean;
}

function keyText(raw: string): string {
  try {
    return JSON.parse(raw) as string;
  } catch {
    return raw;
  }
}

export function print(node: Node, opts: FormatOptions): string {
  const unit = opts.indent === "tab" ? "\t" : " ".repeat(opts.indent);
  const pretty = opts.indent !== 0;
  const out: string[] = [];
  const walk = (n: Node, level: number) => {
    if (n.t === "lit") {
      out.push(n.raw);
      return;
    }
    const inner = unit.repeat(level + 1);
    const close = unit.repeat(level);
    if (n.t === "arr") {
      if (!n.items.length) return void out.push("[]");
      out.push("[");
      n.items.forEach((it, k) => {
        if (pretty) out.push("\n", inner);
        walk(it, level + 1);
        if (k < n.items.length - 1) out.push(",");
      });
      out.push(pretty ? `\n${close}]` : "]");
      return;
    }
    if (!n.entries.length) return void out.push("{}");
    const entries = opts.sortKeys
      ? [...n.entries].sort((a, b) => (keyText(a[0]) < keyText(b[0]) ? -1 : keyText(a[0]) > keyText(b[0]) ? 1 : 0))
      : n.entries;
    out.push("{");
    entries.forEach(([k, v], idx) => {
      if (pretty) out.push("\n", inner);
      out.push(k, pretty ? ": " : ":");
      walk(v, level + 1);
      if (idx < entries.length - 1) out.push(",");
    });
    out.push(pretty ? `\n${close}}` : "}");
  };
  walk(node, 0);
  return out.join("");
}

export type FormatResult = { ok: true; output: string } | { ok: false; error: JsonError };

export function format(src: string, opts: FormatOptions): FormatResult {
  try {
    return { ok: true, output: print(parse(src), opts) };
  } catch (e) {
    if (e instanceof JsonError) return { ok: false, error: e };
    throw e;
  }
}
