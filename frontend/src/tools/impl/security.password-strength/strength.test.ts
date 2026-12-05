import { describe, expect, it } from "vitest";
import messages from "./messages";
import { SUGGESTION_KEYS, WARNING_KEYS, charClasses, durationParts, loadChecker, suggestionMessageKey, warningMessageKey } from "./strength";

describe("zxcvbn wiring", () => {
  it("scores weak and strong passwords", async () => {
    const check = await loadChecker();
    expect(check("password").score).toBe(0);
    expect(check("123456").score).toBe(0);
    expect(check("correct horse battery staple 7%violet").score).toBe(4);
  });
  it("returns feedback as message keys that exist in both languages", async () => {
    const check = await loadChecker();
    const samples = ["password", "qwertyuiop", "aaaaaaaa", "abcdefgh", "1234", "19912020", "Tr0ub4dor&3", "john", "iloveyou", "p@ssw0rd", "dragon1", "abcabcabc", "zxcvbn", "Summer2024", "letmein!", ""];
    const seen = new Set<string>();
    for (const s of samples) {
      const r = check(s);
      if (r.warning) seen.add(r.warning);
      for (const x of r.suggestions) seen.add(x);
    }
    expect(seen.size).toBeGreaterThan(3);
    for (const key of seen) {
      expect(key, key).toMatch(/^(warn|sug)_/);
      expect(key in messages.en, key).toBe(true);
      expect(key in messages["zh-CN"], key).toBe(true);
    }
  });
  it("has Chinese and English text for every key the library can emit", () => {
    for (const k of WARNING_KEYS) {
      expect(messages["zh-CN"][warningMessageKey(k) as keyof typeof messages.en]).toBeTruthy();
      expect(messages.en[warningMessageKey(k) as keyof typeof messages.en]).toBeTruthy();
    }
    for (const k of SUGGESTION_KEYS) {
      expect(messages["zh-CN"][suggestionMessageKey(k) as keyof typeof messages.en]).toBeTruthy();
      expect(messages.en[suggestionMessageKey(k) as keyof typeof messages.en]).toBeTruthy();
    }
  });
  it("estimates crack times in order and entropy", async () => {
    const check = await loadChecker();
    const r = check("Xk7#mQ2!vL9@pR4$");
    expect(r.crackSeconds.offlineFast).toBeLessThan(r.crackSeconds.offlineSlow);
    expect(r.crackSeconds.offlineSlow).toBeLessThan(r.crackSeconds.onlineThrottled);
    expect(r.entropyBits).toBeGreaterThan(40);
    expect(check("a").entropyBits).toBeLessThan(10);
  });
  it("handles Unicode input", async () => {
    const check = await loadChecker();
    expect(() => check("密码😀密码😀")).not.toThrow();
  });
});

describe("durationParts", () => {
  it("picks sensible units", () => {
    expect(durationParts(0.2)).toEqual({ unit: "ltSecond", n: 0 });
    expect(durationParts(1)).toEqual({ unit: "second", n: 1 });
    expect(durationParts(30)).toEqual({ unit: "seconds", n: 30 });
    expect(durationParts(120)).toEqual({ unit: "minutes", n: 2 });
    expect(durationParts(3600)).toEqual({ unit: "hour", n: 1 });
    expect(durationParts(86400 * 3)).toEqual({ unit: "days", n: 3 });
    expect(durationParts(86400 * 31 * 2)).toEqual({ unit: "months", n: 2 });
    expect(durationParts(86400 * 31 * 12 * 5)).toEqual({ unit: "years", n: 5 });
    expect(durationParts(1e15)).toEqual({ unit: "centuries", n: 0 });
    expect(durationParts(Infinity)).toEqual({ unit: "centuries", n: 0 });
    expect(durationParts(NaN).unit).toBe("ltSecond");
  });
});

describe("charClasses", () => {
  it("counts length by code point and detects classes", () => {
    expect(charClasses("aA1!")).toMatchObject({ length: 4, lower: true, upper: true, digit: true, symbol: true, other: false, classes: 4 });
    expect(charClasses("密码😀")).toMatchObject({ length: 3, other: true, classes: 1 });
    expect(charClasses("")).toMatchObject({ length: 0, classes: 0 });
  });
});
