import { describe, expect, it } from "vitest";
import {
  bytesToBase64,
  bytesToText,
  decodeBase64,
  detectDirection,
  detectImage,
  encodeText,
  stripDataUrl,
  toDataUrl,
} from "./base64";

const std = { urlSafe: false, padding: true };
const decodeText = (s: string) => {
  const d = decodeBase64(s);
  if (!d.ok) throw new Error(d.reason);
  return bytesToText(d.bytes);
};

describe("Base64 text", () => {
  it("encodes known values", () => {
    expect(encodeText("", std)).toBe("");
    expect(encodeText("f", std)).toBe("Zg==");
    expect(encodeText("fo", std)).toBe("Zm8=");
    expect(encodeText("foo", std)).toBe("Zm9v");
    expect(encodeText("Hello, World!", std)).toBe("SGVsbG8sIFdvcmxkIQ==");
  });
  it("round-trips Chinese and emoji", () => {
    for (const s of ["你好，世界", "😀🎉👨‍👩‍👧", "mix 中文 ñ é 😀\n\ttab"]) {
      expect(decodeText(encodeText(s, std))).toBe(s);
      expect(decodeText(encodeText(s, { urlSafe: true, padding: false }))).toBe(s);
    }
    expect(encodeText("你好", std)).toBe("5L2g5aW9");
  });
  it("supports URL-safe and no-padding variants", () => {
    const bytes = new Uint8Array([0xfb, 0xff, 0xfe, 0x01]);
    expect(bytesToBase64(bytes, std)).toBe("+//+AQ==");
    expect(bytesToBase64(bytes, { urlSafe: true, padding: true })).toBe("-__-AQ==");
    expect(bytesToBase64(bytes, { urlSafe: true, padding: false })).toBe("-__-AQ");
    expect(decodeBase64("-__-AQ")).toEqual({ ok: true, bytes });
    expect(decodeBase64("+//+AQ==")).toEqual({ ok: true, bytes });
  });
  it("handles large data without stack overflow", () => {
    const big = new Uint8Array(3_000_001).map((_, i) => i % 251);
    const s = bytesToBase64(big);
    const back = decodeBase64(s);
    expect(back.ok && back.bytes.length).toBe(big.length);
    expect(back.ok && back.bytes[2_999_999]).toBe(big[2_999_999]);
  });
});

describe("Base64 decoding errors", () => {
  it("rejects invalid input instead of returning garbage", () => {
    expect(decodeBase64("")).toMatchObject({ ok: false, reason: "empty" });
    expect(decodeBase64("ab$d")).toMatchObject({ ok: false, reason: "chars", index: 2 });
    expect(decodeBase64("abcde")).toMatchObject({ ok: false, reason: "length" });
    expect(decodeBase64("Zg=")).toMatchObject({ ok: false, reason: "padding" });
    expect(decodeBase64("Z=g=")).toMatchObject({ ok: false, reason: "padding" });
    expect(decodeBase64("Zg===")).toMatchObject({ ok: false, reason: "padding" });
    expect(decodeBase64("中文")).toMatchObject({ ok: false, reason: "chars" });
  });
  it("ignores whitespace and accepts data URLs", () => {
    expect(decodeText("SGVs\nbG8g\r\n V29ybGQ=")).toBe("Hello World");
    expect(decodeText("data:text/plain;base64,SGk=")).toBe("Hi");
    expect(stripDataUrl("data:image/png;base64,AAAA")).toEqual({ payload: "AAAA", mime: "image/png" });
  });
  it("reports non-UTF-8 bytes as not text", () => {
    expect(bytesToText(new Uint8Array([0xff, 0xfe, 0x00]))).toBeNull();
  });
});

describe("images and direction", () => {
  const png = new Uint8Array([0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a, 0, 0, 0, 0]);
  it("detects images by magic bytes", () => {
    expect(detectImage(png)).toBe("image/png");
    expect(detectImage(new Uint8Array([0xff, 0xd8, 0xff, 0xe0]))).toBe("image/jpeg");
    expect(detectImage(new TextEncoder().encode("GIF89a...."))).toBe("image/gif");
    expect(detectImage(new TextEncoder().encode("RIFF\0\0\0\0WEBPVP8 "))).toBe("image/webp");
    expect(detectImage(new TextEncoder().encode("hello world"))).toBeNull();
    expect(detectImage(new Uint8Array())).toBeNull();
  });
  it("builds data URLs", () => {
    expect(toDataUrl(new Uint8Array([1, 2, 3]), "image/png")).toBe("data:image/png;base64,AQID");
  });
  it("guesses direction", () => {
    expect(detectDirection("SGVsbG8sIFdvcmxkIQ==")).toBe("decode");
    expect(detectDirection("5L2g5aW9")).toBe("decode");
    expect(detectDirection("Hello, World!")).toBe("encode");
    expect(detectDirection("test")).toBe("encode");
    expect(detectDirection("hello")).toBe("encode");
    expect(detectDirection("")).toBe("encode");
  });
});
