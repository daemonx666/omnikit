import { describe, expect, it } from "vitest";
import { decode, encode, parseQuery, parseUrl } from "./url";

describe("encode", () => {
  it("component mode escapes reserved characters", () => {
    expect(encode("a b&c=d/é?", "component").output).toBe("a%20b%26c%3Dd%2F%C3%A9%3F");
  });
  it("uri mode keeps URL structure", () => {
    expect(encode("https://x.com/a b?q=中文&r=1#h", "uri").output).toBe("https://x.com/a%20b?q=%E4%B8%AD%E6%96%87&r=1#h");
  });
  it("form mode uses + for spaces and escapes more", () => {
    expect(encode("a b+c (1)!~'*", "form").output).toBe("a+b%2Bc+%281%29%21%7E%27*");
  });
  it("handles emoji and reports lone surrogates", () => {
    expect(encode("😀", "component").output).toBe("%F0%9F%98%80");
    const r = encode("\ud800", "component");
    expect(r.ok).toBe(false);
    expect(r.error).toBe("surrogate");
  });
  it("empty is fine", () => {
    expect(encode("", "component")).toEqual({ ok: true, output: "", malformed: 0 });
  });
});

describe("decode", () => {
  it("decodes UTF-8 sequences", () => {
    expect(decode("%E4%B8%AD%E6%96%87%20%F0%9F%98%80", "component")).toMatchObject({ output: "中文 😀", malformed: 0 });
  });
  it("form mode turns + into space, other modes keep it", () => {
    expect(decode("a+b%2Bc", "form").output).toBe("a b+c");
    expect(decode("a+b%2Bc", "component").output).toBe("a+b+c");
  });
  it("uri mode keeps reserved escapes", () => {
    expect(decode("a%2Fb%20c%3Fx", "uri").output).toBe("a%2Fb c%3Fx");
  });
  it("does not throw on malformed escapes and counts them", () => {
    expect(decode("100%", "component")).toEqual({ ok: true, output: "100%", malformed: 1 });
    expect(decode("%zz%41", "component")).toMatchObject({ output: "%zzA", malformed: 1 });
    // truncated UTF-8: valid part decoded, broken byte kept
    expect(decode("%E4%B8%AD%E4%B8", "component")).toMatchObject({ output: "中%E4%B8", malformed: 2 });
    expect(decode("%FF", "uri")).toMatchObject({ output: "%FF", malformed: 1 });
  });
  it("round-trips", () => {
    const s = "a b&c=d/é?😀中文%+";
    for (const m of ["component", "uri", "form"] as const) {
      const e = encode(s, m).output;
      expect(decode(e, m).output).toBe(s);
    }
  });
});

describe("URL parser", () => {
  it("splits a URL into parts", () => {
    const r = parseUrl("https://user:p%40ss@example.com:8080/a/%E4%B8%AD?x=1&y=a%20b+c&x=2&empty=&flag#sec%201");
    expect(r.ok).toBe(true);
    if (!r.ok) return;
    const v = r.value;
    expect(v).toMatchObject({
      protocol: "https:",
      username: "user",
      password: "p@ss",
      host: "example.com:8080",
      hostname: "example.com",
      port: "8080",
      path: "/a/%E4%B8%AD",
      pathDecoded: "/a/中",
      hash: "#sec%201",
      hashDecoded: "#sec 1",
      origin: "https://example.com:8080",
    });
    expect(v.params).toEqual([
      { key: "x", value: "1" },
      { key: "y", value: "a b c" },
      { key: "x", value: "2" },
      { key: "empty", value: "" },
      { key: "flag", value: "" },
    ]);
  });
  it("accepts scheme-less input and rejects junk", () => {
    const r = parseUrl("example.com/path?q=1");
    expect(r.ok && r.value.protocol).toBe("https:");
    expect(parseUrl("").ok).toBe(false);
    expect(parseUrl("http://").ok).toBe(false);
    expect(parseUrl("not a url").ok).toBe(false);
  });
  it("decodes query params with malformed escapes", () => {
    expect(parseQuery("?a=%E4&b=100%&c=%41")).toEqual([
      { key: "a", value: "%E4" },
      { key: "b", value: "100%" },
      { key: "c", value: "A" },
    ]);
  });
});
