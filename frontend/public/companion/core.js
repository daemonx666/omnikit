const allowed = new Set(["task", "event", "note", "inbox", "habit", "focus", "notice", "log"]);
const encoder = new TextEncoder();
const decoder = new TextDecoder("utf-8", { fatal: true });
const maxBytes = 10 * 1024 * 1024;
const b64 = (bytes) => {
  let s = "";
  for (const b of bytes) s += String.fromCharCode(b);
  return btoa(s);
};
const unb64 = (s, max) => {
  if (typeof s !== "string" || s.length > max * 2) throw Error("Invalid encoded field");
  const raw = atob(s);
  if (raw.length > max) throw Error("Encoded field too large");
  return Uint8Array.from(raw, (c) => c.charCodeAt(0));
};
function validate(entries) {
  if (!Array.isArray(entries) || entries.length > 10000) throw Error("Invalid record list");
  const out = [];
  const seen = new Set();
  for (const e of entries) {
    if (
      !e ||
      typeof e !== "object" ||
      typeof e.id !== "string" ||
      !/^[A-Za-z0-9_-]{1,96}$/.test(e.id) ||
      !allowed.has(e.kind) ||
      seen.has(e.id)
    )
      throw Error("Invalid, duplicate or unsupported record");
    if (
      typeof e.title !== "string" ||
      e.title.length > 10000 ||
      typeof e.body !== "string" ||
      e.body.length > 1000000 ||
      !e.data ||
      typeof e.data !== "object" ||
      Array.isArray(e.data)
    )
      throw Error("Invalid record content");
    if (
      !["createdAt", "updatedAt", "dueAt", "nextAt"].every((k) => Number.isSafeInteger(e[k]) && e[k] >= 0) ||
      typeof e.done !== "boolean" ||
      typeof e.archived !== "boolean"
    )
      throw Error("Invalid record fields");
    if (encoder.encode(JSON.stringify(e.data)).length > 100000) throw Error("Record data too large");
    seen.add(e.id);
    out.push({
      id: e.id,
      kind: e.kind,
      title: e.title,
      body: e.body,
      data: e.data,
      createdAt: e.createdAt,
      updatedAt: e.updatedAt,
      dueAt: e.dueAt,
      nextAt: e.nextAt,
      done: e.done,
      archived: e.archived,
    });
  }
  return out;
}
function exportable(entries) {
  return validate(entries.filter((e) => allowed.has(e.kind)));
}
async function key(pass, salt, usage) {
  if (typeof pass !== "string" || Array.from(pass).length < 8) throw Error("Password must be at least 8 characters");
  const material = await crypto.subtle.importKey("raw", encoder.encode(pass), "PBKDF2", false, ["deriveKey"]);
  return crypto.subtle.deriveKey(
    { name: "PBKDF2", hash: "SHA-256", salt, iterations: 310000 },
    material,
    { name: "AES-GCM", length: 256 },
    false,
    [usage],
  );
}
async function encrypt(entries, pass) {
  const data = encoder.encode(JSON.stringify({ entries: exportable(entries) }));
  if (data.length > maxBytes) throw Error("Snapshot too large");
  const salt = crypto.getRandomValues(new Uint8Array(16)),
    iv = crypto.getRandomValues(new Uint8Array(12));
  const k = await key(pass, salt, "encrypt");
  const cipher = await crypto.subtle.encrypt(
    { name: "AES-GCM", iv, additionalData: encoder.encode("omnikit-snapshot-v1") },
    k,
    data,
  );
  return JSON.stringify({
    format: "omnikit-snapshot",
    version: 1,
    kdf: "PBKDF2-SHA256",
    iterations: 310000,
    cipher: "AES-256-GCM",
    salt: b64(salt),
    iv: b64(iv),
    data: b64(new Uint8Array(cipher)),
  });
}
async function decrypt(raw, pass) {
  if (typeof raw !== "string" || raw.length > maxBytes * 2) throw Error("Snapshot too large");
  const o = JSON.parse(raw);
  if (
    o.format !== "omnikit-snapshot" ||
    o.version !== 1 ||
    o.kdf !== "PBKDF2-SHA256" ||
    o.iterations !== 310000 ||
    o.cipher !== "AES-256-GCM"
  )
    throw Error("Unsupported snapshot format");
  const salt = unb64(o.salt, 16),
    iv = unb64(o.iv, 12),
    cipher = unb64(o.data, maxBytes + 16);
  if (salt.length !== 16 || iv.length !== 12) throw Error("Invalid encryption parameters");
  const k = await key(pass, salt, "decrypt");
  const plain = await crypto.subtle.decrypt(
    { name: "AES-GCM", iv, additionalData: encoder.encode("omnikit-snapshot-v1") },
    k,
    cipher,
  );
  return validate(JSON.parse(decoder.decode(plain)).entries);
}
function canonical(value) {
  if (Array.isArray(value)) return value.map(canonical);
  if (value && typeof value === "object")
    return Object.fromEntries(
      Object.keys(value)
        .sort()
        .map((k) => [k, canonical(value[k])]),
    );
  return value;
}
function compare(local, incoming) {
  const byId = new Map(local.map((e) => [e.id, e]));
  const conflicts = [];
  const accepted = [];
  for (const e of incoming) {
    const old = byId.get(e.id);
    if (old && old.updatedAt === e.updatedAt && JSON.stringify(canonical(old)) !== JSON.stringify(canonical(e)))
      conflicts.push(e.id);
    else if (!old || e.updatedAt > old.updatedAt) accepted.push(e);
  }
  return { accepted, conflicts };
}
export { encrypt, decrypt, compare, exportable, validate };
