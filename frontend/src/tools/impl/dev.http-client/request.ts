// Request model of the editor and how it becomes what Go sends.
import type { HttpBody, HttpPart, HttpRequest, KV } from "../../../../bindings/github.com/daemonx666/omnikit/internal/tools/devtools/models";
import { substitute, varMap, type VarRow } from "./vars";
import type { CurlImport } from "./curl";

export interface Row {
  enabled: boolean;
  name: string;
  value: string;
}
export interface PartRow extends HttpPart {
  enabled: boolean;
  /** The part is a file (shown with the file picker) rather than text. */
  file?: boolean;
}
export type BodyKind = "none" | "json" | "raw" | "form" | "multipart" | "file";
export type AuthType = "none" | "bearer" | "basic";

export interface RequestModel {
  method: string;
  url: string;
  params: Row[];
  headers: Row[];
  auth: { type: AuthType; token: string; user: string; pass: string };
  body: { kind: BodyKind; text: string; contentType: string; form: Row[]; parts: PartRow[]; filePath: string };
  timeoutSec: number;
  follow: boolean;
  verifyTls: boolean;
  /** "" = from the environment, "none" = direct, or a proxy URL. */
  proxy: string;
}

export const METHODS = ["GET", "POST", "PUT", "PATCH", "DELETE", "HEAD", "OPTIONS"];
export const RAW_TYPES = ["text/plain", "application/xml", "text/html", "application/javascript", "text/csv"];

export function emptyRequest(): RequestModel {
  return {
    method: "GET",
    url: "",
    params: [],
    headers: [],
    auth: { type: "none", token: "", user: "", pass: "" },
    body: { kind: "none", text: "", contentType: "text/plain", form: [], parts: [], filePath: "" },
    timeoutSec: 30,
    follow: true,
    verifyTls: true,
    proxy: "",
  };
}

const HEX2 = /%[0-9A-Fa-f]{2}/;

/** Percent-encode a query name or value; existing %XX escapes and '+' are kept as typed. */
export function encodeQueryPart(s: string): string {
  let out = "";
  for (let i = 0; i < s.length; ) {
    if (s[i] === "%" && HEX2.test(s.slice(i, i + 3))) {
      out += s.slice(i, i + 3);
      i += 3;
    } else if (s[i] === "+") {
      out += "+";
      i++;
    } else {
      const cp = s.codePointAt(i) as number;
      const ch = String.fromCodePoint(cp);
      out += encodeURIComponent(ch);
      i += ch.length;
    }
  }
  return out;
}

/** URL + query rows. A fragment (#…) is dropped (it is never sent). */
export function buildUrl(url: string, params: KV[]): string {
  let base = url.trim();
  const h = base.indexOf("#");
  if (h >= 0) base = base.slice(0, h);
  const q = params.filter((p) => p.name !== "" || p.value !== "").map((p) => `${encodeQueryPart(p.name)}=${encodeQueryPart(p.value)}`);
  if (!q.length) return base;
  const sep = !base.includes("?") ? "?" : base.endsWith("?") || base.endsWith("&") ? "" : "&";
  return base + sep + q.join("&");
}

export function utf8ToBase64(s: string): string {
  const bytes = new TextEncoder().encode(s);
  let bin = "";
  for (const b of bytes) bin += String.fromCharCode(b);
  return btoa(bin);
}

export interface Built {
  req: HttpRequest;
  /** Variable names that are used but not defined. */
  missing: string[];
}

function hasHeader(h: KV[], name: string): boolean {
  return h.some((x) => x.name.toLowerCase() === name.toLowerCase());
}

