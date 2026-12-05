/**
 * Clipboard detection: guess what a copied string is and which tool fits.
 * Runs locally on every window focus, so every check must be cheap.
 */
export type DetectedKind = "json" | "jwt" | "timestamp" | "url" | "color" | "base64";

export interface Detection {
  kind: DetectedKind;
  toolId: string;
}

const MAX_LEN = 200_000;

function isJson(s: string): boolean {
  if (!/^[[{]/.test(s) || !/[\]}]$/.test(s)) return false;
  try {
    JSON.parse(s);
    return true;
  } catch {
    return false;
  }
}

function b64urlDecode(part: string): string | null {
  try {
    const b = part.replace(/-/g, "+").replace(/_/g, "/");
    return atob(b + "=".repeat((4 - (b.length % 4)) % 4));
  } catch {
    return null;
  }
}

function isJwt(s: string): boolean {
  const parts = s.split(".");
  if (parts.length !== 3 || !/^[A-Za-z0-9_-]+$/.test(parts[0]) || !/^[A-Za-z0-9_-]+$/.test(parts[1])) return false;
  const header = b64urlDecode(parts[0]);
  if (!header) return false;
  try {
    return typeof JSON.parse(header).alg === "string";
  } catch {
    return false;
  }
}

/** Unix seconds or milliseconds between 2000-01-01 and 2100-01-01. */
function isTimestamp(s: string): boolean {
  if (!/^\d{10}(\d{3})?$/.test(s)) return false;
  const ms = s.length === 10 ? Number(s) * 1000 : Number(s);
  return ms >= 946_684_800_000 && ms < 4_102_444_800_000;
}

const isUrl = (s: string) => /^https?:\/\/[^\s/$.?#].[^\s]*$/i.test(s);

const isColor = (s: string) =>
  /^#([0-9a-f]{3}|[0-9a-f]{4}|[0-9a-f]{6}|[0-9a-f]{8})$/i.test(s) ||
  /^(rgb|rgba|hsl|hsla|oklch)\(\s*[\d.%\s,/-]+\)$/i.test(s);

/** Plausible standard Base64 that decodes to mostly printable text. */
function isBase64(s: string): boolean {
  if (s.length < 16 || s.length % 4 !== 0 || !/^[A-Za-z0-9+/]+={0,2}$/.test(s)) return false;
  if (/^[a-z]+$/i.test(s) || /^\d+$/.test(s)) return false; // plain words or numbers
  try {
    const bin = atob(s);
    let printable = 0;
    for (let i = 0; i < bin.length; i++) {
      const c = bin.charCodeAt(i);
      if (c === 9 || c === 10 || c === 13 || (c >= 32 && c < 127) || c >= 0xc0) printable++;
    }
    return printable / bin.length > 0.9;
  } catch {
    return false;
  }
}

export function detect(raw: string | null | undefined): Detection | null {
  if (!raw) return null;
  const s = raw.trim();
  if (!s || s.length > MAX_LEN) return null;
  if (isJson(s)) return { kind: "json", toolId: "dev.json-format" };
  if (isJwt(s)) return { kind: "jwt", toolId: "dev.jwt" };
  if (isTimestamp(s)) return { kind: "timestamp", toolId: "dev.timestamp" };
  if (isUrl(s)) return { kind: "url", toolId: "dev.url" };
  if (isColor(s)) return { kind: "color", toolId: "design.color-convert" };
  if (isBase64(s)) return { kind: "base64", toolId: "dev.base64" };
  return null;
}
