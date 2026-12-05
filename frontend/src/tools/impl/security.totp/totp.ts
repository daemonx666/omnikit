import * as OTPAuth from "otpauth";

export type Algorithm = "SHA1" | "SHA256" | "SHA512";
export const ALGORITHMS: Algorithm[] = ["SHA1", "SHA256", "SHA512"];

export interface Account {
  id: string;
  issuer: string;
  label: string;
  /** Normalized Base32 secret (upper case, no padding or spaces). */
  secret: string;
  digits: 6 | 8;
  period: number;
  algorithm: Algorithm;
}

export type TotpError =
  | "invalidUri"
  | "notTotp"
  | "noSecret"
  | "badSecret"
  | "badAlgorithm"
  | "badDigits"
  | "badPeriod"
  | "badLabel"
  | "noLabel";

export type Parsed = { ok: true; account: Omit<Account, "id"> } | { ok: false; error: TotpError };

/** Upper-case, remove spaces, dashes and "=" padding. */
export function normalizeSecret(s: string): string {
  return s.replace(/[\s-]/g, "").replace(/=+$/, "").toUpperCase();
}

/** A Base32 secret (RFC 4648 alphabet) of at least 8 characters whose length can encode whole bytes. */
export function isValidSecret(normalized: string): boolean {
  if (normalized.length < 8) return false;
  if (!/^[A-Z2-7]+$/.test(normalized)) return false;
  return ![1, 3, 6].includes(normalized.length % 8);
}

const intIn = (s: string, min: number, max: number) => (/^\d+$/.test(s) && Number(s) >= min && Number(s) <= max ? Number(s) : null);

/** Parse `otpauth://totp/Issuer:account?secret=...&issuer=...&algorithm=...&digits=...&period=...`. */
export function parseOtpauthUri(uri: string): Parsed {
  const m = /^otpauth:\/\/([a-z]+)\/([^?]*)(?:\?(.*))?$/i.exec(uri.trim());
  if (!m) return { ok: false, error: "invalidUri" };
  if (m[1].toLowerCase() !== "totp") return { ok: false, error: "notTotp" };
  let rawLabel: string;
  try {
    rawLabel = decodeURIComponent(m[2]);
  } catch {
    return { ok: false, error: "badLabel" };
  }
  const q = new URLSearchParams(m[3] ?? "");
  const secret = normalizeSecret(q.get("secret") ?? "");
  if (!secret) return { ok: false, error: "noSecret" };
  if (!isValidSecret(secret)) return { ok: false, error: "badSecret" };

  const alg = (q.get("algorithm") ?? "SHA1").toUpperCase().replace("-", "");
  if (!ALGORITHMS.includes(alg as Algorithm)) return { ok: false, error: "badAlgorithm" };
  const digitsRaw = q.get("digits");
  const digits = digitsRaw === null ? 6 : intIn(digitsRaw, 6, 8);
  if (digits !== 6 && digits !== 8) return { ok: false, error: "badDigits" };
  const periodRaw = q.get("period");
  const period = periodRaw === null ? 30 : intIn(periodRaw, 1, 3600);
  if (period === null || period < 1) return { ok: false, error: "badPeriod" };

  let issuer = (q.get("issuer") ?? "").trim();
  let label = rawLabel.trim();
  const colon = label.indexOf(":");
  if (issuer && label.startsWith(issuer + ":")) {
    label = label.slice(issuer.length + 1).trim();
  } else if (colon >= 0) {
    const prefix = label.slice(0, colon).trim();
    label = label.slice(colon + 1).trim();
    if (!issuer) issuer = prefix;
  }
  if (!label && !issuer) return { ok: false, error: "noLabel" };
  return { ok: true, account: { issuer, label, secret, digits, period, algorithm: alg as Algorithm } };
}

/** Build an otpauth URI (issuer in both the label prefix and the parameter, as Google Authenticator expects). */
export function toOtpauthUri(a: Omit<Account, "id">): string {
  const e = encodeURIComponent;
  const label = a.issuer ? `${e(a.issuer)}:${e(a.label)}` : e(a.label);
  const params = [`secret=${a.secret}`];
  if (a.issuer) params.push(`issuer=${e(a.issuer)}`);
  params.push(`algorithm=${a.algorithm}`, `digits=${a.digits}`, `period=${a.period}`);
  return `otpauth://totp/${label}?${params.join("&")}`;
}

