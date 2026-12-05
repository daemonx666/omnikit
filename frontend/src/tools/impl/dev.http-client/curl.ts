// cURL command ↔ request model. Pure functions, no I/O.
import type { HttpBody, HttpPart, HttpRequest, KV } from "../../../../bindings/github.com/daemonx666/omnikit/internal/tools/devtools/models";

export interface CurlImport {
  method: string;
  /** URL without the query string. */
  url: string;
  /** Query parameters, raw (not decoded) so that the request is sent exactly as written. */
  query: KV[];
  headers: KV[];
  body: { kind: "none" | "raw" | "form" | "multipart" | "file"; text: string; form: KV[]; parts: HttpPart[]; filePath: string };
  auth: { user: string; pass: string } | null;
  follow: boolean;
  insecure: boolean;
  timeoutSec: number;
  proxy: string;
  /** Options that were understood but not applied, or arguments that were ignored. */
  warnings: string[];
}

export class CurlParseError extends Error {}

/** Split a shell command line into words: quotes, $'…', backslashes and line continuations. */
export function tokenize(input: string): string[] {
  const out: string[] = [];
  let cur = "";
  let has = false;
  const s = input.replace(/\r\n/g, "\n");
  let i = 0;
  const push = () => {
    if (has) out.push(cur);
    cur = "";
    has = false;
  };
  while (i < s.length) {
    const c = s[i];
    if (c === "\\") {
      if (s[i + 1] === "\n") {
        i += 2; // continuation
        continue;
      }
      if (i + 1 < s.length) {
        cur += s[i + 1];
        has = true;
      }
      i += 2;
    } else if (c === "'") {
      const end = s.indexOf("'", i + 1);
      if (end < 0) throw new CurlParseError("unterminated '");
      cur += s.slice(i + 1, end);
      has = true;
      i = end + 1;
    } else if (c === '"') {
      i++;
      has = true;
      for (;;) {
        if (i >= s.length) throw new CurlParseError('unterminated "');
        const d = s[i];
        if (d === '"') {
          i++;
          break;
        }
        if (d === "\\" && i + 1 < s.length) {
          const n = s[i + 1];
          if (n === "\n") {
            i += 2;
            continue;
          }
          if (n === '"' || n === "\\" || n === "$" || n === "`") {
            cur += n;
            i += 2;
            continue;
          }
        }
        cur += d;
        i++;
      }
    } else if (c === "$" && s[i + 1] === "'") {
      i += 2;
      has = true;
      for (;;) {
        if (i >= s.length) throw new CurlParseError("unterminated $'");
        const d = s[i];
        if (d === "'") {
          i++;
          break;
        }
        if (d === "\\" && i + 1 < s.length) {
          const n = s[i + 1];
          const simple: Record<string, string> = { n: "\n", t: "\t", r: "\r", "\\": "\\", "'": "'", '"': '"', a: "\x07", b: "\b", f: "\f", v: "\v", e: "\x1b" };
          if (n in simple) {
            cur += simple[n];
            i += 2;
            continue;
          }
          const hex = /^(x[0-9a-fA-F]{1,2}|u[0-9a-fA-F]{1,4}|U[0-9a-fA-F]{1,8})/.exec(s.slice(i + 1));
          if (hex) {
            cur += String.fromCodePoint(parseInt(hex[1].slice(1), 16));
            i += 1 + hex[1].length;
            continue;
          }
          const oct = /^[0-7]{1,3}/.exec(s.slice(i + 1));
          if (oct) {
            cur += String.fromCharCode(parseInt(oct[0], 8));
            i += 1 + oct[0].length;
            continue;
          }
        }
        cur += d;
        i++;
      }
    } else if (/\s/.test(c)) {
      push();
      i++;
    } else {
      cur += c;
      has = true;
      i++;
    }
  }
  push();
  return out;
}

