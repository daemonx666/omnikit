export const PREFIX = "OKENC1:";
export const ITERATIONS = 600_000;
export const SALT_LEN = 16;
export const IV_LEN = 12;
export const TAG_LEN = 16;

const enc = new TextEncoder();
const dec = new TextDecoder("utf-8", { fatal: true });

export function toBase64(bytes: Uint8Array): string {
  let bin = "";
  for (let i = 0; i < bytes.length; i += 0x8000) bin += String.fromCharCode(...bytes.subarray(i, i + 0x8000));
  return btoa(bin);
}

export function fromBase64(s: string): Uint8Array | null {
  if (!/^[A-Za-z0-9+/]*={0,2}$/.test(s) || s.length % 4 !== 0) return null;
  try {
    const bin = atob(s);
    const out = new Uint8Array(bin.length);
    for (let i = 0; i < bin.length; i++) out[i] = bin.charCodeAt(i);
    return out;
  } catch {
    return null;
  }
}

/** Password bytes: UTF-8 of the NFC-normalized password, so the same text typed on different systems derives the same key. */
const passwordBytes = (password: string) => enc.encode(password.normalize("NFC"));

async function deriveKey(password: string, salt: Uint8Array, usage: KeyUsage[]): Promise<CryptoKey> {
  const base = await crypto.subtle.importKey("raw", passwordBytes(password) as BufferSource, "PBKDF2", false, ["deriveKey"]);
  return crypto.subtle.deriveKey(
    { name: "PBKDF2", hash: "SHA-256", salt: salt as BufferSource, iterations: ITERATIONS },
    base,
    { name: "AES-GCM", length: 256 },
    false,
    usage,
  );
}

/** `OKENC1:` + Base64(salt(16) ‖ iv(12) ‖ ciphertext ‖ tag(16)). A fresh random salt and IV are used on every call. */
export async function encryptText(plain: string, password: string): Promise<string> {
  const salt = crypto.getRandomValues(new Uint8Array(SALT_LEN));
  const iv = crypto.getRandomValues(new Uint8Array(IV_LEN));
  const key = await deriveKey(password, salt, ["encrypt"]);
  const ct = new Uint8Array(await crypto.subtle.encrypt({ name: "AES-GCM", iv: iv as BufferSource }, key, enc.encode(plain) as BufferSource));
  const out = new Uint8Array(SALT_LEN + IV_LEN + ct.length);
  out.set(salt, 0);
  out.set(iv, SALT_LEN);
  out.set(ct, SALT_LEN + IV_LEN);
  return PREFIX + toBase64(out);
}

export type DecryptError = "notEncrypted" | "corrupted" | "wrongPasswordOrTampered";
export type DecryptResult = { ok: true; text: string } | { ok: false; error: DecryptError };

export async function decryptText(token: string, password: string): Promise<DecryptResult> {
  const s = token.replace(/\s+/g, "");
  if (!s.startsWith(PREFIX)) return { ok: false, error: "notEncrypted" };
  const raw = fromBase64(s.slice(PREFIX.length));
  if (!raw || raw.length < SALT_LEN + IV_LEN + TAG_LEN) return { ok: false, error: "corrupted" };
  const salt = raw.subarray(0, SALT_LEN);
  const iv = raw.subarray(SALT_LEN, SALT_LEN + IV_LEN);
  const ct = raw.subarray(SALT_LEN + IV_LEN);
  try {
    const key = await deriveKey(password, salt, ["decrypt"]);
    const plain = await crypto.subtle.decrypt({ name: "AES-GCM", iv: iv as BufferSource }, key, ct as BufferSource);
    return { ok: true, text: dec.decode(plain) };
  } catch {
    // AES-GCM cannot tell a wrong password from modified data; both fail authentication.
    return { ok: false, error: "wrongPasswordOrTampered" };
  }
}