export function generateCode(a: Pick<Account, "secret" | "algorithm" | "digits" | "period">, timestampMs: number): string {
  return OTPAuth.TOTP.generate({
    secret: OTPAuth.Secret.fromBase32(a.secret),
    algorithm: a.algorithm,
    digits: a.digits,
    period: a.period,
    timestamp: timestampMs,
  });
}

/** Seconds left in the current period (1..period). */
export function secondsRemaining(period: number, timestampMs: number): number {
  return period - (Math.floor(timestampMs / 1000) % period);
}

/** 6 digits as "123 456", 8 digits as "1234 5678". */
export function groupCode(code: string): string {
  const half = Math.ceil(code.length / 2);
  return code.length >= 6 ? `${code.slice(0, half)} ${code.slice(half)}` : code;
}

export function newId(): string {
  return crypto.randomUUID();
}

export interface Draft {
  issuer: string;
  label: string;
  secret: string;
  digits: 6 | 8;
  period: number;
  algorithm: Algorithm;
}

/** Validate manual input. */
export function fromDraft(d: Draft): Parsed {
  const secret = normalizeSecret(d.secret);
  if (!secret) return { ok: false, error: "noSecret" };
  if (!isValidSecret(secret)) return { ok: false, error: "badSecret" };
  const label = d.label.trim();
  const issuer = d.issuer.trim();
  if (!label && !issuer) return { ok: false, error: "noLabel" };
  return { ok: true, account: { issuer, label, secret, digits: d.digits, period: d.period, algorithm: d.algorithm } };
}

// ---- storage document ----
export function serializeAccounts(accounts: Account[]): string {
  return JSON.stringify({ version: 1, accounts });
}

export type Loaded = { ok: true; accounts: Account[]; dropped: number } | { ok: false };

/** Parse the stored document. Empty storage is an empty list; corrupt JSON is an error (never overwritten silently). */
export function parseAccounts(json: string): Loaded {
  if (!json.trim()) return { ok: true, accounts: [], dropped: 0 };
  let doc: unknown;
  try {
    doc = JSON.parse(json);
  } catch {
    return { ok: false };
  }
  const list = (doc as { accounts?: unknown })?.accounts;
  if (!Array.isArray(list)) return { ok: false };
  const accounts: Account[] = [];
  let dropped = 0;
  for (const raw of list) {
    const r = raw as Partial<Account> | null;
    const secret = normalizeSecret(String(r?.secret ?? ""));
    const digits = r?.digits === 8 ? 8 : r?.digits === 6 ? 6 : null;
    const period = Number(r?.period);
    if (
      !r ||
      !isValidSecret(secret) ||
      !digits ||
      !Number.isInteger(period) ||
      period < 1 ||
      period > 3600 ||
      !ALGORITHMS.includes(r.algorithm as Algorithm)
    ) {
      dropped++;
      continue;
    }
    accounts.push({
      id: typeof r.id === "string" && r.id ? r.id : newId(),
      issuer: String(r.issuer ?? ""),
      label: String(r.label ?? ""),
      secret,
      digits,
      period,
      algorithm: r.algorithm as Algorithm,
    });
  }
  return { ok: true, accounts, dropped };
}

export interface ImportResult {
  added: Account[];
  errors: { line: number; error: TotpError }[];
  duplicates: number;
}

/** Import one or more otpauth URIs (one per line); exact duplicates of existing accounts are skipped. */
export function importUris(text: string, existing: Account[]): ImportResult {
  const added: Account[] = [];
  const errors: ImportResult["errors"] = [];
  let duplicates = 0;
  text.split(/\r?\n/).forEach((raw, i) => {
    const line = raw.trim();
    if (!line) return;
    const r = parseOtpauthUri(line);
    if (!r.ok) return void errors.push({ line: i + 1, error: r.error });
    const same = (a: Omit<Account, "id">, b: Omit<Account, "id">) =>
      a.secret === b.secret && a.issuer === b.issuer && a.label === b.label && a.algorithm === b.algorithm && a.digits === b.digits && a.period === b.period;
    if ([...existing, ...added].some((x) => same(x, r.account))) return void duplicates++;
    added.push({ id: newId(), ...r.account });
  });
  return { added, errors, duplicates };
}

export function exportText(accounts: Account[]): string {
  return accounts.map((a) => toOtpauthUri(a)).join("\n") + "\n";
}
