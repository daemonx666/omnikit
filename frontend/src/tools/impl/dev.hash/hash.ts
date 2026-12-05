/** Hashing with hash-wasm (lazy imported): text, HMAC, and streamed file hashing. */
import type { IHasher } from "hash-wasm";

export type Algo = "md5" | "sha1" | "sha256" | "sha384" | "sha512" | "sha3-256" | "sha3-512" | "crc32";
export type Encoding = "hex" | "HEX" | "base64";

export const ALGOS: { id: Algo; label: string; hmac: boolean }[] = [
  { id: "md5", label: "MD5", hmac: true },
  { id: "sha1", label: "SHA-1", hmac: true },
  { id: "sha256", label: "SHA-256", hmac: true },
  { id: "sha384", label: "SHA-384", hmac: true },
  { id: "sha512", label: "SHA-512", hmac: true },
  { id: "sha3-256", label: "SHA3-256", hmac: false },
  { id: "sha3-512", label: "SHA3-512", hmac: false },
  { id: "crc32", label: "CRC32", hmac: false },
];

export const HMAC_ALGOS = ALGOS.filter((a) => a.hmac).map((a) => a.id);

async function plainHasher(algo: Algo): Promise<IHasher> {
  const h = await import("hash-wasm");
  switch (algo) {
    case "md5":
      return h.createMD5();
    case "sha1":
      return h.createSHA1();
    case "sha256":
      return h.createSHA256();
    case "sha384":
      return h.createSHA384();
    case "sha512":
      return h.createSHA512();
    case "sha3-256":
      return h.createSHA3(256);
    case "sha3-512":
      return h.createSHA3(512);
    case "crc32":
      return h.createCRC32();
  }
}

/** A fresh incremental hasher; with `hmacKey` it is an HMAC (md5, sha1, sha256/384/512 only). */
export async function createHasher(algo: Algo, hmacKey?: Uint8Array): Promise<IHasher> {
  if (hmacKey === undefined) return plainHasher(algo);
  if (!HMAC_ALGOS.includes(algo)) throw new Error(`HMAC is not available for ${algo}`);
  const h = await import("hash-wasm");
  return h.createHMAC(plainHasher(algo), hmacKey);
}

export function formatDigest(bytes: Uint8Array, enc: Encoding): string {
  if (enc === "base64") {
    let bin = "";
    for (const b of bytes) bin += String.fromCharCode(b);
    return btoa(bin);
  }
  const hex = Array.from(bytes, (b) => b.toString(16).padStart(2, "0")).join("");
  return enc === "HEX" ? hex.toUpperCase() : hex;
}

export interface DigestResult {
  algo: Algo;
  bytes: Uint8Array;
}

export async function hashBytes(data: Uint8Array, algos: Algo[], hmacKey?: Uint8Array): Promise<DigestResult[]> {
  const out: DigestResult[] = [];
  for (const algo of algos) {
    const h = await createHasher(algo, hmacKey);
    h.init();
    h.update(data);
    out.push({ algo, bytes: h.digest("binary") });
  }
  return out;
}

export const encodeUtf8 = (s: string) => new TextEncoder().encode(s);

export const CHUNK_SIZE = 4 * 1024 * 1024;

/**
 * Hash a Blob/File by reading it in chunks and feeding all hashers in one pass,
 * so a multi-GB file never sits in memory.
 */
export async function hashBlob(
  blob: Blob,
  algos: Algo[],
  opts: { hmacKey?: Uint8Array; onProgress?: (done: number, total: number) => void; signal?: AbortSignal; chunkSize?: number } = {},
): Promise<DigestResult[]> {
  const chunk = opts.chunkSize ?? CHUNK_SIZE;
  const hashers = await Promise.all(algos.map((a) => createHasher(a, opts.hmacKey)));
  hashers.forEach((h) => h.init());
  let done = 0;
  opts.onProgress?.(0, blob.size);
  while (done < blob.size) {
    if (opts.signal?.aborted) throw new DOMException("Aborted", "AbortError");
    const buf = new Uint8Array(await blob.slice(done, Math.min(done + chunk, blob.size)).arrayBuffer());
    for (const h of hashers) h.update(buf);
    done += buf.length;
    opts.onProgress?.(done, blob.size);
  }
  return algos.map((algo, i) => ({ algo, bytes: hashers[i].digest("binary") }));
}

/** Which of the results equals the expected value (hex in any case, or Base64 / Base64URL)? */
export function matchExpected(expected: string, results: DigestResult[]): Algo | null {
  const e = expected.trim().replace(/^0x/i, "").replace(/\s+/g, "");
  if (!e) return null;
  const isHex = /^[0-9a-f]+$/i.test(e);
  const b64 = e.replace(/-/g, "+").replace(/_/g, "/").replace(/=+$/, "");
  const isB64 = /^[A-Za-z0-9+/]+$/.test(b64);
  for (const r of results) {
    if (isHex && formatDigest(r.bytes, "hex") === e.toLowerCase()) return r.algo;
    if (isB64 && formatDigest(r.bytes, "base64").replace(/=+$/, "") === b64) return r.algo;
  }
  return null;
}
