/**
 * UUID v4/v7, ULID and NanoID.
 * All randomness comes from crypto.getRandomValues; integer choices use rejection sampling (no modulo bias).
 */

export type Fill = (a: Uint8Array) => Uint8Array;

export const defaultFill: Fill = (a) => {
  // getRandomValues accepts at most 65536 bytes per call
  for (let i = 0; i < a.length; i += 65536) globalThis.crypto.getRandomValues(a.subarray(i, i + 65536));
  return a;
};

export function randomBytes(n: number, fill: Fill = defaultFill): Uint8Array {
  return fill(new Uint8Array(n));
}

/** Uniform integer in [0, max) for 1 <= max <= 2^32, by rejection sampling. */
export function randomInt(max: number, fill: Fill = defaultFill): number {
  if (!Number.isInteger(max) || max < 1 || max > 2 ** 32) throw new RangeError("max out of range");
  if (max === 1) return 0;
  const limit = 2 ** 32 - (2 ** 32 % max); // values >= limit would bias the result
  const buf = new Uint32Array(1);
  for (;;) {
    fill(new Uint8Array(buf.buffer));
    if (buf[0] < limit) return buf[0] % max;
  }
}

const HEX = Array.from({ length: 256 }, (_, i) => i.toString(16).padStart(2, "0"));

function uuidFromBytes(b: Uint8Array): string {
  const h = Array.from(b, (x) => HEX[x]).join("");
  return `${h.slice(0, 8)}-${h.slice(8, 12)}-${h.slice(12, 16)}-${h.slice(16, 20)}-${h.slice(20)}`;
}

export function uuidV4(fill: Fill = defaultFill): string {
  const b = randomBytes(16, fill);
  b[6] = (b[6] & 0x0f) | 0x40;
  b[8] = (b[8] & 0x3f) | 0x80;
  return uuidFromBytes(b);
}

/**
 * UUID v7 (RFC 9562): 48-bit Unix ms timestamp, version, 12-bit counter (rand_a), variant, 62 random bits.
 * Within one millisecond the counter increases, so IDs from one generator sort in creation order.
 */
export class UuidV7Generator {
  private lastMs = -1;
  private counter = 0;
  constructor(private fill: Fill = defaultFill, private now: () => number = Date.now) {}

  next(): string {
    let ms = Math.floor(this.now());
    if (ms > this.lastMs) {
      this.lastMs = ms;
      this.counter = randomInt(2048, this.fill); // start in the lower half to leave room to count up
    } else {
      this.counter++;
      if (this.counter > 0xfff) {
        this.lastMs++; // counter exhausted: borrow the next millisecond
        this.counter = randomInt(2048, this.fill);
      }
      ms = this.lastMs;
    }
    const b = randomBytes(16, this.fill);
    let t = ms;
    for (let i = 5; i >= 0; i--) {
      b[i] = t % 256;
      t = Math.floor(t / 256);
    }
    b[6] = 0x70 | (this.counter >> 8);
    b[7] = this.counter & 0xff;
    b[8] = (b[8] & 0x3f) | 0x80;
    return uuidFromBytes(b);
  }
}

// ---------- ULID ----------

const CROCKFORD = "0123456789ABCDEFGHJKMNPQRSTVWXYZ";
export const ULID_MAX_TIME = 2 ** 48 - 1;

export function encodeUlidTime(ms: number): string {
  if (!Number.isInteger(ms) || ms < 0 || ms > ULID_MAX_TIME) throw new RangeError("timestamp out of range");
  let s = "";
  let t = ms;
  for (let i = 0; i < 10; i++) {
    s = CROCKFORD[t % 32] + s;
    t = Math.floor(t / 32);
  }
  return s;
}

/** Monotonic ULID generator: within one millisecond the 80-bit random part is incremented. */
export class UlidGenerator {
  private lastMs = -1;
  private rand: number[] = []; // 16 base-32 digits
  constructor(private fill: Fill = defaultFill, private now: () => number = Date.now) {}

  next(): string {
    let ms = Math.floor(this.now());
    if (ms > this.lastMs) {
      this.lastMs = ms;
      this.rand = Array.from(randomBytes(16, this.fill), (x) => x & 31); // 5 bits each, uniform
    } else {
      ms = this.lastMs;
      let i = 15;
      while (i >= 0 && this.rand[i] === 31) this.rand[i--] = 0;
      if (i < 0) {
        // all 80 bits exhausted within one ms (practically impossible): move to the next ms
        this.lastMs++;
        ms = this.lastMs;
        this.rand = Array.from(randomBytes(16, this.fill), (x) => x & 31);
      } else this.rand[i]++;
    }
    return encodeUlidTime(ms) + this.rand.map((d) => CROCKFORD[d]).join("");
  }
}

