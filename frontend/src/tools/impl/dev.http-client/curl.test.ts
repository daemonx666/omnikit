import { describe, expect, it } from "vitest";
import { CurlParseError, parseCurl, shellQuote, toCurl, tokenize } from "./curl";
import { buildRequest, emptyRequest, fromCurl } from "./request";

describe("tokenize", () => {
  it("handles quotes, escapes and continuations", () => {
    expect(tokenize(`a 'b c' "d \\"e\\" \\$f" g\\ h`)).toEqual(["a", "b c", 'd "e" $f', "g h"]);
    expect(tokenize("curl \\\n  -H 'x: 1' \\\r\n  url")).toEqual(["curl", "-H", "x: 1", "url"]);
    expect(tokenize(`'' ""`)).toEqual(["", ""]);
    expect(tokenize(`$'a\\nb\\x41\\u4e2d'`)).toEqual(["a\nbA中"]);
    expect(tokenize(`"line1\\\nline2"`)).toEqual(["line1line2"]);
    expect(tokenize(`"a\\nb"`)).toEqual(["a\\nb"]);
  });
  it("rejects unterminated quotes", () => {
    expect(() => tokenize(`a 'b`)).toThrow(CurlParseError);
    expect(() => tokenize(`a "b`)).toThrow(CurlParseError);
  });
});

describe("parseCurl", () => {
  it("rejects non-curl input and missing URL", () => {
    expect(() => parseCurl("")).toThrow(CurlParseError);
    expect(() => parseCurl("wget http://x")).toThrow(CurlParseError);
    expect(() => parseCurl("curl -X POST")).toThrow(CurlParseError);
  });

  it("parses a simple GET and splits the query", () => {
    const c = parseCurl("curl https://api.example.com/v1/items?limit=10&q=a+b%20c#frag");
    expect(c.method).toBe("GET");
    expect(c.url).toBe("https://api.example.com/v1/items#frag");
    expect(c.query).toEqual([
      { name: "limit", value: "10" },
      { name: "q", value: "a+b%20c" },
    ]);
  });

  it("adds http:// to bare hosts and accepts --url", () => {
    expect(parseCurl("curl example.com/x").url).toBe("http://example.com/x");
    expect(parseCurl("curl --url https://a.test/p").url).toBe("https://a.test/p");
    expect(parseCurl("curl {{base}}/x").url).toBe("{{base}}/x");
  });

  it("parses -X, -H and JSON data from a multi-line Chrome style command", () => {
    const c = parseCurl(`curl 'https://api.test/users' \\
  -X PUT \\
  -H 'Content-Type: application/json' \\
  -H "Authorization: Bearer abc" \\
  --data-raw '{"name":"中文","n":1}' \\
  --compressed`);
    expect(c.method).toBe("PUT");
    expect(c.headers).toEqual([
      { name: "Content-Type", value: "application/json" },
      { name: "Authorization", value: "Bearer abc" },
    ]);
    expect(c.body.kind).toBe("raw");
    expect(c.body.text).toBe('{"name":"中文","n":1}');
    expect(c.warnings).toEqual([]);
  });

  it("infers POST for data and makes form rows from urlencoded data", () => {
    const c = parseCurl("curl -d 'a=1&b=x%20y' -d c=3 https://x.test");
    expect(c.method).toBe("POST");
    expect(c.body.kind).toBe("form");
    expect(c.body.form).toEqual([
      { name: "a", value: "1" },
      { name: "b", value: "x y" },
      { name: "c", value: "3" },
    ]);
    expect(c.headers).toContainEqual({ name: "Content-Type", value: "application/x-www-form-urlencoded" });
  });

  it("keeps non-form data raw", () => {
    const c = parseCurl(`curl -d 'plain text' https://x.test`);
    expect(c.body.kind).toBe("raw");
    expect(c.body.text).toBe("plain text");
  });

  it("handles --data-binary @file and --data-raw @literal", () => {
    expect(parseCurl("curl --data-binary @/tmp/a.bin https://x.test").body).toMatchObject({ kind: "file", filePath: "/tmp/a.bin" });
    expect(parseCurl("curl --data-raw @literal https://x.test").body).toMatchObject({ kind: "raw", text: "@literal" });
  });

  it("parses -F multipart with files, type and filename", () => {
    const c = parseCurl(`curl -F 'name=Ann' -F 'file=@/tmp/a.png;type=image/png;filename=pic.png' --form-string 'x=@not-a-file' https://x.test/up`);
    expect(c.method).toBe("POST");
    expect(c.body.kind).toBe("multipart");
    expect(c.body.parts).toEqual([
      { name: "name", value: "Ann", filePath: "", fileName: "", contentType: "" },
      { name: "file", value: "", filePath: "/tmp/a.png", fileName: "pic.png", contentType: "image/png" },
      { name: "x", value: "@not-a-file", filePath: "", fileName: "", contentType: "" },
    ]);
  });

  it("parses -u, -A, -e, -b, -m, -x, -L, -k and combined short flags", () => {
    const c = parseCurl(`curl -sSLk -u 'me:p:w' -A 'UA/1' -e http://ref -b 'a=1' -m 2.5 -x http://proxy:8080 https://x.test`);
    expect(c.auth).toEqual({ user: "me", pass: "p:w" });
    expect(c.follow).toBe(true);
    expect(c.insecure).toBe(true);
    expect(c.timeoutSec).toBe(3);
    expect(c.proxy).toBe("http://proxy:8080");
    expect(c.headers).toEqual([
      { name: "User-Agent", value: "UA/1" },
      { name: "Referer", value: "http://ref" },
      { name: "Cookie", value: "a=1" },
    ]);
  });

  it("accepts attached values and --opt=value", () => {
    const c = parseCurl(`curl -XPOST -H'X-A: 1' --header=X-B:2 --request=DELETE https://x.test`);
    expect(c.method).toBe("DELETE");
    expect(c.headers).toEqual([
      { name: "X-A", value: "1" },
      { name: "X-B", value: "2" },
    ]);
  });

  it("-I is HEAD and -G moves data into the query", () => {
    expect(parseCurl("curl -I https://x.test").method).toBe("HEAD");
    const g = parseCurl("curl -G -d 'a=1' -d 'b=2' https://x.test/s");
    expect(g.method).toBe("GET");
    expect(g.query).toEqual([
      { name: "a", value: "1" },
      { name: "b", value: "2" },
    ]);
    expect(g.body.kind).toBe("none");
  });

  it("--data-urlencode and --json", () => {
    const c = parseCurl(`curl --data-urlencode 'q=a b&c' --data-urlencode 'é' https://x.test`);
    expect(c.body.text).toBe("q=a%20b%26c&%C3%A9");
    const j = parseCurl(`curl --json '{"a":1}' https://x.test`);
    expect(j.method).toBe("POST");
    expect(j.headers.map((h) => h.name)).toEqual(["Content-Type", "Accept"]);
  });

  it("reports ignored options and skips their values", () => {
    const c = parseCurl("curl -o out.txt --retry 3 --weird-flag https://x.test");
    expect(c.url).toBe("https://x.test");
    expect(c.warnings).toEqual(["-o", "--retry", "--weird-flag"]);
  });

  it("ignores a leading prompt and handles Windows exe name", () => {
    expect(parseCurl("$ curl https://x.test").url).toBe("https://x.test");
    expect(parseCurl("curl.exe https://x.test").url).toBe("https://x.test");
  });
});