/** Resolve variables and turn the model into the request Go sends. */
export function buildRequest(m: RequestModel, vars: VarRow[], id: string): Built {
  const map = varMap(vars);
  const missing: string[] = [];
  const sub = (s: string) => {
    const r = substitute(s, map);
    for (const n of r.missing) if (!missing.includes(n)) missing.push(n);
    return r.text;
  };
  const on = <T extends { enabled: boolean }>(rows: T[]) => rows.filter((r) => r.enabled);

  const params = on(m.params).map((p) => ({ name: sub(p.name), value: sub(p.value) }));
  const headers: KV[] = on(m.headers)
    .filter((h) => h.name.trim())
    .map((h) => ({ name: sub(h.name.trim()), value: sub(h.value) }));

  if (m.auth.type === "bearer" && m.auth.token && !hasHeader(headers, "Authorization")) {
    headers.push({ name: "Authorization", value: `Bearer ${sub(m.auth.token)}` });
  } else if (m.auth.type === "basic" && (m.auth.user || m.auth.pass) && !hasHeader(headers, "Authorization")) {
    headers.push({ name: "Authorization", value: `Basic ${utf8ToBase64(`${sub(m.auth.user)}:${sub(m.auth.pass)}`)}` });
  }

  const body: HttpBody = { kind: "none", text: "", form: [], parts: [], filePath: "" };
  const b = m.body;
  const noBodyMethod = m.method === "GET" || m.method === "HEAD";
  if (b.kind === "json") {
    body.kind = "raw";
    body.text = sub(b.text);
    if (!hasHeader(headers, "Content-Type")) headers.push({ name: "Content-Type", value: "application/json" });
  } else if (b.kind === "raw") {
    body.kind = "raw";
    body.text = sub(b.text);
    if (b.contentType && !hasHeader(headers, "Content-Type")) headers.push({ name: "Content-Type", value: b.contentType });
  } else if (b.kind === "form") {
    body.kind = "form";
    body.form = on(b.form).map((f) => ({ name: sub(f.name), value: sub(f.value) }));
    if (!hasHeader(headers, "Content-Type")) headers.push({ name: "Content-Type", value: "application/x-www-form-urlencoded" });
  } else if (b.kind === "multipart") {
    body.kind = "multipart";
    body.parts = on(b.parts).map((p) => ({ name: sub(p.name), value: sub(p.value), filePath: p.filePath, fileName: p.fileName, contentType: p.contentType }));
    // Go sets the content type with its boundary; a hand-written one would have no boundary.
    for (let i = headers.length - 1; i >= 0; i--) if (headers[i].name.toLowerCase() === "content-type") headers.splice(i, 1);
  } else if (b.kind === "file") {
    body.kind = "file";
    body.filePath = b.filePath;
  }
  if (noBodyMethod && body.kind === "none") body.kind = "none";

  const req: HttpRequest = {
    id,
    method: m.method.toUpperCase(),
    url: buildUrl(sub(m.url), params),
    headers,
    body,
    timeoutSec: Math.max(0, Math.floor(m.timeoutSec || 0)),
    followRedirects: m.follow,
    insecureTls: !m.verifyTls,
    proxy: m.proxy.trim(),
  };
  return { req, missing };
}

/** Fill the editor from an imported cURL command. */
export function fromCurl(c: CurlImport): RequestModel {
  const m = emptyRequest();
  m.method = c.method;
  m.url = c.url;
  m.params = c.query.map((q) => ({ enabled: true, name: q.name, value: q.value }));
  m.headers = c.headers.map((h) => ({ enabled: true, name: h.name, value: h.value }));
  if (c.auth) m.auth = { type: "basic", token: "", user: c.auth.user, pass: c.auth.pass };
  const ct = c.headers.find((h) => h.name.toLowerCase() === "content-type")?.value.toLowerCase() ?? "";
  switch (c.body.kind) {
    case "raw":
      m.body.kind = ct.includes("json") ? "json" : "raw";
      m.body.text = c.body.text;
      if (m.body.kind === "raw") {
        const hit = m.headers.findIndex((h) => h.name.toLowerCase() === "content-type");
        if (hit >= 0 && RAW_TYPES.includes(m.headers[hit].value.split(";")[0].trim())) {
          m.body.contentType = m.headers[hit].value.split(";")[0].trim();
          m.headers.splice(hit, 1);
        }
      } else {
        // The JSON editor adds the header itself.
        const hit = m.headers.findIndex((h) => h.name.toLowerCase() === "content-type" && h.value.trim().toLowerCase() === "application/json");
        if (hit >= 0) m.headers.splice(hit, 1);
      }
      break;
    case "form": {
      m.body.kind = "form";
      m.body.form = c.body.form.map((f) => ({ enabled: true, name: f.name, value: f.value }));
      const hit = m.headers.findIndex((h) => h.name.toLowerCase() === "content-type" && h.value.trim().toLowerCase() === "application/x-www-form-urlencoded");
      if (hit >= 0) m.headers.splice(hit, 1);
      break;
    }
    case "multipart":
      m.body.kind = "multipart";
      m.body.parts = c.body.parts.map((p) => ({ ...p, enabled: true, file: !!p.filePath }));
      break;
    case "file":
      m.body.kind = "file";
      m.body.filePath = c.body.filePath;
      break;
  }
  m.follow = c.follow;
  m.verifyTls = !c.insecure;
  if (c.timeoutSec) m.timeoutSec = c.timeoutSec;
  m.proxy = c.proxy;
  return m;
}