const SHORT_WITH_VALUE = new Set(["X", "H", "d", "F", "u", "A", "e", "b", "m", "x", "o", "T", "w", "K", "c", "D", "E", "r", "y", "Y", "z", "C", "t", "Q", "P", "U"]);
const LONG_WITH_VALUE = new Set([
  "request", "header", "data", "data-raw", "data-binary", "data-ascii", "data-urlencode", "form", "form-string", "user", "user-agent", "referer", "cookie",
  "max-time", "proxy", "output", "url", "json", "connect-timeout", "cacert", "cert", "key", "resolve", "upload-file", "write-out", "config", "cookie-jar",
  "dump-header", "range", "retry", "retry-delay", "limit-rate", "interface", "noproxy", "proxy-user", "oauth2-bearer", "aws-sigv4", "connect-to", "capath",
  "cert-type", "key-type", "pass", "ciphers", "tls-max", "tlsv1.3", "http2-prior-knowledge", "unix-socket", "request-target", "expect100-timeout", "max-redirs",
]);
// A few of the above are flags in newer curl; keep this list to those that take a value.
LONG_WITH_VALUE.delete("tlsv1.3");
LONG_WITH_VALUE.delete("http2-prior-knowledge");

function splitFirst(s: string, ch: string): [string, string] {
  const i = s.indexOf(ch);
  return i < 0 ? [s, ""] : [s.slice(0, i), s.slice(i + 1)];
}

function urlencodeData(v: string): string {
  // curl --data-urlencode: "content", "=content", "name=content"
  const eq = v.indexOf("=");
  if (eq < 0) return encodeURIComponent(v);
  const name = v.slice(0, eq);
  const content = encodeURIComponent(v.slice(eq + 1));
  return name ? `${name}=${content}` : content;
}

function parseForm(v: string, parts: HttpPart[], warnings: string[], literal: boolean) {
  const eq = v.indexOf("=");
  if (eq < 0) {
    warnings.push(`-F ${v}`);
    return;
  }
  const name = v.slice(0, eq);
  const rest = v.slice(eq + 1);
  if (!literal && rest.startsWith("@")) {
    const [path, ...mods] = splitSemis(rest.slice(1));
    const part: HttpPart = { name, value: "", filePath: path, fileName: "", contentType: "" };
    for (const m of mods) {
      const [k, val] = splitFirst(m, "=");
      if (k === "type") part.contentType = val;
      else if (k === "filename") part.fileName = val;
    }
    parts.push(part);
  } else if (!literal && rest.startsWith("<")) {
    warnings.push(`-F ${name}=<file (sent as plain text of the path)`);
    parts.push({ name, value: rest, filePath: "", fileName: "", contentType: "" });
  } else {
    const value = literal ? rest : rest.replace(/;type=[^;]*$/, "");
    parts.push({ name, value, filePath: "", fileName: "", contentType: "" });
  }
}

function splitSemis(s: string): string[] {
  return s.split(";");
}