describe("toCurl", () => {
  it("quotes safely", () => {
    expect(shellQuote("abc")).toBe("abc");
    expect(shellQuote("it's")).toBe(`'it'\\''s'`);
    expect(shellQuote("")).toBe("''");
    expect(shellQuote("a b")).toBe("'a b'");
  });

  it("writes a command that parses back to the same request", () => {
    const m = emptyRequest();
    m.method = "POST";
    m.url = "https://api.test/a b";
    m.params = [{ enabled: true, name: "q", value: "中 文" }];
    m.headers = [
      { enabled: true, name: "X-Token", value: `it's "quoted"` },
      { enabled: false, name: "X-Off", value: "1" },
    ];
    m.body.kind = "json";
    m.body.text = '{"a":"x\ny"}';
    m.follow = true;
    m.verifyTls = false;
    m.timeoutSec = 9;
    const { req } = buildRequest(m, [], "id");
    const cmd = toCurl(req);
    expect(cmd.startsWith("curl ")).toBe(true);
    expect(cmd).not.toContain("X-Off");
    const back = parseCurl(cmd);
    expect(back.method).toBe("POST");
    expect(back.headers).toEqual(req.headers);
    expect(back.body.text).toBe(req.body.text);
    expect(back.follow && back.insecure).toBe(true);
    expect(back.timeoutSec).toBe(9);
    expect(back.url + "?" + back.query.map((q) => `${q.name}=${q.value}`).join("&")).toBe(req.url);
  });

  it("round-trips multipart, file and form bodies and HEAD/GET", () => {
    const m = emptyRequest();
    m.url = "https://x.test/up";
    m.method = "POST";
    m.body.kind = "multipart";
    m.body.parts = [
      { enabled: true, name: "a", value: "@x;y", filePath: "", fileName: "", contentType: "" },
      { enabled: true, name: "f", value: "", filePath: "/tmp/z.txt", fileName: "z.txt", contentType: "text/plain" },
    ];
    let back = parseCurl(toCurl(buildRequest(m, [], "").req));
    expect(back.body.parts).toEqual([
      { name: "a", value: "@x;y", filePath: "", fileName: "", contentType: "" },
      { name: "f", value: "", filePath: "/tmp/z.txt", fileName: "z.txt", contentType: "text/plain" },
    ]);

    m.body.kind = "form";
    m.body.form = [{ enabled: true, name: "k k", value: "v&=" }];
    back = parseCurl(toCurl(buildRequest(m, [], "").req));
    expect(back.body.form).toEqual([{ name: "k k", value: "v&=" }]);

    m.body.kind = "file";
    m.body.filePath = "/tmp/b.bin";
    back = parseCurl(toCurl(buildRequest(m, [], "").req));
    expect(back.body).toMatchObject({ kind: "file", filePath: "/tmp/b.bin" });

    m.method = "HEAD";
    m.body.kind = "none";
    expect(toCurl(buildRequest(m, [], "").req)).toContain("-I");
    m.method = "DELETE";
    expect(parseCurl(toCurl(buildRequest(m, [], "").req)).method).toBe("DELETE");
  });

  it("fromCurl fills the editor sensibly", () => {
    const m = fromCurl(parseCurl(`curl -X POST https://x.test/a?x=1 -H 'Content-Type: application/json' -d '{"a":1}' -u u:p`));
    expect(m.body.kind).toBe("json");
    expect(m.headers).toEqual([]);
    expect(m.params).toEqual([{ enabled: true, name: "x", value: "1" }]);
    expect(m.auth).toMatchObject({ type: "basic", user: "u", pass: "p" });
    const f = fromCurl(parseCurl(`curl -d 'a=1' https://x.test`));
    expect(f.body.kind).toBe("form");
    expect(f.headers).toEqual([]);
  });
});
