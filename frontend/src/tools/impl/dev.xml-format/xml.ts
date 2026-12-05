/**
 * XML formatter / minifier that works on tokens, not on a data model, so comments,
 * CDATA, processing instructions, DOCTYPE, attribute order and text are kept as written.
 * Only whitespace-only text between nodes is added, removed or re-indented.
 */

export type Indent = 2 | 4 | "tab";

export interface XmlError {
  message: string;
  line: number;
  column: number;
}
export type XmlResult = { ok: true; output: string } | { ok: false; error: XmlError };

type Node =
  | { t: "el"; open: string; close: string; children: Node[]; selfClosing: boolean }
  | { t: "text"; raw: string }
  | { t: "cdata"; raw: string }
  | { t: "comment"; raw: string }
  | { t: "pi"; raw: string }
  | { t: "doctype"; raw: string };

/** Index just past the `>` that ends the tag starting at `i`, honouring quoted attribute values. */
function tagEnd(src: string, i: number): number {
  let quote = "";
  for (let k = i + 1; k < src.length; k++) {
    const c = src[k];
    if (quote) {
      if (c === quote) quote = "";
    } else if (c === '"' || c === "'") quote = c;
    else if (c === ">") return k + 1;
  }
  return -1;
}

function doctypeEnd(src: string, i: number): number {
  let depth = 0;
  let quote = "";
  for (let k = i; k < src.length; k++) {
    const c = src[k];
    if (quote) {
      if (c === quote) quote = "";
    } else if (c === '"' || c === "'") quote = c;
    else if (c === "[") depth++;
    else if (c === "]") depth--;
    else if (c === ">" && depth <= 0) return k + 1;
  }
  return -1;
}

function parseTree(src: string): Node[] {
  const root: Node[] = [];
  const stack: { children: Node[]; node?: Extract<Node, { t: "el" }> }[] = [{ children: root }];
  let i = 0;
  const top = () => stack[stack.length - 1];
  while (i < src.length) {
    if (src[i] !== "<") {
      const next = src.indexOf("<", i);
      const end = next === -1 ? src.length : next;
      top().children.push({ t: "text", raw: src.slice(i, end) });
      i = end;
      continue;
    }
    if (src.startsWith("<!--", i)) {
      const end = src.indexOf("-->", i + 4);
      const stop = end === -1 ? src.length : end + 3;
      top().children.push({ t: "comment", raw: src.slice(i, stop) });
      i = stop;
    } else if (src.startsWith("<![CDATA[", i)) {
      const end = src.indexOf("]]>", i + 9);
      const stop = end === -1 ? src.length : end + 3;
      top().children.push({ t: "cdata", raw: src.slice(i, stop) });
      i = stop;
    } else if (src.startsWith("<?", i)) {
      const end = src.indexOf("?>", i + 2);
      const stop = end === -1 ? src.length : end + 2;
      top().children.push({ t: "pi", raw: src.slice(i, stop) });
      i = stop;
    } else if (src.startsWith("<!", i)) {
      const stop = doctypeEnd(src, i);
      const e = stop === -1 ? src.length : stop;
      top().children.push({ t: "doctype", raw: src.slice(i, e) });
      i = e;
    } else if (src[i + 1] === "/") {
      const stop = tagEnd(src, i);
      const e = stop === -1 ? src.length : stop;
      const f = stack.length > 1 ? stack.pop() : undefined;
      if (f?.node) f.node.close = src.slice(i, e);
      i = e;
    } else {
      const stop = tagEnd(src, i);
      const e = stop === -1 ? src.length : stop;
      const raw = src.slice(i, e);
      const el: Extract<Node, { t: "el" }> = { t: "el", open: raw, close: "", children: [], selfClosing: raw.endsWith("/>") };
      top().children.push(el);
      if (!el.selfClosing) stack.push({ children: el.children, node: el });
      i = e;
    }
  }
  return root;
}

const blank = (n: Node) => n.t === "text" && n.raw.trim() === "";
const isTextual = (n: Node) => n.t === "text" || n.t === "cdata";

function unit(indent: Indent) {
  return indent === "tab" ? "\t" : " ".repeat(indent);
}

function renderPretty(nodes: Node[], depth: number, u: string, out: string[]) {
  const pad = u.repeat(depth);
  for (const n of nodes) {
    switch (n.t) {
      case "text": {
        const s = n.raw.trim();
        if (s) out.push(pad + s);
        break;
      }
      case "el": {
        if (n.selfClosing) {
          out.push(pad + n.open);
        } else if (n.children.every(isTextual)) {
          out.push(pad + n.open + n.children.map((c) => (c as { raw: string }).raw).join("") + n.close);
        } else {
          out.push(pad + n.open);
          renderPretty(n.children, depth + 1, u, out);
          out.push(pad + n.close);
        }
        break;
      }
      default:
        out.push(pad + n.raw);
    }
  }
}

function renderMin(nodes: Node[]): string {
  let s = "";
  for (const n of nodes) {
    if (n.t === "el") {
      if (n.selfClosing) s += n.open;
      else if (n.children.every(isTextual)) s += n.open + n.children.map((c) => (c as { raw: string }).raw).join("") + n.close;
      else s += n.open + renderMin(n.children.filter((c) => !blank(c))) + n.close;
    } else s += n.raw;
  }
  return s;
}

function lineCol(src: string, line: number, col: number) {
  return { line: Math.max(1, line), column: Math.max(1, col) };
}

export async function validate(input: string): Promise<true | XmlError> {
  const { XMLValidator } = await import("fast-xml-parser");
  const r = XMLValidator.validate(input.replace(/^﻿/, ""));
  if (r === true) return true;
  const p = lineCol(input, r.err.line, r.err.col);
  return { message: r.err.msg, ...p };
}

export async function formatXml(input: string, indent: Indent | 0): Promise<XmlResult> {
  const src = input.replace(/^﻿/, "");
  const v = await validate(src);
  if (v !== true) return { ok: false, error: v };
  const tree = parseTree(src);
  if (indent === 0) return { ok: true, output: renderMin(tree.filter((n) => !blank(n))) };
  const out: string[] = [];
  renderPretty(tree, 0, unit(indent), out);
  return { ok: true, output: out.join("\n") };
}
