export interface EncodeOptions {
  urlSafe: boolean;
  /** keep "=" padding */
  padding: boolean;
}

export type Decoded = { ok: true; bytes: Uint8Array } | { ok: false; reason: "empty" | "chars" | "length" | "padding"; index?: number };

export function bytesToBase64(bytes: Uint8Array, o: EncodeOptions = { urlSafe: false, padding: true }): string {
  const parts: string[] = [];
  // chunk sizes are multiples of 3 bytes, so no padding appears inside the joined string
  for (let i = 0; i < bytes.length; i += 0x6000) {
    parts.push(btoa(String.fromCharCode(...bytes.subarray(i, i + 0x6000))));
  }
  let s = parts.join("");
  if (o.urlSafe) s = s.replace(/\+/g, "-").replace(/\//g, "_");
  if (!o.padding) s = s.replace(/=+$/, "");
  return s;
}

export function encodeText(text: string, o: EncodeOptions): string {
  return bytesToBase64(new TextEncoder().encode(text), o);
}

/** Strip a leading `data:...;base64,` prefix. Returns the mime type if there was one. */
export function stripDataUrl(s: string): { payload: string; mime?: string } {
  const m = /^\s*data:([^;,]*)((?:;[^;,]*)*?);base64,/i.exec(s);
  if (!m) return { payload: s };
  return { payload: s.slice(m[0].length), mime: m[1] || undefined };
}

/** Strict decoder: accepts standard and URL-safe alphabets, optional padding, ignores whitespace. */
export function decodeBase64(input: string): Decoded {
  const s = stripDataUrl(input).payload.replace(/\s+/g, "");
  if (!s) return { ok: false, reason: "empty" };
  const bad = s.search(/[^A-Za-z0-9+/_=-]/);
  if (bad !== -1) return { ok: false, reason: "chars", index: bad };
  const eq = s.indexOf("=");
  if (eq !== -1 && !/^=+$/.test(s.slice(eq))) return { ok: false, reason: "padding", index: eq };
  const body = eq === -1 ? s : s.slice(0, eq);
  const pad = eq === -1 ? 0 : s.length - eq;
  if (pad > 2 || (eq !== -1 && s.length % 4 !== 0)) return { ok: false, reason: "padding", index: eq };
  if (body.length % 4 === 1) return { ok: false, reason: "length" };
  const std = body.replace(/-/g, "+").replace(/_/g, "/");
  const padded = std + "=".repeat((4 - (std.length % 4)) % 4);
  let bin: string;
  try {
    bin = atob(padded);
  } catch {
    return { ok: false, reason: "chars" };
  }
  const bytes = new Uint8Array(bin.length);
  for (let i = 0; i < bin.length; i++) bytes[i] = bin.charCodeAt(i);
  return { ok: true, bytes };
}

/** Strict UTF-8 decoding; null when the bytes are not valid UTF-8 text. */
export function bytesToText(bytes: Uint8Array): string | null {
  try {
    return new TextDecoder("utf-8", { fatal: true }).decode(bytes);
  } catch {
    return null;
  }
}

export function detectImage(b: Uint8Array): string | null {
  const at = (i: number, ...v: number[]) => v.every((x, k) => b[i + k] === x);
  if (b.length >= 8 && at(0, 0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a)) return "image/png";
  if (b.length >= 3 && at(0, 0xff, 0xd8, 0xff)) return "image/jpeg";
  if (b.length >= 6 && (at(0, 0x47, 0x49, 0x46, 0x38, 0x37, 0x61) || at(0, 0x47, 0x49, 0x46, 0x38, 0x39, 0x61))) return "image/gif";
  if (b.length >= 12 && at(0, 0x52, 0x49, 0x46, 0x46) && at(8, 0x57, 0x45, 0x42, 0x50)) return "image/webp";
  if (b.length >= 26 && at(0, 0x42, 0x4d)) return "image/bmp";
  if (b.length >= 4 && at(0, 0x00, 0x00, 0x01, 0x00)) return "image/x-icon";
  if (b.length >= 12 && at(4, 0x66, 0x74, 0x79, 0x70) && (at(8, 0x61, 0x76, 0x69, 0x66) || at(8, 0x61, 0x76, 0x69, 0x73))) return "image/avif";
  return null;
}

export const EXT: Record<string, string> = {
  "image/png": "png",
  "image/jpeg": "jpg",
  "image/gif": "gif",
  "image/webp": "webp",
  "image/bmp": "bmp",
  "image/x-icon": "ico",
  "image/avif": "avif",
};

export function toDataUrl(bytes: Uint8Array, mime: string): string {
  return `data:${mime};base64,${bytesToBase64(bytes)}`;
}

/**
 * Guess which way to convert: valid Base64 that decodes to readable UTF-8 text means "decode",
 * anything else means "encode".
 */
export function detectDirection(input: string): "encode" | "decode" {
  const t = input.trim();
  if (t.length < 4) return "encode";
  const d = decodeBase64(t);
  if (!d.ok) return "encode";
  const text = bytesToText(d.bytes);
  if (text === null) return "encode";
  if (/[\u0000-\u0008\u000e-\u001f\u007f-\u009f�]/.test(text)) return "encode";
  return "decode";
}
