import { describe, expect, it } from "vitest";
import { AMBIGUOUS, DEFAULT_OPTIONS, DIGITS, LOWER, UPPER, buildSets, entropyBits, generate, randomInt, shuffle, strengthOf, type Options, type Random32 } from "./password";

const scripted = (values: number[]): Random32 => {
  let i = 0;
  return (buf) => {
    buf[0] = values[i++ % values.length];
    return buf;
  };
};

describe("randomInt", () => {
  it("rejects values in the biased tail", () => {
    // max 10: limit is 4294967290; anything >= limit must be redrawn.
    expect(randomInt(10, scripted([4294967295, 4294967290, 7]))).toBe(7);
    expect(randomInt(10, scripted([4294967289]))).toBe(9);
  });
  it("covers the full range and handles edge sizes", () => {
    expect(randomInt(1)).toBe(0);
    expect(randomInt(2, scripted([0]))).toBe(0);
    expect(randomInt(2, scripted([5]))).toBe(1);
    expect(randomInt(0x100000000, scripted([0xffffffff]))).toBe(0xffffffff);
    expect(() => randomInt(0)).toThrow();
    expect(() => randomInt(1.5)).toThrow();
  });
  it("is roughly uniform with the real generator", () => {
    const counts = new Array(7).fill(0);
    const N = 70000;
    for (let i = 0; i < N; i++) counts[randomInt(7)]++;
    for (const c of counts) expect(Math.abs(c - N / 7)).toBeLessThan(N / 7 * 0.06);
  });
  it("is exactly uniform for a worst-case small range driven by a counter", () => {
    // Feed every residue class evenly below the limit: each outcome must appear equally often.
    const max = 3;
    const counts = [0, 0, 0];
    for (let x = 0; x < 30; x++) counts[randomInt(max, scripted([x]))]++;
    expect(counts).toEqual([10, 10, 10]);
  });
});

describe("shuffle", () => {
  it("keeps all elements", () => {
    const a = Array.from({ length: 50 }, (_, i) => i);
    expect(shuffle([...a]).sort((x, y) => x - y)).toEqual(a);
  });
  it("reaches every permutation of 3 items", () => {
    const seen = new Set<string>();
    for (let i = 0; i < 600; i++) seen.add(shuffle(["a", "b", "c"]).join(""));
    expect(seen.size).toBe(6);
  });
  it("does not leave elements in place with bias", () => {
    const first = { a: 0, b: 0, c: 0, d: 0 } as Record<string, number>;
    const N = 40000;
    for (let i = 0; i < N; i++) first[shuffle(["a", "b", "c", "d"])[0]]++;
    for (const v of Object.values(first)) expect(Math.abs(v - N / 4)).toBeLessThan(N / 4 * 0.06);
  });
});

const ok = (o: Options, n = 1) => {
  const r = generate(o, n);
  if (!r.ok) throw new Error(r.error);
  return r;
};

describe("generate", () => {
  it("honors the length and the character sets", () => {
    for (const len of [4, 8, 20, 128]) {
      for (const p of ok({ ...DEFAULT_OPTIONS, length: len }, 20).passwords) expect(Array.from(p)).toHaveLength(len);
    }
    const only = ok({ ...DEFAULT_OPTIONS, upper: false, symbols: false, digits: false }, 5).passwords;
    for (const p of only) expect(p).toMatch(/^[a-z]+$/);
  });
  it("includes at least one character from each selected set, even at minimum length", () => {
    const r = ok({ ...DEFAULT_OPTIONS, length: 4 }, 100);
    for (const p of r.passwords) {
      expect(p).toMatch(/[A-Z]/);
      expect(p).toMatch(/[a-z]/);
      expect(p).toMatch(/[0-9]/);
      expect(/[^A-Za-z0-9]/.test(p)).toBe(true);
    }
  });
  it("excludes ambiguous characters", () => {
    const r = ok({ ...DEFAULT_OPTIONS, length: 64, excludeAmbiguous: true, customSymbols: "!l1|" }, 100);
    for (const p of r.passwords) for (const ch of AMBIGUOUS) expect(p.includes(ch)).toBe(false);
    const sets = buildSets({ ...DEFAULT_OPTIONS, excludeAmbiguous: true });
    expect(sets[0].join("")).toBe(UPPER.replace(/[IO]/g, ""));
    expect(sets[1].join("")).toBe(LOWER.replace(/[lo]/g, ""));
    expect(sets[2].join("")).toBe(DIGITS.replace(/[01]/g, ""));
  });
  it("uses custom symbols and tolerates duplicates and astral characters", () => {
    const r = ok({ ...DEFAULT_OPTIONS, upper: false, lower: false, digits: false, customSymbols: "★★😀 ", length: 10 }, 10);
    for (const p of r.passwords) expect(Array.from(p).every((c) => c === "★" || c === "😀")).toBe(true);
    expect(r.poolSize).toBe(2);
  });
  it("reports errors instead of throwing", () => {
    const none = { ...DEFAULT_OPTIONS, upper: false, lower: false, digits: false, symbols: false };
    expect(generate(none, 1)).toEqual({ ok: false, error: "noSets" });
    expect(generate({ ...DEFAULT_OPTIONS, length: 3 }, 1)).toEqual({ ok: false, error: "badLength" });
    expect(generate({ ...DEFAULT_OPTIONS, length: 129 }, 1)).toEqual({ ok: false, error: "badLength" });
    expect(generate(DEFAULT_OPTIONS, 0)).toEqual({ ok: false, error: "badCount" });
    expect(generate(DEFAULT_OPTIONS, 101)).toEqual({ ok: false, error: "badCount" });
    expect(generate({ ...DEFAULT_OPTIONS, upper: false, lower: false, digits: false, excludeAmbiguous: true, customSymbols: "Il1" }, 1)).toEqual({ ok: false, error: "emptySet" });
  });
  it("makes distinct passwords and reports entropy", () => {
    const r = ok({ ...DEFAULT_OPTIONS, length: 24 }, 50);
    expect(new Set(r.passwords).size).toBe(50);
    expect(r.entropyBits).toBeCloseTo(24 * Math.log2(r.poolSize), 8);
  });
});

describe("entropy and strength", () => {
  it("computes bits", () => {
    expect(entropyBits(10, 6)).toBeCloseTo(19.93, 2);
    expect(entropyBits(1, 10)).toBe(0);
  });
  it("labels strength", () => {
    expect(strengthOf(10)).toBe("veryWeak");
    expect(strengthOf(40)).toBe("weak");
    expect(strengthOf(60)).toBe("fair");
    expect(strengthOf(80)).toBe("strong");
    expect(strengthOf(128)).toBe("veryStrong");
  });
});
