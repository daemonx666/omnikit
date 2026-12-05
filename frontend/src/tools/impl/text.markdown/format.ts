export type FormatAction = "bold" | "italic" | "heading" | "link" | "code" | "ul" | "quote" | "table";

export interface Edit {
  value: string;
  /** New selection. */
  start: number;
  end: number;
}

export interface Placeholders {
  text: string;
  link: string;
  col: string;
}

const lineStart = (v: string, i: number) => v.lastIndexOf("\n", i - 1) + 1;
const lineEnd = (v: string, i: number) => {
  const e = v.indexOf("\n", i);
  return e < 0 ? v.length : e;
};

function wrap(value: string, start: number, end: number, mark: string, placeholder: string): Edit {
  const sel = value.slice(start, end);
  const n = mark.length;
  // already wrapped outside the selection -> unwrap
  if (sel && value.slice(start - n, start) === mark && value.slice(end, end + n) === mark && !(mark === "*" && (value[start - 2] === "*" || value[end + 1] === "*"))) {
    return { value: value.slice(0, start - n) + sel + value.slice(end + n), start: start - n, end: end - n };
  }
  // selection includes the marks -> unwrap
  if (sel.length > 2 * n && sel.startsWith(mark) && sel.endsWith(mark) && !(mark === "*" && sel.startsWith("**"))) {
    const inner = sel.slice(n, -n);
    return { value: value.slice(0, start) + inner + value.slice(end), start, end: start + inner.length };
  }
  const text = sel || placeholder;
  return { value: value.slice(0, start) + mark + text + mark + value.slice(end), start: start + n, end: start + n + text.length };
}

function prefixLines(value: string, start: number, end: number, prefix: string): Edit {
  const a = lineStart(value, start);
  const b = lineEnd(value, end > start && value[end - 1] === "\n" ? end - 1 : end);
  const lines = value.slice(a, b).split("\n");
  const all = lines.every((l) => l.startsWith(prefix));
  const out = lines.map((l) => (all ? l.slice(prefix.length) : l.startsWith(prefix) ? l : prefix + l)).join("\n");
  return { value: value.slice(0, a) + out + value.slice(b), start: a, end: a + out.length };
}

export function applyFormat(action: FormatAction, value: string, start: number, end: number, ph: Placeholders): Edit {
  switch (action) {
    case "bold":
      return wrap(value, start, end, "**", ph.text);
    case "italic":
      return wrap(value, start, end, "*", ph.text);
    case "heading": {
      const a = lineStart(value, start);
      const b = lineEnd(value, start);
      const line = value.slice(a, b);
      const m = /^(#{1,6})[ \t]+/.exec(line);
      const level = m ? m[1].length : 0;
      const rest = m ? line.slice(m[0].length) : line;
      const next = level >= 6 ? "" : "#".repeat(level + 1) + " ";
      const newLine = next + rest;
      const delta = newLine.length - line.length;
      return { value: value.slice(0, a) + newLine + value.slice(b), start: Math.max(a, start + delta), end: Math.max(a, end + delta) };
    }
    case "link": {
      const sel = value.slice(start, end);
      if (/^(https?:\/\/|mailto:)\S+$/i.test(sel)) {
        const text = `[${ph.text}](${sel})`;
        return { value: value.slice(0, start) + text + value.slice(end), start: start + 1, end: start + 1 + ph.text.length };
      }
      const label = sel || ph.text;
      const text = `[${label}](${ph.link})`;
      const urlStart = start + label.length + 3;
      return sel
        ? { value: value.slice(0, start) + text + value.slice(end), start: urlStart, end: urlStart + ph.link.length }
        : { value: value.slice(0, start) + text + value.slice(end), start: start + 1, end: start + 1 + label.length };
    }
    case "code": {
      const sel = value.slice(start, end);
      if (sel.includes("\n")) {
        const needLead = start > 0 && value[start - 1] !== "\n";
        const block = `${needLead ? "\n" : ""}\`\`\`\n${sel.replace(/\n$/, "")}\n\`\`\`${value[end] === "\n" || end >= value.length ? "" : "\n"}`;
        return { value: value.slice(0, start) + block + value.slice(end), start: start + (needLead ? 1 : 0) + 4, end: start + (needLead ? 1 : 0) + 4 + sel.replace(/\n$/, "").length };
      }
      return wrap(value, start, end, "`", ph.text);
    }
    case "ul":
      return prefixLines(value, start, end, "- ");
    case "quote":
      return prefixLines(value, start, end, "> ");
    case "table": {
      const c = (n: number) => `${ph.col} ${n}`;
      const table = `| ${c(1)} | ${c(2)} | ${c(3)} |\n| --- | --- | --- |\n|  |  |  |\n`;
      const lead = start > 0 && value[start - 1] !== "\n" ? "\n" : "";
      const at = start + lead.length;
      return { value: value.slice(0, start) + lead + table + value.slice(end), start: at + 2, end: at + 2 + c(1).length };
    }
  }
}
