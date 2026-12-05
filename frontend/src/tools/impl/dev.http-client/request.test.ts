import { describe, expect, it } from "vitest";
import { buildRequest, buildUrl, emptyRequest, encodeQueryPart, utf8ToBase64 } from "./request";
import { substitute, varMap } from "./vars";
import { HISTORY_MAX, parseDoc, pushHistory, serializeDoc, emptyDoc, type HistoryItem } from "./history";

describe("variables", () => {
  const vars = varMap([
    { enabled: true, name: "host", value: "api.test" },
    { enabled: true, name: "token", value: "s3cr3t" },
    { enabled: false, name: "off", value: "x" },
    { enabled: true, name: "  ", value: "blank" },
    { enabled: true, name: "loop", value: "{{host}}" },
  ]);
  it("replaces known names and reports missing ones", () => {
    expect(substitute("https://{{host}}/a?t={{ token }}", vars)).toEqual({ text: "https://api.test/a?t=s3cr3t", missing: [] });
    expect(substitute("{{nope}} {{off}} {{nope}}", vars)).toEqual({ text: "{{nope}} {{off}} {{nope}}", missing: ["nope", "off"] });
  });
  it("does not substitute inside replacements and ignores odd braces", () => {
    expect(substitute("{{loop}}", vars).text).toBe("{{host}}");
    expect(substitute("{ {host} } {{}} {{ho st}}", vars)).toEqual({ text: "{ {host} } {{}} {{ho st}}", missing: [] });
    expect(substitute("", vars).text).toBe("");
    expect(substitute("中文{{host}}😀", vars).text).toBe("中文api.test😀");
  });
});

describe("URL building", () => {
  it("appends and encodes query rows, keeps typed escapes and '+'", () => {
    expect(encodeQueryPart("a b&c=d/é😀")).toBe("a%20b%26c%3Dd%2F%C3%A9%F0%9F%98%80");
    expect(encodeQueryPart("100%")).toBe("100%25");
    expect(encodeQueryPart("a%20b+c")).toBe("a%20b+c");
    expect(buildUrl("https://x.test/p", [{ name: "a", value: "1" }])).toBe("https://x.test/p?a=1");
    expect(buildUrl("https://x.test/p?z=0", [{ name: "a", value: "1" }])).toBe("https://x.test/p?z=0&a=1");
    expect(buildUrl("https://x.test/p?", [{ name: "a", value: "1" }])).toBe("https://x.test/p?a=1");
    expect(buildUrl("https://x.test/p#top", [{ name: "a", value: "" }])).toBe("https://x.test/p?a=");
    expect(buildUrl("  https://x.test/p  ", [{ name: "", value: "" }])).toBe("https://x.test/p");
  });
});

