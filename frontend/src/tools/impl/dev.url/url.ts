export type Mode = "component" | "uri" | "form";

export interface CodecResult {
  ok: boolean;
  output: string;
  /** decoding: number of malformed % sequences that were left as written */
  malformed: number;
  /** encoding failed (lone surrogate) */
  error?: "surrogate";
}

const hex = (c: string) => "%" + c.charCodeAt(0).toString(16).toUpperCase().padStart(2, "0");

export function encode(text: string, mode: Mode): CodecResult {
  try {
    switch (mode) {
      case "component":
        return { ok: true, output: encodeURIComponent(text), malformed: 0 };
      case "uri":
        return { ok: true, output: encodeURI(text), malformed: 0 };
      case "form":
        return {
          ok: true,
          output: encodeURIComponent(text)
            .replace(/%20/g, "+")
            .replace(/[!'()~]/g, hex),
          malformed: 0,
        };
    }
  } catch {
    return { ok: false, output: "", malformed: 0, error: "surrogate" };
  }
}

/** Decode every valid run of %XX, leave malformed ones (bad hex, broken UTF-8) exactly as written. */
export function decode(text: string, mode: Mode): CodecResult {
  let malformed = 0;
  if (mode === "form") text = text.replace(/\+/g, " ");
  const fn = mode === "uri" ? decodeURI : decodeURIComponent;
  const out = text.replace(/(?:%[0-9A-Fa-f]{2})+/g, (run) => {
    try {
      return fn(run);
    } catch {
      return decodeRunLeniently(run, fn, () => malformed++);
    }
  });
  // "%" not followed by two hex digits
  const stray = text.match(/%(?![0-9A-Fa-f]{2})/g);
  malformed += stray ? stray.length : 0;
  return { ok: true, output: out, malformed };
}

/** A run with broken UTF-8: decode the valid sequences and keep the broken bytes as %XX. */
function decodeRunLeniently(run: string, fn: (s: string) => string, onBad: () => void): string {
  const bytes = run.match(/%[0-9A-Fa-f]{2}/g)!;
  let out = "";
  let i = 0;
  while (i < bytes.length) {
    let done = false;
    // try the longest valid UTF-8 sequence (4..1 bytes) starting here
    for (let len = Math.min(4, bytes.length - i); len >= 1 && !done; len--) {
      const chunk = bytes.slice(i, i + len).join("");
      try {
        out += fn(chunk);
        i += len;
        done = true;
      } catch {
        /* try shorter */
      }
    }
    if (!done) {
      out += bytes[i];
      onBad();
      i++;
    }
  }
  return out;
}

export interface Param {
  key: string;
  value: string;
}

export interface Parsed {
  href: string;
  protocol: string;
  username: string;
  password: string;
  host: string;
  hostname: string;
  port: string;
  origin: string;
  path: string;
  pathDecoded: string;
  search: string;
  hash: string;
  hashDecoded: string;
  params: Param[];
}

export function parseQuery(search: string): Param[] {
  const q = search.replace(/^\?/, "");
  if (!q) return [];
  return q.split("&").filter((p) => p !== "").map((part) => {
    const eq = part.indexOf("=");
    const k = eq === -1 ? part : part.slice(0, eq);
    const v = eq === -1 ? "" : part.slice(eq + 1);
    return { key: decode(k, "form").output, value: decode(v, "form").output };
  });
}

export type ParseResult = { ok: true; value: Parsed } | { ok: false };

export function parseUrl(input: string): ParseResult {
  const text = input.trim();
  if (!text) return { ok: false };
  let u: URL;
  try {
    u = new URL(text);
  } catch {
    // allow "example.com/path?x=1" and "//example.com/x"
    try {
      u = new URL(text.startsWith("//") ? "https:" + text : "https://" + text);
    } catch {
      return { ok: false };
    }
    if (/^[a-z][a-z0-9+.-]*:/i.test(text)) return { ok: false };
  }
  return {
    ok: true,
    value: {
      href: u.href,
      protocol: u.protocol,
      username: decode(u.username, "component").output,
      password: decode(u.password, "component").output,
      host: u.host,
      hostname: u.hostname,
      port: u.port,
      origin: u.origin === "null" ? "" : u.origin,
      path: u.pathname,
      pathDecoded: decode(u.pathname, "component").output,
      search: u.search,
      hash: u.hash,
      hashDecoded: decode(u.hash, "component").output,
      params: parseQuery(u.search),
    },
  };
}
