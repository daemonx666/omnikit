import { describe, expect, it } from "vitest";
import { ALGOS, encodeUtf8, formatDigest, hashBlob, hashBytes, matchExpected, type Algo } from "./hash";

const hex = async (algo: Algo, text: string, key?: string) =>
  formatDigest((await hashBytes(encodeUtf8(text), [algo], key === undefined ? undefined : encodeUtf8(key)))[0].bytes, "hex");

describe("text hashes", () => {
  it("matches known vectors", async () => {
    expect(await hex("md5", "")).toBe("d41d8cd98f00b204e9800998ecf8427e");
    expect(await hex("md5", "abc")).toBe("900150983cd24fb0d6963f7d28e17f72");
    expect(await hex("sha1", "abc")).toBe("a9993e364706816aba3e25717850c26c9cd0d89d");
    expect(await hex("sha256", "abc")).toBe("ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad");
    expect(await hex("sha3-256", "abc")).toBe("3a985da74fe225b2045c172d6bd390bd855f086e3e9d525b46bfe24511431532");
    expect(await hex("crc32", "123456789")).toBe("cbf43926");
    expect(await hex("sha3-256", "")).toBe("a7ffc6f8bf1ed76651c14756a061d662f580ff4de43b49fa82d80a4b80f8434a");
  });
  it("agrees with WebCrypto for SHA-2 on Unicode text", async () => {
    const text = "你好，世界 😀";
    for (const [algo, name] of [["sha1", "SHA-1"], ["sha256", "SHA-256"], ["sha384", "SHA-384"], ["sha512", "SHA-512"]] as const) {
      const want = formatDigest(new Uint8Array(await crypto.subtle.digest(name, encodeUtf8(text))), "hex");
      expect(await hex(algo, text), algo).toBe(want);
    }
  });
  it("produces the right output length for every algorithm", async () => {
    const lens: Record<Algo, number> = { md5: 16, sha1: 20, sha256: 32, sha384: 48, sha512: 64, "sha3-256": 32, "sha3-512": 64, crc32: 4 };
    const res = await hashBytes(encodeUtf8("x"), ALGOS.map((a) => a.id));
    for (const r of res) expect(r.bytes.length, r.algo).toBe(lens[r.algo]);
  });
  it("formats hex lower/upper and Base64", () => {
    const b = new Uint8Array([0xde, 0xad, 0xbe, 0xef]);
    expect(formatDigest(b, "hex")).toBe("deadbeef");
    expect(formatDigest(b, "HEX")).toBe("DEADBEEF");
    expect(formatDigest(b, "base64")).toBe("3q2+7w==");
  });
});

describe("HMAC", () => {
  it("matches WebCrypto HMAC", async () => {
    for (const [algo, hash] of [["sha1", "SHA-1"], ["sha256", "SHA-256"], ["sha384", "SHA-384"], ["sha512", "SHA-512"]] as const) {
      const k = await crypto.subtle.importKey("raw", encodeUtf8("secret key 密钥"), { name: "HMAC", hash }, false, ["sign"]);
      const want = formatDigest(new Uint8Array(await crypto.subtle.sign("HMAC", k, encodeUtf8("message 消息"))), "hex");
      expect(await hex(algo, "message 消息", "secret key 密钥"), algo).toBe(want);
    }
  });
  it("matches the RFC 2202 MD5 vector", async () => {
    const key = new Uint8Array(16).fill(0x0b);
    const r = await hashBytes(encodeUtf8("Hi There"), ["md5"], key);
    expect(formatDigest(r[0].bytes, "hex")).toBe("9294727a3638bb1c13f48ef8158bfc9d");
  });
  it("works with an empty key and refuses unsupported algorithms", async () => {
    expect(await hex("sha256", "", "")).toBe("b613679a0814d9ec772f95d778c35fc5ff1697c493715653c6c712144292c5ad");
    await expect(hashBytes(encodeUtf8("x"), ["crc32"], encodeUtf8("k"))).rejects.toThrow();
  });
});

describe("file hashing", () => {
  it("streams chunks and matches the one-shot hash", async () => {
    const size = 10 * 1024 * 1024 + 123;
    const data = new Uint8Array(size).map((_, i) => (i * 31 + (i >> 8)) & 255);
    const blob = new Blob([data]);
    const progress: number[] = [];
    const algos: Algo[] = ["md5", "sha256", "sha3-256", "crc32"];
    const streamed = await hashBlob(blob, algos, { chunkSize: 1024 * 1024, onProgress: (d) => progress.push(d) });
    const direct = await hashBytes(data, algos);
    for (let i = 0; i < algos.length; i++) expect(formatDigest(streamed[i].bytes, "hex"), algos[i]).toBe(formatDigest(direct[i].bytes, "hex"));
    expect(progress[0]).toBe(0);
    expect(progress.at(-1)).toBe(size);
    expect(progress.length).toBe(12); // 0 + 11 chunks
    expect(progress.every((p, i) => i === 0 || p > progress[i - 1])).toBe(true);
  }, 60000);
  it("hashes an empty file and supports HMAC and cancel", async () => {
    const empty = await hashBlob(new Blob([]), ["sha256"]);
    expect(formatDigest(empty[0].bytes, "hex")).toBe("e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855");
    const mac = await hashBlob(new Blob([encodeUtf8("message")]), ["sha256"], { hmacKey: encodeUtf8("key") });
    expect(formatDigest(mac[0].bytes, "hex")).toBe(await hex("sha256", "message", "key"));
    const ctl = new AbortController();
    ctl.abort();
    await expect(hashBlob(new Blob([encodeUtf8("x")]), ["md5"], { signal: ctl.signal })).rejects.toThrow();
  });
});

describe("compare", () => {
  it("matches hex in any case, with spaces/0x, and Base64", async () => {
    const res = await hashBytes(encodeUtf8("abc"), ["md5", "sha256"]);
    expect(matchExpected("900150983CD24FB0D6963F7D28E17F72", res)).toBe("md5");
    expect(matchExpected("  9001 5098 3cd2 4fb0 d696 3f7d 28e1 7f72\n", res)).toBe("md5");
    expect(matchExpected("0x900150983cd24fb0d6963f7d28e17f72", res)).toBe("md5");
    const b64 = formatDigest(res[1].bytes, "base64");
    expect(b64).toBe("ungWv48Bz+pBQUDeXa4iI7ADYaOWF3qctBD/YfIAFa0=");
    expect(matchExpected(b64, res)).toBe("sha256");
    expect(matchExpected(b64.replace(/\+/g, "-").replace(/\//g, "_").replace(/=+$/, ""), res)).toBe("sha256");
  });
  it("reports mismatches and empty input", async () => {
    const res = await hashBytes(encodeUtf8("abc"), ["md5"]);
    expect(matchExpected("900150983cd24fb0d6963f7d28e17f73", res)).toBeNull();
    expect(matchExpected("", res)).toBeNull();
    expect(matchExpected("zzzz!", res)).toBeNull();
  });
});