describe("buildRequest", () => {
  it("substitutes everywhere, skips disabled rows and adds auth and content type", () => {
    const m = emptyRequest();
    m.method = "post";
    m.url = "https://{{host}}/x";
    m.params = [
      { enabled: true, name: "k", value: "{{v}}" },
      { enabled: false, name: "off", value: "1" },
    ];
    m.headers = [
      { enabled: true, name: " X-A ", value: "{{v}}" },
      { enabled: false, name: "X-B", value: "1" },
      { enabled: true, name: "", value: "ignored" },
    ];
    m.auth = { type: "bearer", token: "{{tok}}", user: "", pass: "" };
    m.body.kind = "json";
    m.body.text = '{"a":"{{v}}","b":"{{missing}}"}';
    const { req, missing } = buildRequest(
      m,
      [
        { enabled: true, name: "host", value: "h.test" },
        { enabled: true, name: "v", value: "1" },
        { enabled: true, name: "tok", value: "T" },
      ],
      "id1",
    );
    expect(req.method).toBe("POST");
    expect(req.url).toBe("https://h.test/x?k=1");
    expect(req.headers).toEqual([
      { name: "X-A", value: "1" },
      { name: "Authorization", value: "Bearer T" },
      { name: "Content-Type", value: "application/json" },
    ]);
    expect(req.body).toMatchObject({ kind: "raw", text: '{"a":"1","b":"{{missing}}"}' });
    expect(missing).toEqual(["missing"]);
  });

  it("basic auth is UTF-8 base64 and explicit headers win", () => {
    expect(utf8ToBase64("用户:密码")).toBe("55So5oi3OuWvhueggQ==");
    const m = emptyRequest();
    m.url = "https://x.test";
    m.auth = { type: "basic", token: "", user: "用户", pass: "密码" };
    expect(buildRequest(m, [], "").req.headers).toEqual([{ name: "Authorization", value: "Basic 55So5oi3OuWvhueggQ==" }]);
    m.headers = [{ enabled: true, name: "authorization", value: "Custom" }];
    expect(buildRequest(m, [], "").req.headers).toEqual([{ name: "authorization", value: "Custom" }]);
  });

  it("form, multipart and file bodies", () => {
    const m = emptyRequest();
    m.url = "https://x.test";
    m.method = "POST";
    m.headers = [{ enabled: true, name: "Content-Type", value: "multipart/form-data" }];
    m.body.kind = "multipart";
    m.body.parts = [
      { enabled: true, name: "a", value: "{{v}}", filePath: "", fileName: "", contentType: "" },
      { enabled: false, name: "b", value: "", filePath: "/x", fileName: "", contentType: "" },
    ];
    let r = buildRequest(m, [{ enabled: true, name: "v", value: "9" }], "").req;
    expect(r.headers).toEqual([]); // Go adds the boundary header
    expect(r.body.parts).toHaveLength(1);
    expect(r.body.parts?.[0].value).toBe("9");
    m.headers = [];
    m.body.kind = "form";
    m.body.form = [{ enabled: true, name: "a", value: "1" }];
    r = buildRequest(m, [], "").req;
    expect(r.headers).toEqual([{ name: "Content-Type", value: "application/x-www-form-urlencoded" }]);
    m.body.kind = "file";
    m.body.filePath = "/tmp/f";
    expect(buildRequest(m, [], "").req.body).toMatchObject({ kind: "file", filePath: "/tmp/f" });
  });

  it("maps options", () => {
    const m = emptyRequest();
    m.url = "https://x.test";
    m.verifyTls = false;
    m.follow = false;
    m.timeoutSec = 12.7;
    m.proxy = " none ";
    expect(buildRequest(m, [], "z").req).toMatchObject({ id: "z", insecureTls: true, followRedirects: false, timeoutSec: 12, proxy: "none" });
  });
});

describe("history document", () => {
  const item = (n: number, url = `https://x.test/${n}`): HistoryItem => {
    const request = emptyRequest();
    request.url = url;
    return { id: String(n), at: n, status: 200, ms: 1, request };
  };
  it("keeps the newest 50 and replaces duplicates", () => {
    let list: HistoryItem[] = [];
    for (let i = 0; i < 60; i++) list = pushHistory(list, item(i));
    expect(list).toHaveLength(HISTORY_MAX);
    expect(list[0].id).toBe("59");
    list = pushHistory(list, item(100, "https://x.test/30"));
    expect(list).toHaveLength(HISTORY_MAX);
    expect(list.filter((h) => h.request.url === "https://x.test/30")).toHaveLength(1);
    expect(list[0].id).toBe("100");
  });
  it("round-trips and survives damaged data", () => {
    const d = emptyDoc();
    d.vars = [{ enabled: true, name: "a", value: "中文" }];
    d.history = [item(1)];
    d.current.url = "https://c.test";
    const back = parseDoc(serializeDoc(d));
    expect(back).toEqual(d);
    for (const bad of ["", "not json", "null", "[]", '{"history":5,"vars":"x","current":{"body":3,"params":"p"}}']) {
      const x = parseDoc(bad);
      expect(Array.isArray(x.history) && Array.isArray(x.vars)).toBe(true);
      expect(Array.isArray(x.current.params) && Array.isArray(x.current.body.form)).toBe(true);
    }
    expect(parseDoc('{"current":{"url":"u"}}').current.url).toBe("u");
  });
});
