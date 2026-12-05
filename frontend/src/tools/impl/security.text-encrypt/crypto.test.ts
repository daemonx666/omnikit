import { describe, expect, it } from "vitest";
import { IV_LEN, PREFIX, SALT_LEN, TAG_LEN, decryptText, encryptText, fromBase64, toBase64 } from "./crypto";

const T = 60_000;

describe("text encryption", () => {
  it("round-trips ASCII, Chinese, emoji and empty text", { timeout: T }, async () => {
    for (const text of ["hello", "你好，世界！", "emoji 😀👨‍👩‍👧‍👦 mix", "", "line1\nline2\r\n\ttab"]) {
      const token = await encryptText(text, "p@ss 密码 🔑");
      expect(token.startsWith(PREFIX)).toBe(true);
      const r = await decryptText(token, "p@ss 密码 🔑");
      expect(r).toEqual({ ok: true, text });
    }
  });
  it("produces the documented layout", { timeout: T }, async () => {
    const token = await encryptText("abc", "pw");
    const raw = fromBase64(token.slice(PREFIX.length))!;
    expect(raw.length).toBe(SALT_LEN + IV_LEN + 3 + TAG_LEN);
  });
  it("uses a different salt and IV on every run", { timeout: T }, async () => {
    const a = await encryptText("same", "pw");
    const b = await encryptText("same", "pw");
    expect(a).not.toBe(b);
    const ra = fromBase64(a.slice(PREFIX.length))!;
    const rb = fromBase64(b.slice(PREFIX.length))!;
    expect(Array.from(ra.subarray(0, SALT_LEN))).not.toEqual(Array.from(rb.subarray(0, SALT_LEN)));
    expect(Array.from(ra.subarray(SALT_LEN, SALT_LEN + IV_LEN))).not.toEqual(Array.from(rb.subarray(SALT_LEN, SALT_LEN + IV_LEN)));
  });
  it("fails clearly with a wrong password", { timeout: T }, async () => {
    const token = await encryptText("secret", "right");
    expect(await decryptText(token, "wrong")).toEqual({ ok: false, error: "wrongPasswordOrTampered" });
  });
  it("fails when ciphertext, IV or salt is tampered with", { timeout: T }, async () => {
    const token = await encryptText("secret message", "pw");
    const raw = fromBase64(token.slice(PREFIX.length))!;
    for (const pos of [0, SALT_LEN, SALT_LEN + IV_LEN, raw.length - 1]) {
      const bad = new Uint8Array(raw);
      bad[pos] ^= 1;
      expect(await decryptText(PREFIX + toBase64(bad), "pw")).toEqual({ ok: false, error: "wrongPasswordOrTampered" });
    }
  });
  it("validates prefix and structure", { timeout: T }, async () => {
    expect(await decryptText("hello", "pw")).toEqual({ ok: false, error: "notEncrypted" });
    expect(await decryptText("OKENC2:AAAA", "pw")).toEqual({ ok: false, error: "notEncrypted" });
    expect(await decryptText(PREFIX + "not base64!!", "pw")).toEqual({ ok: false, error: "corrupted" });
    expect(await decryptText(PREFIX + toBase64(new Uint8Array(20)), "pw")).toEqual({ ok: false, error: "corrupted" });
    expect(await decryptText(PREFIX, "pw")).toEqual({ ok: false, error: "corrupted" });
  });
  it("tolerates whitespace and line wrapping in the token", { timeout: T }, async () => {
    const token = await encryptText("wrapped", "pw");
    const wrapped = "  " + token.replace(/(.{20})/g, "$1\n") + "\n";
    expect(await decryptText(wrapped, "pw")).toEqual({ ok: true, text: "wrapped" });
  });
  it("treats NFC and NFD forms of the password as equal", { timeout: T }, async () => {
    const token = await encryptText("x", "café");
    expect(await decryptText(token, "café")).toEqual({ ok: true, text: "x" });
  });
  it("handles large text", { timeout: T }, async () => {
    const big = "数据".repeat(100_000);
    const r = await decryptText(await encryptText(big, "pw"), "pw");
    expect(r.ok && r.text.length).toBe(big.length);
  });
});

describe("base64 helpers", () => {
  it("round-trips bytes and rejects bad input", () => {
    const b = new Uint8Array([0, 1, 2, 250, 251, 255]);
    expect(Array.from(fromBase64(toBase64(b))!)).toEqual(Array.from(b));
    expect(fromBase64("abc")).toBeNull();
    expect(fromBase64("ab$d")).toBeNull();
  });
});
