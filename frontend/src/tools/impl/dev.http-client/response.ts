// Helpers for showing a response body.
export type BodyView = "empty" | "json" | "text" | "image" | "binary";

export function decodeB64(b64: string): Uint8Array {
  const bin = atob(b64);
  const out = new Uint8Array(bin.length);
  for (let i = 0; i < bin.length; i++) out[i] = bin.charCodeAt(i);
  return out;
}

const IMAGE_TYPES = new Set([
  "image/png",
  "image/jpeg",
  "image/jpg",
  "image/gif",
  "image/webp",
  "image/bmp",
  "image/svg+xml",
  "image/x-icon",
  "image/vnd.microsoft.icon",
  "image/avif",
]);

export function mimeOf(contentType: string): string {
  return contentType.split(";")[0].trim().toLowerCase();
}

export function charsetOf(contentType: string): string {
  const m = /charset\s*=\s*"?([\w.:-]+)"?/i.exec(contentType);
  return m ? m[1].toLowerCase() : "";
}

function isTextMime(mime: string): boolean {
  return (
    mime.startsWith("text/") ||
    mime === "application/json" ||
    mime === "application/xml" ||
    mime === "application/javascript" ||
    mime === "application/x-www-form-urlencoded" ||
    mime === "application/yaml" ||
    mime === "application/graphql" ||
    mime.endsWith("+json") ||
    mime.endsWith("+xml")
  );
}

function looksLikeUtf8Text(bytes: Uint8Array): boolean {
  const n = Math.min(bytes.length, 4096);
  for (let i = 0; i < n; i++) if (bytes[i] === 0) return false;
  try {
    // Cut at 4096 may split a character: stream mode tolerates a trailing partial sequence.
    new TextDecoder("utf-8", { fatal: true }).decode(bytes.subarray(0, n), { stream: true });
    return true;
  } catch {
    return false;
  }
}

export function classify(contentType: string, bytes: Uint8Array): BodyView {
  if (bytes.length === 0) return "empty";
  const mime = mimeOf(contentType);
  if (IMAGE_TYPES.has(mime)) return "image";
  if (mime === "application/json" || mime.endsWith("+json")) return "json";
  if (isTextMime(mime)) return "text";
  if (!mime || mime === "application/octet-stream" || mime === "binary/octet-stream") {
    if (looksLikeUtf8Text(bytes)) {
      const t = new TextDecoder().decode(bytes.subarray(0, 4096)).trimStart();
      return t.startsWith("{") || t.startsWith("[") ? "json" : "text";
    }
  }
  return "binary";
}

export function decodeText(bytes: Uint8Array, contentType: string): string {
  const cs = charsetOf(contentType) || "utf-8";
  try {
    return new TextDecoder(cs).decode(bytes);
  } catch {
    return new TextDecoder("utf-8").decode(bytes);
  }
}

/** Space-separated hex + ASCII dump of the first `max` bytes, 16 per line. */
export function hexDump(bytes: Uint8Array, max = 512): string {
  const lines: string[] = [];
  const n = Math.min(bytes.length, max);
  for (let off = 0; off < n; off += 16) {
    const chunk = bytes.subarray(off, Math.min(off + 16, n));
    const hex = Array.from(chunk, (b) => b.toString(16).padStart(2, "0")).join(" ");
    const ascii = Array.from(chunk, (b) => (b >= 0x20 && b < 0x7f ? String.fromCharCode(b) : ".")).join("");
    lines.push(`${off.toString(16).padStart(8, "0")}  ${hex.padEnd(47, " ")}  ${ascii}`);
  }
  return lines.join("\n");
}

export const MAX_PRETTY_CHARS = 2_000_000;
export const MAX_JSON_DEPTH = 64;
export const MAX_JSON_TOKENS = 50_000;

/** String-aware preflight before JSON.parse / indentation can allocate a deep tree. */
export function jsonShapeWithinBudget(text: string, maxDepth = MAX_JSON_DEPTH, maxTokens = MAX_JSON_TOKENS): boolean {
  let depth = 0;
  let tokens = 0;
  for (let i = 0; i < text.length; i++) {
    const char = text[i];
    if (char === '"') {
      if (++tokens > maxTokens) return false;
      for (i++; i < text.length && text[i] !== '"'; i++) if (text[i] === "\\") i++;
    } else if (char === "{" || char === "[") {
      if (++depth > maxDepth || ++tokens > maxTokens) return false;
    } else if (char === "}" || char === "]") {
      depth = Math.max(0, depth - 1);
    } else if (char === "," || char === ":") {
      if (++tokens > maxTokens) return false;
    }
  }
  return true;
}

/**
 * Lossless bounded formatting. null means invalid JSON or a safety budget was
 * reached; callers keep raw text available. Parsed Number values are never used.
 */
export function prettyJson(
  text: string,
  indent = 2,
  limits: { maxInput?: number; maxChars?: number; maxDepth?: number; maxTokens?: number } = {},
): string | null {
  const maxChars = limits.maxChars ?? MAX_PRETTY_CHARS;
  if (!Number.isInteger(indent) || indent < 0 || indent > 8 || text.length > (limits.maxInput ?? MAX_PRETTY_CHARS))
    return null;
  if (!jsonShapeWithinBudget(text, limits.maxDepth ?? MAX_JSON_DEPTH, limits.maxTokens ?? MAX_JSON_TOKENS)) return null;
  try {
    JSON.parse(text);
  } catch {
    return null;
  }
  const pad = " ".repeat(indent);
  const chunks: string[] = [];
  let chars = 0;
  let level = 0;
  let i = 0;
  const write = (part: string) => {
    chars += part.length;
    if (chars > maxChars) throw new RangeError("JSON_PRETTY_LIMIT");
    chunks.push(part);
  };
  const nl = () => "\n" + pad.repeat(level);
  try {
    while (i < text.length) {
      const char = text[i];
      if (char === '"') {
        let end = i + 1;
        while (end < text.length && text[end] !== '"') end += text[end] === "\\" ? 2 : 1;
        write(text.slice(i, end + 1));
        i = end + 1;
      } else if (char === "{" || char === "[") {
        let next = i + 1;
        while (next < text.length && /\s/u.test(text[next])) next++;
        if (text[next] === (char === "{" ? "}" : "]")) {
          write(char + text[next]);
          i = next + 1;
        } else {
          level++;
          write(char + nl());
          i++;
        }
      } else if (char === "}" || char === "]") {
        level--;
        write(nl() + char);
        i++;
      } else if (char === ",") {
        write("," + nl());
        i++;
      } else if (char === ":") {
        write(": ");
        i++;
      } else if (/\s/u.test(char)) i++;
      else {
        let end = i + 1;
        while (end < text.length && !/[\s,}\]]/u.test(text[end])) end++;
        write(text.slice(i, end));
        i = end;
      }
    }
    return chunks.join("");
  } catch {
    return null;
  }
}

export function formatMs(ms: number, locale = "en"): string {
  if (!Number.isFinite(ms)) return "—";
  if (ms >= 1000) return `${(ms / 1000).toLocaleString(locale, { maximumFractionDigits: 2 })} s`;
  return `${ms.toLocaleString(locale, { maximumFractionDigits: ms < 10 ? 1 : 0 })} ms`;
}
