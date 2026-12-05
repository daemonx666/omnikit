// Helpers for showing a response body.
export type BodyView = "empty" | "json" | "text" | "image" | "binary";

export function decodeB64(b64: string): Uint8Array {
  const bin = atob(b64);
  const out = new Uint8Array(bin.length);
  for (let i = 0; i < bin.length; i++) out[i] = bin.charCodeAt(i);
  return out;
}

const IMAGE_TYPES = new Set(["image/png", "image/jpeg", "image/jpg", "image/gif", "image/webp", "image/bmp", "image/svg+xml", "image/x-icon", "image/vnd.microsoft.icon", "image/avif"]);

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

/**
 * Re-indent JSON text without parsing numbers, so big integers and number spelling (1.0, 1e5) stay exactly as sent.
 * Returns null when the text is not valid JSON.
 */
export function prettyJson(text: string, indent = 2): string | null {
  try {
    JSON.parse(text);
  } catch {
    return null;
  }
  const pad = " ".repeat(indent);
  let out = "";
  let level = 0;
  let i = 0;
  const n = text.length;
  const nl = () => "\n" + pad.repeat(level);
  while (i < n) {
    const c = text[i];
    if (c === '"') {
      let j = i + 1;
      while (j < n && text[j] !== '"') j += text[j] === "\\" ? 2 : 1;
      out += text.slice(i, j + 1);
      i = j + 1;
    } else if (c === "{" || c === "[") {
      let j = i + 1;
      while (j < n && /\s/.test(text[j])) j++;
      if (text[j] === (c === "{" ? "}" : "]")) {
        out += c + text[j];
        i = j + 1;
      } else {
        level++;
        out += c + nl();
        i++;
      }
    } else if (c === "}" || c === "]") {
      level--;
      out += nl() + c;
      i++;
    } else if (c === ",") {
      out += "," + nl();
      i++;
    } else if (c === ":") {
      out += ": ";
      i++;
    } else if (/\s/.test(c)) {
      i++;
    } else {
      out += c;
      i++;
    }
  }
  return out;
}

export function formatMs(ms: number, locale = "en"): string {
  if (!Number.isFinite(ms)) return "—";
  if (ms >= 1000) return `${(ms / 1000).toLocaleString(locale, { maximumFractionDigits: 2 })} s`;
  return `${ms.toLocaleString(locale, { maximumFractionDigits: ms < 10 ? 1 : 0 })} ms`;
}
