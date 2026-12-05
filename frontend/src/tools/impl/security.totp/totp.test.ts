import * as OTPAuth from "otpauth";
import { describe, expect, it } from "vitest";
import {
  type Account,
  exportText,
  fromDraft,
  generateCode,
  groupCode,
  importUris,
  isValidSecret,
  normalizeSecret,
  parseAccounts,
  parseOtpauthUri,
  secondsRemaining,
  serializeAccounts,
  toOtpauthUri,
} from "./totp";

const b32 = (ascii: string) => OTPAuth.Secret.fromLatin1(ascii).base32;
const SHA1 = b32("12345678901234567890");
const SHA256 = b32("12345678901234567890123456789012");
const SHA512 = b32("1234567890123456789012345678901234567890123456789012345678901234");

describe("RFC 6238 test vectors (8 digits)", () => {
  const times = [59, 1111111109, 1111111111, 1234567890, 2000000000, 20000000000];
  const expected = {
    SHA1: ["94287082", "07081804", "14050471", "89005924", "69279037", "65353130"],
    SHA256: ["46119246", "68084774", "67062674", "91819424", "90698825", "77737706"],
    SHA512: ["90693936", "25091201", "99943326", "93441116", "38618901", "47863826"],
  } as const;
  const secrets = { SHA1, SHA256, SHA512 };
  for (const alg of ["SHA1", "SHA256", "SHA512"] as const) {
    it(alg, () => {
      times.forEach((t, i) => {
        expect(generateCode({ secret: secrets[alg], algorithm: alg, digits: 8, period: 30 }, t * 1000), `${alg}@${t}`).toBe(expected[alg][i]);
      });
    });
  }
  it("6 digits are the last 6 of the 8-digit value", () => {
    expect(generateCode({ secret: SHA1, algorithm: "SHA1", digits: 6, period: 30 }, 59_000)).toBe("287082");
  });
  it("keeps leading zeros", () => {
    expect(generateCode({ secret: SHA1, algorithm: "SHA1", digits: 8, period: 30 }, 1111111109_000)).toBe("07081804");
  });
  it("supports a 60 second period", () => {
    const a = generateCode({ secret: SHA1, algorithm: "SHA1", digits: 6, period: 60 }, 0);
    expect(generateCode({ secret: SHA1, algorithm: "SHA1", digits: 6, period: 60 }, 59_999)).toBe(a);
    expect(generateCode({ secret: SHA1, algorithm: "SHA1", digits: 6, period: 60 }, 60_000)).not.toBe(a);
  });
});

describe("helpers", () => {
  it("computes remaining time and groups codes", () => {
    expect(secondsRemaining(30, 0)).toBe(30);
    expect(secondsRemaining(30, 29_999)).toBe(1);
    expect(secondsRemaining(30, 30_000)).toBe(30);
    expect(secondsRemaining(60, 61_000)).toBe(59);
    expect(groupCode("123456")).toBe("123 456");
    expect(groupCode("12345678")).toBe("1234 5678");
  });
  it("normalizes and validates Base32", () => {
    expect(normalizeSecret("jbsw y3dp-ehpk 3pxp==")).toBe("JBSWY3DPEHPK3PXP");
    expect(isValidSecret("JBSWY3DPEHPK3PXP")).toBe(true);
    expect(isValidSecret("JBSWY3DP")).toBe(true);
    expect(isValidSecret("JBSWY3D")).toBe(false); // too short
    expect(isValidSecret("JBSWY3DP1")).toBe(false); // 1 is not Base32
    expect(isValidSecret("JBSWY3DPE")).toBe(false); // 9 chars cannot encode whole bytes
    expect(isValidSecret("jbswy3dp")).toBe(false); // must be normalized first
    expect(isValidSecret("")).toBe(false);
  });
});

