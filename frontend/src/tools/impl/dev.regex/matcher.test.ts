import { describe, expect, it } from "vitest";
import { cleanFlags, groupNamesOf, lineColumn, runMatches, segments } from "./matcher";
import { LIBRARY } from "./patterns";

const run = (pattern: string, flags: string, text: string, replacement = "") => runMatches({ pattern, flags, text, replacement });
const ok = (pattern: string, flags: string, text: string, replacement = "") => {
  const r = run(pattern, flags, text, replacement);
  if (!r.ok) throw new Error(r.error);
  return r;
};

describe("matching", () => {
  it("finds all matches with global and only the first without", () => {
    expect(ok("a", "g", "banana").matches.map((m) => m.index)).toEqual([1, 3, 5]);
    expect(ok("a", "", "banana").matches.map((m) => m.index)).toEqual([1]);
  });
  it("reports numbered and named groups with indexes", () => {
    const r = ok("(?<y>\\d{4})-(\\d{2})(x)?", "g", "on 2024-05 ok");
    const m = r.matches[0];
    expect([m.index, m.end, m.value]).toEqual([3, 10, "2024-05"]);
    expect(m.groups.map((g) => [g.n, g.name, g.value])).toEqual([
      [1, "y", "2024"],
      [2, undefined, "05"],
      [3, undefined, undefined],
    ]);
    expect([m.groups[0].start, m.groups[0].end]).toEqual([3, 7]);
  });
  it("handles flags i m s u y", () => {
    expect(ok("a", "gi", "aA").matches).toHaveLength(2);
    expect(ok("^b", "gm", "a\nb").matches).toHaveLength(1);
    expect(ok("a.b", "s", "a\nb").matches).toHaveLength(1);
    expect(ok("a.b", "", "a\nb").matches).toHaveLength(0);
    expect(ok("^.$", "u", "😀").matches).toHaveLength(1);
    expect(ok("a", "gy", "aab").matches).toHaveLength(2);
    expect(ok("a", "gy", "baa").matches).toHaveLength(0);
  });
  it("advances over empty matches, by code point with u", () => {
    expect(ok("", "g", "ab").matches.map((m) => m.index)).toEqual([0, 1, 2]);
    expect(ok("", "gu", "😀").matches.map((m) => m.index)).toEqual([0, 2]);
    expect(ok("x*", "g", "axb").matches.map((m) => m.value)).toEqual(["", "x", "", ""]);
  });
  it("reports syntax errors instead of throwing", () => {
    const r = run("(", "g", "x");
    expect(r.ok).toBe(false);
    expect(run("a", "gg", "a").ok).toBe(true); // duplicate flags are cleaned
    expect(run("(?<n>a)(?<n>b)", "", "ab").ok).toBe(false);
  });
  it("caps the number of matches", () => {
    const r = ok("a", "g", "a".repeat(6000));
    expect(r.matches).toHaveLength(5000);
    expect(r.truncated).toBe(true);
  });
  it("handles Unicode text and indexes", () => {
    const r = ok("世界", "g", "你好，世界！世界");
    expect(r.matches.map((m) => m.index)).toEqual([3, 6]);
  });
});

describe("replacement", () => {
  it("supports $1, $<name> and $&", () => {
    expect(ok("(\\w+)@(?<host>\\w+)", "g", "a@b c@d", "$<host>:$1 [$&]").replaced).toBe("b:a [a@b] d:c [c@d]");
    expect(ok("a", "", "aaa", "x").replaced).toBe("xaa");
    expect(ok("a", "g", "aaa", "").replaced).toBe("");
  });
});

describe("helpers", () => {
  it("finds group names in the source", () => {
    expect(groupNamesOf("(a)(?<n>b)(?:c)(?=d)(?<!e)[(]\\((f)")).toEqual([undefined, "n", undefined]);
  });
  it("splits text into highlight segments", () => {
    const text = "ab12cd34";
    const r = ok("\\d+", "g", text);
    expect(segments(text, r.matches)).toEqual([
      { text: "ab", match: -1 },
      { text: "12", match: 0 },
      { text: "cd", match: -1 },
      { text: "34", match: 1 },
    ]);
    expect(segments("", [])).toEqual([]);
  });
  it("computes line and column", () => {
    expect(lineColumn("ab\ncd", 4)).toEqual({ line: 2, column: 2 });
    expect(lineColumn("ab", 0)).toEqual({ line: 1, column: 1 });
  });
  it("orders flags", () => {
    expect(cleanFlags("yigxs")).toBe("gisy");
  });
});

describe("pattern library", () => {
  const find = (id: string) => LIBRARY.find((p) => p.id === id)!;
  const values = (id: string, text?: string) => {
    const p = find(id);
    return ok(p.pattern, p.flags, text ?? p.sample).matches.map((m) => m.value);
  };
  it("every pattern compiles and matches its own sample", () => {
    for (const p of LIBRARY) {
      expect(ok(p.pattern, p.flags, p.sample).matches.length, p.id).toBeGreaterThan(0);
      expect(p.name["zh-CN"] && p.name.en, p.id).toBeTruthy();
    }
    expect(new Set(LIBRARY.map((p) => p.id)).size).toBe(LIBRARY.length);
  });
  it("email", () => expect(values("email")).toEqual(["support@example.com", "a.b+tag@mail.example.co.uk"]));
  it("url", () => expect(values("url")).toEqual(["https://example.com/path?q=1#top", "http://sub.example.org:8080/"]));
  it("ipv4", () => expect(values("ipv4")).toEqual(["192.168.1.1", "10.0.0.255", "8.8.8.8"]));
  it("ipv6", () => expect(values("ipv6")).toEqual(["2001:0db8:85a3:0000:0000:8a2e:0370:7334", "::1", "fe80::1"]));
  it("cn mobile", () => expect(values("cn-mobile")).toEqual(["13812345678", "19900001111"]));
  it("cn id", () => expect(values("cn-id")).toEqual(["11010519491231002X", "440308199901012345"]));
  it("date", () => expect(values("date")).toEqual(["2024-03-15", "2025-12-01"]));
  it("time", () => expect(values("time")).toEqual(["09:30", "23:59:59"]));
  it("hex color", () => expect(values("hex-color")).toEqual(["#fff", "#2f6bff", "#00000080"]));
  it("chinese", () => expect(values("chinese")).toEqual(["你好", "世界", "是一个本地工具箱"]));
  it("integer", () => expect(values("integer")).toEqual(["-5", "42", "+7"]));
  it("uuid", () => expect(values("uuid")).toEqual(["123e4567-e89b-12d3-a456-426614174000"]));
});
