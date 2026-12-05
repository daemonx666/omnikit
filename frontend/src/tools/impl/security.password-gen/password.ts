/** Fills the array with uniformly random 32-bit values. */
export type Random32 = (buf: Uint32Array) => Uint32Array;

export const cryptoRandom: Random32 = (buf) => crypto.getRandomValues(buf);

/** Uniform integer in [0, max) by rejection sampling (no modulo bias). `max` must be 1..2^32. */
export function randomInt(max: number, rng: Random32 = cryptoRandom): number {
  if (!Number.isInteger(max) || max < 1 || max > 0x100000000) throw new RangeError("max out of range");
  if (max === 1) return 0;
  const range = 0x100000000;
  const limit = range - (range % max); // largest multiple of max not above 2^32
  const buf = new Uint32Array(1);
  for (;;) {
    const x = rng(buf)[0];
    if (x < limit) return x % max;
  }
}

/** Fisher-Yates shuffle (in place) driven by randomInt. */
export function shuffle<T>(items: T[], rng: Random32 = cryptoRandom): T[] {
  for (let i = items.length - 1; i > 0; i--) {
    const j = randomInt(i + 1, rng);
    [items[i], items[j]] = [items[j], items[i]];
  }
  return items;
}

export const UPPER = "ABCDEFGHIJKLMNOPQRSTUVWXYZ";
export const LOWER = "abcdefghijklmnopqrstuvwxyz";
export const DIGITS = "0123456789";
export const DEFAULT_SYMBOLS = "!@#$%^&*()-_=+[]{};:,.<>?/~";
export const AMBIGUOUS = "Il1O0o";

export interface Options {
  length: number;
  upper: boolean;
  lower: boolean;
  digits: boolean;
  symbols: boolean;
  /** Characters used when `symbols` is on; empty falls back to the default. */
  customSymbols: string;
  excludeAmbiguous: boolean;
}

export const DEFAULT_OPTIONS: Options = {
  length: 20,
  upper: true,
  lower: true,
  digits: true,
  symbols: true,
  customSymbols: DEFAULT_SYMBOLS,
  excludeAmbiguous: false,
};

export const MIN_LENGTH = 4;
export const MAX_LENGTH = 128;
export const MAX_COUNT = 100;

export type GenError = "noSets" | "badLength" | "badCount" | "tooShort" | "emptySet";

const unique = (chars: string[]) => [...new Set(chars)];

/** The character sets that will be used, after removing ambiguous characters. */
export function buildSets(o: Options): string[][] {
  const raw: string[] = [];
  if (o.upper) raw.push(UPPER);
  if (o.lower) raw.push(LOWER);
  if (o.digits) raw.push(DIGITS);
  if (o.symbols) raw.push(o.customSymbols.replace(/\s/g, "") || DEFAULT_SYMBOLS);
  const banned = new Set(o.excludeAmbiguous ? Array.from(AMBIGUOUS) : []);
  return raw.map((s) => unique(Array.from(s)).filter((c) => !banned.has(c)));
}

export type GenResult = { ok: true; passwords: string[]; poolSize: number; entropyBits: number } | { ok: false; error: GenError };

export function entropyBits(poolSize: number, length: number): number {
  return poolSize > 1 ? length * Math.log2(poolSize) : 0;
}

export type Strength = "veryWeak" | "weak" | "fair" | "strong" | "veryStrong";
export function strengthOf(bits: number): Strength {
  if (bits < 28) return "veryWeak";
  if (bits < 50) return "weak";
  if (bits < 70) return "fair";
  if (bits < 100) return "strong";
  return "veryStrong";
}

/** One password: one character from every selected set, the rest from the union, then shuffled. */
export function generateOne(sets: string[][], pool: string[], length: number, rng: Random32 = cryptoRandom): string {
  const chars: string[] = sets.map((s) => s[randomInt(s.length, rng)]);
  while (chars.length < length) chars.push(pool[randomInt(pool.length, rng)]);
  return shuffle(chars, rng).join("");
}

export function generate(o: Options, count: number, rng: Random32 = cryptoRandom): GenResult {
  if (!Number.isInteger(o.length) || o.length < MIN_LENGTH || o.length > MAX_LENGTH) return { ok: false, error: "badLength" };
  if (!Number.isInteger(count) || count < 1 || count > MAX_COUNT) return { ok: false, error: "badCount" };
  const sets = buildSets(o);
  if (!sets.length) return { ok: false, error: "noSets" };
  if (sets.some((s) => s.length === 0)) return { ok: false, error: "emptySet" };
  if (o.length < sets.length) return { ok: false, error: "tooShort" };
  const pool = unique(sets.flat());
  const passwords = Array.from({ length: count }, () => generateOne(sets, pool, o.length, rng));
  return { ok: true, passwords, poolSize: pool.length, entropyBits: entropyBits(pool.length, o.length) };
}
