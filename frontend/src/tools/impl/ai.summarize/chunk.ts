// Splitting long text into pieces a model can take in one request.

const SEPARATORS: RegExp[] = [/\n[ \t]*\n/g, /\n/g, /[。！？!?；;]+[ \t]*|\.\s+/g, /\s+/g];

/** Split `text` after every match of `re`, keeping the separators in the parts (lossless). */
function splitKeep(text: string, re: RegExp): string[] {
  const parts: string[] = [];
  let last = 0;
  for (const m of text.matchAll(re)) {
    const end = (m.index ?? 0) + m[0].length;
    if (end > last && end < text.length) {
      parts.push(text.slice(last, end));
      last = end;
    }
  }
  parts.push(text.slice(last));
  return parts;
}

function hardCut(text: string, max: number): string[] {
  const out: string[] = [];
  let i = 0;
  while (i < text.length) {
    let end = Math.min(i + max, text.length);
    // do not split a surrogate pair
    if (end < text.length && /[\uD800-\uDBFF]/.test(text[end - 1])) end--;
    out.push(text.slice(i, end));
    i = end;
  }
  return out;
}

function pieces(text: string, max: number, level = 0): string[] {
  if (text.length <= max) return [text];
  for (let l = level; l < SEPARATORS.length; l++) {
    const parts = splitKeep(text, SEPARATORS[l]);
    if (parts.length > 1) return parts.flatMap((p) => pieces(p, max, l + 1));
  }
  return hardCut(text, max);
}

/**
 * Cut text into chunks of at most `max` characters, preferring paragraph, line and
 * sentence boundaries. Chunks are trimmed; nothing else is lost or changed.
 */
export function chunkText(text: string, max: number): string[] {
  if (max < 1) throw new Error("max must be positive");
  if (text.length <= max) return text.trim() ? [text.trim()] : [];
  const chunks: string[] = [];
  let cur = "";
  for (const p of pieces(text, max)) {
    if (cur && cur.length + p.length > max) {
      chunks.push(cur);
      cur = "";
    }
    cur += p;
  }
  if (cur) chunks.push(cur);
  return chunks.map((c) => c.trim()).filter(Boolean);
}
