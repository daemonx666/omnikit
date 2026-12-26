// Highlight the already formatted document without parsing or serializing its values again.
// Bound the number of DOM nodes, falling back to a single native text node on large inputs.
export type Token = { type: "field" | "value" | "literal" | "number" | "punct"; text: string };
export function tokens(source: string): Token[] | null {
  if (!source || source.length > 160_000) return null;
  const out: Token[] = [];
  const re = /"(?:\\.|[^"\\])*"|-?(?:0|[1-9]\d*)(?:\.\d+)?(?:[eE][+-]?\d+)?|true|false|null|[{}[\]:,\s]+/gy;
  let index = 0;
  while (index < source.length) {
    const part = re.exec(source);
    if (!part || out.length >= 6500) return null;
    const text = part[0];
    index = re.lastIndex;
    let type: Token["type"] = "punct";
    if (text[0] === '"') {
      let end = index;
      while (end < source.length && /\s/.test(source[end])) end++;
      type = source[end] === ":" ? "field" : "value";
    } else if (/^[tfn]/.test(text)) type = "literal";
    else if (/^[\d-]/.test(text)) type = "number";
    out.push({ type, text });
  }
  return out;
}
