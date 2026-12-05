/** JWT decoding and local signature verification (WebCrypto). Nothing leaves the machine. */

export interface Decoded {
  header: unknown;
  payload: unknown;
  headerText: string;
  payloadText: string;
  alg: string;
  signingInput: string;
  signature: string;
}

export type DecodeError = { key: "parts" | "header" | "payload" | "base64"; part?: string; message?: string };
export type DecodeResult = { ok: true; value: Decoded } | { ok: false; error: DecodeError };

export function b64urlToBytes(s: string): Uint8Array | null {
  if (!/^[A-Za-z0-9_-]*$/.test(s) || s.length % 4 === 1) return null;
  const std = s.replace(/-/g, "+").replace(/_/g, "/");
  const bin = atob(std + "=".repeat((4 - (std.length % 4)) % 4));
  const out = new Uint8Array(bin.length);
  for (let i = 0; i < bin.length; i++) out[i] = bin.charCodeAt(i);
  return out;
}

export function bytesToB64url(b: Uint8Array): string {
  let bin = "";
  for (const x of b) bin += String.fromCharCode(x);
  return btoa(bin).replace(/\+/g, "-").replace(/\//g, "_").replace(/=+$/, "");
}

function decodePart(part: string, which: "header" | "payload"): { ok: true; value: unknown; text: string } | { ok: false; error: DecodeError } {
  const bytes = b64urlToBytes(part);
  if (!bytes) return { ok: false, error: { key: "base64", part: which } };
  let text: string;
  try {
    text = new TextDecoder("utf-8", { fatal: true }).decode(bytes);
  } catch {
    return { ok: false, error: { key: which } };
  }
  try {
    const value = JSON.parse(text);
    return { ok: true, value, text: JSON.stringify(value, null, 2) };
  } catch (e) {
    return { ok: false, error: { key: which, message: e instanceof Error ? e.message : String(e) } };
  }
}

/** Accepts the bare token, a "Bearer " prefix, an "Authorization:" header line, or surrounding quotes. */
export function cleanToken(input: string): string {
  return input
    .trim()
    .replace(/^authorization:\s*/i, "")
    .replace(/^bearer\s+/i, "")
    .replace(/^["']|["']$/g, "")
    .replace(/\s+/g, "");
}

export function decodeJwt(input: string): DecodeResult {
  const token = cleanToken(input);
  const parts = token.split(".");
  if (parts.length !== 3) return { ok: false, error: { key: "parts" } };
  const h = decodePart(parts[0], "header");
  if (!h.ok) return h;
  const p = decodePart(parts[1], "payload");
  if (!p.ok) return p;
  const alg = h.value && typeof h.value === "object" && typeof (h.value as any).alg === "string" ? (h.value as any).alg : "";
  return {
    ok: true,
    value: {
      header: h.value,
      payload: p.value,
      headerText: h.text,
      payloadText: p.text,
      alg,
      signingInput: `${parts[0]}.${parts[1]}`,
      signature: parts[2],
    },
  };
}

// ---------- time claims ----------

export type TimeState = "valid" | "expired" | "notYet";
export interface TimeClaim {
  name: "iat" | "nbf" | "exp";
  seconds: number;
  date: Date;
}

export function timeClaims(payload: unknown): TimeClaim[] {
  if (!payload || typeof payload !== "object") return [];
  const out: TimeClaim[] = [];
  for (const name of ["iat", "nbf", "exp"] as const) {
    const v = (payload as Record<string, unknown>)[name];
    if (typeof v === "number" && Number.isFinite(v)) {
      const date = new Date(v * 1000);
      if (!Number.isNaN(date.getTime())) out.push({ name, seconds: v, date });
    }
  }
  return out;
}

export function timeState(payload: unknown, now: number = Date.now()): TimeState {
  const claims = timeClaims(payload);
  const exp = claims.find((c) => c.name === "exp");
  const nbf = claims.find((c) => c.name === "nbf");
  if (exp && exp.seconds * 1000 <= now) return "expired";
  if (nbf && nbf.seconds * 1000 > now) return "notYet";
  return "valid";
}

// ---------- signature verification ----------

export type VerifyResult =
  | { state: "valid" }
  | { state: "invalid" }
  | { state: "none" } // alg "none": nothing to verify
  | { state: "error"; key: "noKey" | "badKey" | "unsupported" | "badSignature" | "badPem"; message?: string };

const HS = { HS256: "SHA-256", HS384: "SHA-384", HS512: "SHA-512" } as const;
const RS = { RS256: "SHA-256", RS384: "SHA-384", RS512: "SHA-512" } as const;
const PS = { PS256: ["SHA-256", 32], PS384: ["SHA-384", 48], PS512: ["SHA-512", 64] } as const;
const ES = { ES256: ["SHA-256", "P-256"], ES384: ["SHA-384", "P-384"], ES512: ["SHA-512", "P-521"] } as const;

export const SUPPORTED_ALGS = [...Object.keys(HS), ...Object.keys(RS), ...Object.keys(PS), ...Object.keys(ES)];
export const isSymmetric = (alg: string) => alg in HS;

export function pemToDer(pem: string): Uint8Array | null {
  const m = /-----BEGIN ([A-Z0-9 ]+)-----([\s\S]*?)-----END \1-----/.exec(pem);
  if (!m) return null;
  const body = m[2].replace(/\s+/g, "");
  if (!/^[A-Za-z0-9+/]*={0,2}$/.test(body) || !body) return null;
  const bin = atob(body);
  const out = new Uint8Array(bin.length);
  for (let i = 0; i < bin.length; i++) out[i] = bin.charCodeAt(i);
  return out;
}

const subtle = () => globalThis.crypto.subtle;
const buf = (b: Uint8Array) => b as unknown as BufferSource;

/**
 * Verify `signingInput` against `signature` (base64url).
 * HS: key is the secret (text, or Base64/Base64url when secretIsBase64).
 * RS, PS and ES: key is a PEM public key ("BEGIN PUBLIC KEY") or a JWK JSON object.
 */
export async function verifyJwt(
  d: Pick<Decoded, "alg" | "signingInput" | "signature">,
  key: string,
  opts: { secretIsBase64?: boolean } = {},
): Promise<VerifyResult> {
  const alg = d.alg;
  if (alg === "none" || alg === "") return { state: "none" };
  if (!SUPPORTED_ALGS.includes(alg)) return { state: "error", key: "unsupported", message: alg };
  const sig = b64urlToBytes(d.signature);
  if (!sig) return { state: "error", key: "badSignature" };
  if (!key.trim()) return { state: "error", key: "noKey" };
  const data = new TextEncoder().encode(d.signingInput);
  try {
    if (alg in HS) {
      let secret: Uint8Array;
      if (opts.secretIsBase64) {
        const b = b64urlToBytes(key.trim().replace(/\+/g, "-").replace(/\//g, "_").replace(/=+$/, ""));
        if (!b) return { state: "error", key: "badKey" };
        secret = b;
      } else secret = new TextEncoder().encode(key);
      const k = await subtle().importKey("raw", buf(secret), { name: "HMAC", hash: HS[alg as keyof typeof HS] }, false, ["verify"]);
      return (await subtle().verify("HMAC", k, buf(sig), buf(data))) ? { state: "valid" } : { state: "invalid" };
    }

    const params =
      alg in RS
        ? { name: "RSASSA-PKCS1-v1_5", hash: RS[alg as keyof typeof RS] }
        : alg in PS
          ? { name: "RSA-PSS", hash: PS[alg as keyof typeof PS][0] }
          : { name: "ECDSA", namedCurve: ES[alg as keyof typeof ES][1] };
    let k: CryptoKey;
    if (key.trim().startsWith("{")) {
      let jwk: JsonWebKey;
      try {
        jwk = JSON.parse(key);
      } catch (e) {
        return { state: "error", key: "badKey", message: e instanceof Error ? e.message : String(e) };
      }
      delete jwk.d; // never need a private part
      k = await subtle().importKey("jwk", jwk, params as any, false, ["verify"]);
    } else {
      const der = pemToDer(key);
      if (!der) return { state: "error", key: "badPem" };
      if (/BEGIN (RSA )?PRIVATE KEY|BEGIN EC PRIVATE KEY/.test(key)) return { state: "error", key: "badKey", message: "private key" };
      k = await subtle().importKey("spki", buf(der), params as any, false, ["verify"]);
    }
    const verifyParams =
      alg in RS
        ? { name: "RSASSA-PKCS1-v1_5" }
        : alg in PS
          ? { name: "RSA-PSS", saltLength: PS[alg as keyof typeof PS][1] }
          : { name: "ECDSA", hash: ES[alg as keyof typeof ES][0] };
    // ECDSA signatures in JWS are raw r||s, which is what WebCrypto expects.
    return (await subtle().verify(verifyParams as any, k, buf(sig), buf(data))) ? { state: "valid" } : { state: "invalid" };
  } catch (e) {
    return { state: "error", key: "badKey", message: e instanceof Error ? e.message : String(e) };
  }
}