describe("parseOtpauthUri", () => {
  it("parses a full URI", () => {
    const r = parseOtpauthUri("otpauth://totp/ACME%20Co:john@example.com?secret=JBSWY3DPEHPK3PXP&issuer=ACME%20Co&algorithm=SHA256&digits=8&period=60");
    expect(r).toEqual({
      ok: true,
      account: { issuer: "ACME Co", label: "john@example.com", secret: "JBSWY3DPEHPK3PXP", digits: 8, period: 60, algorithm: "SHA256" },
    });
  });
  it("uses defaults for missing optional params", () => {
    const r = parseOtpauthUri("otpauth://totp/alice?secret=jbswy3dpehpk3pxp");
    expect(r).toEqual({
      ok: true,
      account: { issuer: "", label: "alice", secret: "JBSWY3DPEHPK3PXP", digits: 6, period: 30, algorithm: "SHA1" },
    });
  });
  it("takes the issuer from the label prefix when the parameter is missing", () => {
    const r = parseOtpauthUri("otpauth://totp/GitHub:octocat?secret=JBSWY3DPEHPK3PXP");
    expect(r.ok && r.account.issuer).toBe("GitHub");
    expect(r.ok && r.account.label).toBe("octocat");
  });
  it("handles URL-encoded colon, spaces, Unicode and plus signs", () => {
    const r = parseOtpauthUri("otpauth://totp/%E5%85%AC%E5%8F%B8%3A%20%E5%BC%A0%E4%B8%89?secret=JBSWY3DPEHPK3PXP&issuer=%E5%85%AC%E5%8F%B8");
    expect(r.ok && r.account.issuer).toBe("公司");
    expect(r.ok && r.account.label).toBe("张三");
    const s = parseOtpauthUri("otpauth://totp/Example:user%2Btag@x.org?secret=JBSWY3DPEHPK3PXP&issuer=Example");
    expect(s.ok && s.account.label).toBe("user+tag@x.org");
  });
  it("prefers the issuer parameter over the label prefix", () => {
    const r = parseOtpauthUri("otpauth://totp/Old:me?secret=JBSWY3DPEHPK3PXP&issuer=New");
    expect(r.ok && r.account.issuer).toBe("New");
    expect(r.ok && r.account.label).toBe("me");
  });
  it("reports errors", () => {
    expect(parseOtpauthUri("hello")).toEqual({ ok: false, error: "invalidUri" });
    expect(parseOtpauthUri("otpauth://hotp/x?secret=JBSWY3DPEHPK3PXP&counter=1")).toEqual({ ok: false, error: "notTotp" });
    expect(parseOtpauthUri("otpauth://totp/x")).toEqual({ ok: false, error: "noSecret" });
    expect(parseOtpauthUri("otpauth://totp/x?secret=NOT_BASE32!")).toEqual({ ok: false, error: "badSecret" });
    expect(parseOtpauthUri("otpauth://totp/x?secret=JBSWY3DPEHPK3PXP&algorithm=MD5")).toEqual({ ok: false, error: "badAlgorithm" });
    expect(parseOtpauthUri("otpauth://totp/x?secret=JBSWY3DPEHPK3PXP&digits=7")).toEqual({ ok: false, error: "badDigits" });
    expect(parseOtpauthUri("otpauth://totp/x?secret=JBSWY3DPEHPK3PXP&period=0")).toEqual({ ok: false, error: "badPeriod" });
    expect(parseOtpauthUri("otpauth://totp/%E0%A4%A?secret=JBSWY3DPEHPK3PXP")).toEqual({ ok: false, error: "badLabel" });
    expect(parseOtpauthUri("otpauth://totp/?secret=JBSWY3DPEHPK3PXP")).toEqual({ ok: false, error: "noLabel" });
  });
  it("round-trips through toOtpauthUri, including special characters", () => {
    const acc = { issuer: "A&B: Co", label: "me+x@y.org 张", secret: "JBSWY3DPEHPK3PXP", digits: 8 as const, period: 60, algorithm: "SHA512" as const };
    const r = parseOtpauthUri(toOtpauthUri(acc));
    expect(r).toEqual({ ok: true, account: acc });
    const noIssuer = { ...acc, issuer: "" };
    expect(parseOtpauthUri(toOtpauthUri(noIssuer))).toEqual({ ok: true, account: noIssuer });
  });
});

describe("manual draft", () => {
  it("validates and normalizes", () => {
    const base = { issuer: " GitHub ", label: " me ", secret: "jbsw y3dp ehpk 3pxp", digits: 6 as const, period: 30, algorithm: "SHA1" as const };
    expect(fromDraft(base)).toEqual({ ok: true, account: { ...base, issuer: "GitHub", label: "me", secret: "JBSWY3DPEHPK3PXP" } });
    expect(fromDraft({ ...base, secret: "" })).toEqual({ ok: false, error: "noSecret" });
    expect(fromDraft({ ...base, secret: "1234" })).toEqual({ ok: false, error: "badSecret" });
    expect(fromDraft({ ...base, issuer: "", label: " " })).toEqual({ ok: false, error: "noLabel" });
  });
});

describe("storage document", () => {
  const acc: Account = { id: "1", issuer: "X", label: "y", secret: "JBSWY3DPEHPK3PXP", digits: 6, period: 30, algorithm: "SHA1" };
  it("round-trips", () => {
    const r = parseAccounts(serializeAccounts([acc]));
    expect(r).toEqual({ ok: true, accounts: [acc], dropped: 0 });
  });
  it("treats empty storage as no accounts and corrupt storage as an error", () => {
    expect(parseAccounts("")).toEqual({ ok: true, accounts: [], dropped: 0 });
    expect(parseAccounts("{not json")).toEqual({ ok: false });
    expect(parseAccounts('{"foo":1}')).toEqual({ ok: false });
  });
  it("drops invalid entries and counts them", () => {
    const json = JSON.stringify({ version: 1, accounts: [acc, { ...acc, secret: "!!" }, null, { ...acc, digits: 7 }, { ...acc, algorithm: "MD5" }] });
    const r = parseAccounts(json);
    expect(r.ok && r.accounts).toHaveLength(1);
    expect(r.ok && r.dropped).toBe(4);
  });
});

describe("import and export", () => {
  const u1 = "otpauth://totp/A:one?secret=JBSWY3DPEHPK3PXP&issuer=A";
  const u2 = "otpauth://totp/B:two?secret=GEZDGNBVGY3TQOJQ&issuer=B&digits=8";
  it("imports several lines, reports errors and skips duplicates", () => {
    const r = importUris(`${u1}\n\n${u2}\nbogus\n${u1}\n`, []);
    expect(r.added.map((a) => a.label)).toEqual(["one", "two"]);
    expect(r.errors).toEqual([{ line: 4, error: "invalidUri" }]);
    expect(r.duplicates).toBe(1);
    expect(importUris(u1, r.added).duplicates).toBe(1);
  });
  it("exports one URI per line that re-imports identically", () => {
    const { added } = importUris(`${u1}\n${u2}`, []);
    const text = exportText(added);
    expect(text.trim().split("\n")).toHaveLength(2);
    const again = importUris(text, []);
    expect(again.added.map(({ id, ...rest }) => rest)).toEqual(added.map(({ id, ...rest }) => rest));
  });
});