/** Parse a `curl …` command. Throws CurlParseError when it is not a curl command or has no URL. */
export function parseCurl(command: string): CurlImport {
  let words = tokenize(command.trim());
  while (words.length && (words[0] === "$" || words[0] === ">")) words.shift();
  if (!words.length || !/(^|\/)curl(\.exe)?$/i.test(words[0])) throw new CurlParseError("not a curl command");
  words = words.slice(1);

  const r: CurlImport = {
    method: "",
    url: "",
    query: [],
    headers: [],
    body: { kind: "none", text: "", form: [], parts: [], filePath: "" },
    auth: null,
    follow: false,
    insecure: false,
    timeoutSec: 0,
    proxy: "",
    warnings: [],
  };
  let url = "";
  const data: string[] = [];
  let dataFile = "";
  const parts: HttpPart[] = [];
  let head = false;
  let get = false;

  const apply = (opt: string, value: string) => {
    switch (opt) {
      case "X":
      case "request":
        r.method = value.toUpperCase();
        break;
      case "H":
      case "header": {
        const [name, val] = splitFirst(value, ":");
        if (value.includes(":")) {
          if (val.trim() !== "") r.headers.push({ name: name.trim(), value: val.trim() });
        } else if (value.endsWith(";")) r.headers.push({ name: value.slice(0, -1).trim(), value: "" });
        break;
      }
      case "d":
      case "data":
      case "data-ascii":
      case "data-binary":
      case "data-raw":
        if (opt !== "data-raw" && value.startsWith("@")) {
          dataFile = value.slice(1);
          data.push("");
        } else data.push(value);
        break;
      case "data-urlencode":
        data.push(urlencodeData(value));
        break;
      case "json":
        data.push(value);
        if (!r.headers.some((h) => h.name.toLowerCase() === "content-type")) r.headers.push({ name: "Content-Type", value: "application/json" });
        if (!r.headers.some((h) => h.name.toLowerCase() === "accept")) r.headers.push({ name: "Accept", value: "application/json" });
        break;
      case "F":
      case "form":
        parseForm(value, parts, r.warnings, false);
        break;
      case "form-string":
        parseForm(value, parts, r.warnings, true);
        break;
      case "u":
      case "user": {
        const [user, pass] = splitFirst(value, ":");
        r.auth = { user, pass };
        break;
      }
      case "A":
      case "user-agent":
        r.headers.push({ name: "User-Agent", value });
        break;
      case "e":
      case "referer":
        r.headers.push({ name: "Referer", value });
        break;
      case "b":
      case "cookie":
        if (value.includes("=")) r.headers.push({ name: "Cookie", value });
        else r.warnings.push(`--cookie ${value}`);
        break;
      case "m":
      case "max-time": {
        const n = Number(value);
        if (Number.isFinite(n) && n > 0) r.timeoutSec = Math.ceil(n);
        break;
      }
      case "x":
      case "proxy":
        r.proxy = value;
        break;
      case "noproxy":
        if (value === "*") r.proxy = "none";
        break;
      case "url":
        url = value;
        break;
      default:
        r.warnings.push(opt.length === 1 ? `-${opt}` : `--${opt}`);
    }
  };
  const flag = (opt: string) => {
    switch (opt) {
      case "L":
      case "location":
        r.follow = true;
        break;
      case "k":
      case "insecure":
        r.insecure = true;
        break;
      case "I":
      case "head":
        head = true;
        break;
      case "G":
      case "get":
        get = true;
        break;
      case "compressed": // the client decompresses gzip/deflate by itself
      case "s":
      case "silent":
      case "S":
      case "show-error":
      case "v":
      case "verbose":
      case "i":
      case "include":
      case "f":
      case "fail":
      case "g":
      case "globoff":
      case "N":
      case "no-buffer":
      case "#":
      case "progress-bar":
      case "O":
      case "remote-name":
      case "http1.1":
      case "http2":
      case "http1.0":
      case "tcp-nodelay":
      case "ipv4":
      case "ipv6":
      case "4":
      case "6":
      case "path-as-is":
      case "location-trusted":
        break;
      default:
        r.warnings.push(opt.length === 1 ? `-${opt}` : `--${opt}`);
    }
  };

  for (let i = 0; i < words.length; i++) {
    const w = words[i];
    if (w === "--") {
      if (!url && words[i + 1]) url = words[i + 1];
      break;
    }
    if (w.startsWith("--")) {
      const [name, inline] = splitFirst(w.slice(2), "=");
      if (LONG_WITH_VALUE.has(name)) {
        const hasInline = w.includes("=");
        const value = hasInline ? inline : (words[++i] ?? "");
        apply(name, value);
      } else flag(name);
    } else if (w.startsWith("-") && w.length > 1) {
      for (let k = 1; k < w.length; k++) {
        const c = w[k];
        if (SHORT_WITH_VALUE.has(c)) {
          const rest = w.slice(k + 1);
          const value = rest !== "" ? rest : (words[++i] ?? "");
          apply(c, value);
          break;
        }
        flag(c);
      }
    } else if (!url) url = w;
    else r.warnings.push(w);
  }
  if (!url) throw new CurlParseError("no URL");
  if (!/^[a-z][a-z0-9+.-]*:\/\//i.test(url) && !url.startsWith("{{")) url = `http://${url}`;

  // Query string → rows (raw).
  let base = url;
  let hash = "";
  const h = base.indexOf("#");
  if (h >= 0) {
    hash = base.slice(h);
    base = base.slice(0, h);
  }
  const q = base.indexOf("?");
  let queryText = "";
  if (q >= 0) {
    queryText = base.slice(q + 1);
    base = base.slice(0, q);
  }
  r.url = base + hash;

  const body = r.body;
  if (parts.length) {
    body.kind = "multipart";
    body.parts = parts;
  } else if (dataFile && data.length === 1) {
    body.kind = "file";
    body.filePath = dataFile;
  } else if (data.length) {
    const text = data.join("&");
    if (get) queryText = queryText ? `${queryText}&${text}` : text;
    else {
      body.text = text;
      const ct = r.headers.find((x) => x.name.toLowerCase() === "content-type")?.value.toLowerCase() ?? "";
      if (!ct) r.headers.push({ name: "Content-Type", value: "application/x-www-form-urlencoded" });
      if ((!ct || ct.includes("x-www-form-urlencoded")) && /^[^=&]*=[^&]*(&[^=&]*=[^&]*)*$/.test(text)) {
        body.kind = "form";
        body.form = text.split("&").map((p) => {
          const [name, value] = splitFirst(p, "=");
          return { name: safeDecode(name), value: safeDecode(value) };
        });
      } else body.kind = "raw";
    }
  }
  if (queryText) {
    r.query = queryText.split("&").filter(Boolean).map((p) => {
      const [name, value] = splitFirst(p, "=");
      return { name, value };
    });
  }
  r.method = r.method || (head ? "HEAD" : body.kind !== "none" && !get ? "POST" : "GET");
  return r;
}

function safeDecode(s: string): string {
  try {
    return decodeURIComponent(s.replace(/\+/g, " "));
  } catch {
    return s;
  }
}

// ---- Copy as cURL ----

export function shellQuote(s: string): string {
  if (s !== "" && /^[A-Za-z0-9_@%+=:,./-]+$/.test(s)) return s;
  return `'${s.replace(/'/g, `'\\''`)}'`;
}

/** Build a multi-line curl command for a request as it would be sent. */
export function toCurl(req: Pick<HttpRequest, "method" | "url" | "headers" | "body" | "followRedirects" | "insecureTls" | "timeoutSec" | "proxy">): string {
  const lines: string[] = [`curl ${shellQuote(req.url)}`];
  const method = (req.method || "GET").toUpperCase();
  const b: HttpBody = req.body;
  const hasBody = b.kind !== "none" && b.kind !== "";
  if (method === "HEAD") lines.push("-I");
  else if (method !== "GET" || hasBody) {
    if (!(method === "POST" && hasBody)) lines.push(`-X ${shellQuote(method)}`);
  }
  for (const h of req.headers ?? []) if (h.name.trim()) lines.push(`-H ${shellQuote(`${h.name}: ${h.value}`)}`);
  switch (b.kind) {
    case "raw":
      lines.push(`--data-raw ${shellQuote(b.text)}`);
      break;
    case "form": {
      const text = (b.form ?? []).filter((f) => f.name).map((f) => `${encodeURIComponent(f.name)}=${encodeURIComponent(f.value)}`).join("&");
      lines.push(`--data-raw ${shellQuote(text)}`);
      break;
    }
    case "multipart":
      for (const p of b.parts ?? []) {
        if (!p.name) continue;
        if (p.filePath) {
          let spec = `${p.name}=@${p.filePath}`;
          if (p.contentType) spec += `;type=${p.contentType}`;
          if (p.fileName) spec += `;filename=${p.fileName}`;
          lines.push(`-F ${shellQuote(spec)}`);
        } else lines.push(`--form-string ${shellQuote(`${p.name}=${p.value}`)}`);
      }
      break;
    case "file":
      lines.push(`--data-binary ${shellQuote(`@${b.filePath}`)}`);
      break;
  }
  if (req.followRedirects) lines.push("-L");
  if (req.insecureTls) lines.push("-k");
  if (req.timeoutSec > 0) lines.push(`-m ${req.timeoutSec}`);
  if (req.proxy === "none") lines.push("--noproxy '*'");
  else if (req.proxy) lines.push(`-x ${shellQuote(req.proxy)}`);
  return lines.join(" \\\n  ");
}
