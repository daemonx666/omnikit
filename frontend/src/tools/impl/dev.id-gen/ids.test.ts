import { describe, expect, it } from "vitest";
import {
  alphabetChars,
  encodeUlidTime,
  generate,
  inspectId,
  nanoid,
  randomInt,
  UlidGenerator,
  UuidV7Generator,
  uuidV4,
  type Fill,
} from "./ids";

/** Deterministic byte source for tests. */
function seeded(seed = 1): Fill {
  let s = seed >>> 0;
  return (a) => {
    for (let i = 0; i < a.length; i++) {
      s = (Math.imul(s, 1664525) + 1013904223) >>> 0;
      a[i] = s >>> 24;
    }
    return a;
  };
}

describe("UUID v4", () => {
  it("has correct version, variant and format", () => {
    for (let i = 0; i < 200; i++) {
      const u = uuidV4();
      expect(u).toMatch(/^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$/);
    }
  });
  it("is unique", () => {
    expect(new Set(Array.from({ length: 1000 }, () => uuidV4())).size).toBe(1000);
  });
});

describe("UUID v7", () => {
  it("encodes the timestamp, version and variant", () => {
    const ms = Date.UTC(2024, 4, 17, 12, 30, 45, 123);
    const u = new UuidV7Generator(seeded(), () => ms).next();
    expect(u).toMatch(/^[0-9a-f]{8}-[0-9a-f]{4}-7[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$/);
    expect(parseInt(u.replace(/-/g, "").slice(0, 12), 16)).toBe(ms);
    const info = inspectId(u);
    expect(info).toMatchObject({ kind: "uuid", version: 7, variant: "rfc", timestamp: ms });
  });
  it("sorts in creation order, also within one millisecond and across counter overflow", () => {
    const g = new UuidV7Generator(seeded(7), () => 1_700_000_000_000);
    const list = Array.from({ length: 6000 }, () => g.next());
    expect([...list].sort()).toEqual(list);
    expect(new Set(list).size).toBe(list.length);
  });
  it("sorts across time", () => {
    let t = 1_700_000_000_000;
    const g = new UuidV7Generator(seeded(3), () => t);
    const a = g.next();
    t += 1;
    const b = g.next();
    t += 5000;
    const c = g.next();
    expect([c, a, b].sort()).toEqual([a, b, c]);
  });
  it("never goes backwards when the clock does", () => {
    let t = 1_700_000_000_000;
    const g = new UuidV7Generator(seeded(9), () => t);
    const a = g.next();
    t -= 1000;
    const b = g.next();
    expect(b > a).toBe(true);
  });
});

describe("ULID", () => {
  it("encodes timestamps like the spec example", () => {
    // prefix of the ULID spec example 01ARZ3NDEKTSV4RRFFQ69G5FAV (decoded independently)
    expect(encodeUlidTime(1469922850259)).toBe("01ARZ3NDEK");
    expect(encodeUlidTime(0)).toBe("0000000000");
    expect(encodeUlidTime(2 ** 48 - 1)).toBe("7ZZZZZZZZZ");
    expect(() => encodeUlidTime(2 ** 48)).toThrow();
    expect(() => encodeUlidTime(-1)).toThrow();
  });
  it("generates 26 valid Crockford characters with the time prefix", () => {
    const ms = 1469922850259;
    const u = new UlidGenerator(seeded(), () => ms).next();
    expect(u).toMatch(/^[0-9A-HJKMNP-TV-Z]{26}$/);
    expect(u.slice(0, 10)).toBe("01ARZ3NDEK");
    expect(inspectId("01ARZ3NDEKTSV4RRFFQ69G5FAV")).toEqual({
      kind: "ulid",
      canonical: "01ARZ3NDEKTSV4RRFFQ69G5FAV",
      timestamp: 1469922850259,
    });
  });
  it("is sortable, monotonic within a millisecond and across time", () => {
    let t = 1_700_000_000_000;
    const g = new UlidGenerator(seeded(5), () => t);
    const list: string[] = [];
    for (let i = 0; i < 500; i++) list.push(g.next());
    t += 1;
    for (let i = 0; i < 500; i++) list.push(g.next());
    expect([...list].sort()).toEqual(list);
    expect(new Set(list).size).toBe(1000);
  });
  it("carries when incrementing", () => {
    const g = new UlidGenerator(() => new Uint8Array(16).fill(31) as never, () => 5);
    // fill returns all-ones: random part is ZZZZ...; the next one must carry into the time
    const a = g.next();
    const b = g.next();
    expect(a.slice(10)).toBe("Z".repeat(16));
    expect(b > a).toBe(true);
  });
});

describe("NanoID", () => {
  it("has the requested length and alphabet", () => {
    const id = nanoid(40, "abc");
    expect(id).toHaveLength(40);
    expect(id).toMatch(/^[abc]+$/);
    expect(nanoid(21)).toHaveLength(21);
  });
  it("supports Unicode alphabets and de-duplicates characters", () => {
    expect(alphabetChars("aab😀😀")).toEqual(["a", "b", "😀"]);
    expect(nanoid(30, "中文😀")).toMatch(/^[中文😀]{30}$/u);
  });
  it("rejects bad parameters", () => {
    expect(() => nanoid(10, "a")).toThrow();
    expect(() => nanoid(0)).toThrow();
    expect(() => nanoid(5000)).toThrow();
  });
  it("is unbiased: a 3-letter alphabet is evenly distributed", () => {
    const counts: Record<string, number> = { a: 0, b: 0, c: 0 };
    for (const ch of nanoid(3000, "abc")) counts[ch]++;
    for (const k of "abc") expect(Math.abs(counts[k] - 1000)).toBeLessThan(150);
  });
});

describe("randomInt", () => {
  it("stays in range and rejects values in the biased tail", () => {
    // max=3: 2^32 % 3 = 1, so 0xFFFFFFFF must be rejected and the next value used
    const seq = [[0xff, 0xff, 0xff, 0xff], [2, 0, 0, 0]];
    let i = 0;
    const fill: Fill = (a) => {
      a.set(seq[i++]);
      return a;
    };
    expect(randomInt(3, fill)).toBe(2);
    expect(i).toBe(2);
    for (let k = 0; k < 500; k++) {
      const v = randomInt(7);
      expect(v).toBeGreaterThanOrEqual(0);
      expect(v).toBeLessThan(7);
    }
    expect(randomInt(1)).toBe(0);
    expect(() => randomInt(0)).toThrow();
  });
});

describe("generate", () => {
  const base = { type: "uuid4" as const, count: 5, uppercase: false, hyphens: true, nanoLength: 21, nanoAlphabet: "abc" };
  it("honours count, case and hyphens and clamps to 1..1000", () => {
    expect(generate(base)).toHaveLength(5);
    expect(generate({ ...base, count: 5000 })).toHaveLength(1000);
    expect(generate({ ...base, count: 0 })).toHaveLength(1);
    expect(generate({ ...base, uppercase: true })[0]).toMatch(/^[0-9A-F-]{36}$/);
    expect(generate({ ...base, hyphens: false })[0]).toMatch(/^[0-9a-f]{32}$/);
    expect(generate({ ...base, type: "uuid7", hyphens: false, uppercase: true })[0]).toMatch(/^[0-9A-F]{32}$/);
    expect(generate({ ...base, type: "ulid" })[0]).toHaveLength(26);
    expect(generate({ ...base, type: "nanoid" })[0]).toMatch(/^[abc]{21}$/);
  });
  it("generates sorted UUID v7 and ULID batches", () => {
    for (const type of ["uuid7", "ulid"] as const) {
      const list = generate({ ...base, type, count: 1000 });
      expect([...list].sort()).toEqual(list);
    }
  });
});

describe("inspect", () => {
  it("reads version and variant", () => {
    expect(inspectId("123e4567-e89b-12d3-a456-426614174000")).toMatchObject({ kind: "uuid", version: 1, variant: "rfc" });
    expect(inspectId("550e8400-e29b-41d4-a716-446655440000")).toMatchObject({ version: 4, variant: "rfc" });
    expect(inspectId("00000000-0000-0000-0000-000000000000")).toMatchObject({ special: "nil" });
    expect(inspectId("FFFFFFFF-FFFF-FFFF-FFFF-FFFFFFFFFFFF")).toMatchObject({ special: "max" });
    expect(inspectId("550e8400-e29b-41d4-c716-446655440000")).toMatchObject({ variant: "microsoft" });
    expect(inspectId("550e8400-e29b-41d4-0716-446655440000")).toMatchObject({ variant: "ncs" });
  });
  it("accepts braces, urn prefix, missing hyphens and uppercase", () => {
    const want = "550e8400-e29b-41d4-a716-446655440000";
    for (const s of [`{${want}}`, `urn:uuid:${want}`, want.replace(/-/g, ""), want.toUpperCase(), `  ${want}\n`]) {
      expect(inspectId(s)).toMatchObject({ kind: "uuid", canonical: want });
    }
  });
  it("reads the v1 timestamp", () => {
    // 2008-... example: 5c3c9ec0-6d2a-11e9-... use a known pair
    const r = inspectId("c232ab00-9414-11ec-b3c8-9f6bdeced846");
    expect(r).toMatchObject({ version: 1 });
    if (r.kind === "uuid") expect(new Date(r.timestamp!).toISOString()).toBe("2022-02-22T19:22:22.000Z");
  });
  it("rejects other strings", () => {
    for (const s of ["", "hello", "123e4567-e89b-12d3-a456-42661417400", "81ARZ3NDEKTSV4RRFFQ69G5FAV", "01ARZ3NDEKTSV4RRFFQ69G5FAI"]) {
      expect(inspectId(s), s).toEqual({ kind: "unknown" });
    }
  });
});