// ---------- NanoID ----------

export const NANOID_DEFAULT_ALPHABET = "_-0123456789abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ";

/** Unique code points of the alphabet, in order. */
export function alphabetChars(alphabet: string): string[] {
  return [...new Set(Array.from(alphabet))];
}

export function nanoid(length: number, alphabet: string = NANOID_DEFAULT_ALPHABET, fill: Fill = defaultFill): string {
  const chars = alphabetChars(alphabet);
  if (chars.length < 2 || chars.length > 65536) throw new RangeError("alphabet must have 2 to 65536 distinct characters");
  if (!Number.isInteger(length) || length < 1 || length > 4096) throw new RangeError("length out of range");
  let out = "";
  for (let i = 0; i < length; i++) out += chars[randomInt(chars.length, fill)];
  return out;
}

// ---------- inspect ----------

export type InspectResult =
  | {
      kind: "uuid";
      canonical: string;
      version: number | null;
      variant: "ncs" | "rfc" | "microsoft" | "future";
      special?: "nil" | "max";
      /** embedded time (v1, v6, v7), ms since epoch */
      timestamp?: number;
    }
  | { kind: "ulid"; canonical: string; timestamp: number }
  | { kind: "unknown" };

export function inspectId(input: string): InspectResult {
  const raw = input.trim();
  const hex = raw.replace(/^urn:uuid:/i, "").replace(/^\{|\}$/g, "");
  if (/^[0-9a-f]{8}-?[0-9a-f]{4}-?[0-9a-f]{4}-?[0-9a-f]{4}-?[0-9a-f]{12}$/i.test(hex) && (hex.includes("-") ? hex.length === 36 : hex.length === 32)) {
    const h = hex.replace(/-/g, "").toLowerCase();
    const canonical = `${h.slice(0, 8)}-${h.slice(8, 12)}-${h.slice(12, 16)}-${h.slice(16, 20)}-${h.slice(20)}`;
    if (h === "0".repeat(32)) return { kind: "uuid", canonical, version: null, variant: "ncs", special: "nil" };
    if (h === "f".repeat(32)) return { kind: "uuid", canonical, version: null, variant: "future", special: "max" };
    const version = parseInt(h[12], 16);
    const v = parseInt(h[16], 16);
    const variant = v < 8 ? "ncs" : v < 12 ? "rfc" : v < 14 ? "microsoft" : "future";
    const res: InspectResult = { kind: "uuid", canonical, version, variant };
    if (variant === "rfc") {
      if (version === 7) res.timestamp = parseInt(h.slice(0, 12), 16);
      else if (version === 1 || version === 6) {
        const timeHex = version === 1 ? h.slice(13, 16) + h.slice(8, 12) + h.slice(0, 8) : h.slice(0, 8) + h.slice(8, 12) + h.slice(13, 16);
        const t100ns = BigInt("0x" + timeHex);
        const ms = Number(t100ns / 10000n) - 12219292800000; // 1582-10-15 to 1970-01-01
        res.timestamp = ms;
      }
    }
    return res;
  }
  if (/^[0-9A-HJKMNP-TV-Z]{26}$/i.test(raw)) {
    const up = raw.toUpperCase();
    if (up[0] <= "7") {
      let ms = 0;
      for (const c of up.slice(0, 10)) ms = ms * 32 + CROCKFORD.indexOf(c);
      return { kind: "ulid", canonical: up, timestamp: ms };
    }
  }
  return { kind: "unknown" };
}

// ---------- batches ----------

export type IdType = "uuid4" | "uuid7" | "ulid" | "nanoid";
export interface GenOptions {
  type: IdType;
  count: number;
  uppercase: boolean;
  hyphens: boolean;
  nanoLength: number;
  nanoAlphabet: string;
}

export function generate(o: GenOptions, fill: Fill = defaultFill, now: () => number = Date.now): string[] {
  const count = Math.max(1, Math.min(1000, Math.floor(o.count) || 1));
  const out: string[] = [];
  const v7 = new UuidV7Generator(fill, now);
  const ulid = new UlidGenerator(fill, now);
  for (let i = 0; i < count; i++) {
    switch (o.type) {
      case "uuid4":
      case "uuid7": {
        let s = o.type === "uuid4" ? uuidV4(fill) : v7.next();
        if (!o.hyphens) s = s.replace(/-/g, "");
        out.push(o.uppercase ? s.toUpperCase() : s);
        break;
      }
      case "ulid":
        out.push(ulid.next());
        break;
      case "nanoid":
        out.push(nanoid(o.nanoLength, o.nanoAlphabet, fill));
        break;
    }
  }
  return out;
}
