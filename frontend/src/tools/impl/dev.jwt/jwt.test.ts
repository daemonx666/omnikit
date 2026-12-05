import { describe, expect, it } from "vitest";
import {
  bytesToB64url,
  cleanToken,
  decodeJwt,
  isSymmetric,
  timeClaims,
  timeState,
  verifyJwt,
} from "./jwt";

const enc = (o: unknown) => bytesToB64url(new TextEncoder().encode(JSON.stringify(o)));
const HS256_TOKEN =
  "eyJhbGciOiJIUzI1NiIsInR5cCI6IkpXVCJ9.eyJzdWIiOiIxMjM0NTY3ODkwIiwibmFtZSI6IkpvaG4gRG9lIiwiaWF0IjoxNTE2MjM5MDIyfQ.SflKxwRJSMeKKF2QT4fwpMeJf36POk6yJV_adQssw5c";

const ok = (t: string) => {
  const r = decodeJwt(t);
  if (!r.ok) throw new Error(JSON.stringify(r.error));
  return r.value;
};

describe("decode", () => {
  it("decodes the classic HS256 sample", () => {
    const d = ok(HS256_TOKEN);
    expect(d.alg).toBe("HS256");
    expect(d.header).toEqual({ alg: "HS256", typ: "JWT" });
    expect(d.payload).toEqual({ sub: "1234567890", name: "John Doe", iat: 1516239022 });
    expect(d.payloadText).toContain('\n  "name": "John Doe"');
  });
  it("handles Unicode payloads", () => {
    const t = `${enc({ alg: "none" })}.${enc({ name: "张三😀" })}.`;
    expect(ok(t).payload).toEqual({ name: "张三😀" });
  });
  it("cleans Bearer prefixes and whitespace", () => {
    expect(cleanToken(`  Bearer ${HS256_TOKEN.slice(0, 20)}\n${HS256_TOKEN.slice(20)} `)).toBe(HS256_TOKEN);
    expect(decodeJwt(`Authorization: Bearer ${HS256_TOKEN}`).ok).toBe(true);
    expect(decodeJwt(`"${HS256_TOKEN}"`).ok).toBe(true);
  });
  it("reports structural errors", () => {
    expect(decodeJwt("abc")).toEqual({ ok: false, error: { key: "parts" } });
    expect(decodeJwt("a.b.c")).toMatchObject({ ok: false, error: { key: "base64" } });
    expect(decodeJwt(`${bytesToB64url(new TextEncoder().encode("nope"))}.e30.x`)).toMatchObject({ ok: false, error: { key: "header" } });
    expect(decodeJwt(`e30.${bytesToB64url(new Uint8Array([0xff]))}.x`)).toMatchObject({ ok: false, error: { key: "payload" } });
    expect(decodeJwt("")).toMatchObject({ ok: false });
  });
});

describe("time claims", () => {
  const now = Date.UTC(2024, 0, 1) ;
  it("lists numeric claims as dates", () => {
    const c = timeClaims({ iat: 1516239022, exp: 1516242622, nbf: "x" });
    expect(c.map((x) => x.name)).toEqual(["iat", "exp"]);
    expect(c[0].date.toISOString()).toBe("2018-01-18T01:30:22.000Z");
  });
  it("decides expired / not yet valid / valid", () => {
    expect(timeState({ exp: now / 1000 - 1 }, now)).toBe("expired");
    expect(timeState({ exp: now / 1000 }, now)).toBe("expired");
    expect(timeState({ nbf: now / 1000 + 60 }, now)).toBe("notYet");
    expect(timeState({ nbf: now / 1000 - 60, exp: now / 1000 + 60 }, now)).toBe("valid");
    expect(timeState({}, now)).toBe("valid");
    expect(timeState(null, now)).toBe("valid");
  });
});

describe("verify", () => {
  it("verifies the HS256 sample", async () => {
    const d = ok(HS256_TOKEN);
    expect(await verifyJwt(d, "your-256-bit-secret")).toEqual({ state: "valid" });
    expect(await verifyJwt(d, "wrong")).toEqual({ state: "invalid" });
    expect(await verifyJwt(d, "")).toMatchObject({ state: "error", key: "noKey" });
  });
  it("supports Base64 secrets", async () => {
    const d = ok(HS256_TOKEN);
    const b64 = btoa("your-256-bit-secret");
    expect(await verifyJwt(d, b64, { secretIsBase64: true })).toEqual({ state: "valid" });
    expect(await verifyJwt(d, "!!", { secretIsBase64: true })).toMatchObject({ state: "error", key: "badKey" });
  });
  it("detects a tampered payload", async () => {
    const parts = HS256_TOKEN.split(".");
    const d = ok(`${parts[0]}.${enc({ sub: "evil" })}.${parts[2]}`);
    expect(await verifyJwt(d, "your-256-bit-secret")).toEqual({ state: "invalid" });
  });
  it("handles HS384 and HS512", async () => {
    for (const [alg, hash] of [["HS384", "SHA-384"], ["HS512", "SHA-512"]] as const) {
      const signingInput = `${enc({ alg })}.${enc({ a: 1 })}`;
      const k = await crypto.subtle.importKey("raw", new TextEncoder().encode("k"), { name: "HMAC", hash }, false, ["sign"]);
      const sig = bytesToB64url(new Uint8Array(await crypto.subtle.sign("HMAC", k, new TextEncoder().encode(signingInput))));
      expect(await verifyJwt({ alg, signingInput, signature: sig }, "k")).toEqual({ state: "valid" });
    }
  });
  const toPem = (der: ArrayBuffer) =>
    `-----BEGIN PUBLIC KEY-----\n${btoa(String.fromCharCode(...new Uint8Array(der))).replace(/(.{64})/g, "$1\n")}\n-----END PUBLIC KEY-----`;

  for (const [alg, hash] of [["RS256", "SHA-256"], ["RS384", "SHA-384"], ["RS512", "SHA-512"]] as const) {
    it(`verifies ${alg} with a PEM public key`, async () => {
      const kp = await crypto.subtle.generateKey({ name: "RSASSA-PKCS1-v1_5", modulusLength: 2048, publicExponent: new Uint8Array([1, 0, 1]), hash }, true, ["sign", "verify"]);
      const signingInput = `${enc({ alg })}.${enc({ sub: "x" })}`;
      const sig = bytesToB64url(new Uint8Array(await crypto.subtle.sign("RSASSA-PKCS1-v1_5", kp.privateKey, new TextEncoder().encode(signingInput))));
      const pem = toPem(await crypto.subtle.exportKey("spki", kp.publicKey));
      expect(await verifyJwt({ alg, signingInput, signature: sig }, pem)).toEqual({ state: "valid" });
      expect(await verifyJwt({ alg, signingInput: signingInput + "x", signature: sig }, pem)).toEqual({ state: "invalid" });
    }, 30000);
  }
  for (const [alg, curve, hash] of [["ES256", "P-256", "SHA-256"], ["ES384", "P-384", "SHA-384"]] as const) {
    it(`verifies ${alg} with a PEM public key and a JWK`, async () => {
      const kp = await crypto.subtle.generateKey({ name: "ECDSA", namedCurve: curve }, true, ["sign", "verify"]);
      const signingInput = `${enc({ alg })}.${enc({ sub: "x" })}`;
      const sig = bytesToB64url(new Uint8Array(await crypto.subtle.sign({ name: "ECDSA", hash }, kp.privateKey, new TextEncoder().encode(signingInput))));
      const pem = toPem(await crypto.subtle.exportKey("spki", kp.publicKey));
      expect(await verifyJwt({ alg, signingInput, signature: sig }, pem)).toEqual({ state: "valid" });
      const jwk = JSON.stringify(await crypto.subtle.exportKey("jwk", kp.publicKey));
      expect(await verifyJwt({ alg, signingInput, signature: sig }, jwk)).toEqual({ state: "valid" });
      expect(await verifyJwt({ alg, signingInput: signingInput + "x", signature: sig }, pem)).toEqual({ state: "invalid" });
    });
  }
  it("verifies PS256", async () => {
    const kp = await crypto.subtle.generateKey({ name: "RSA-PSS", modulusLength: 2048, publicExponent: new Uint8Array([1, 0, 1]), hash: "SHA-256" }, true, ["sign", "verify"]);
    const signingInput = `${enc({ alg: "PS256" })}.${enc({})}`;
    const sig = bytesToB64url(new Uint8Array(await crypto.subtle.sign({ name: "RSA-PSS", saltLength: 32 }, kp.privateKey, new TextEncoder().encode(signingInput))));
    const pem = toPem(await crypto.subtle.exportKey("spki", kp.publicKey));
    expect(await verifyJwt({ alg: "PS256", signingInput, signature: sig }, pem)).toEqual({ state: "valid" });
  }, 30000);
  it("gives readable errors for bad keys, algs and signatures", async () => {
    const base = { alg: "RS256", signingInput: "a.b", signature: "AAAA" };
    expect(await verifyJwt(base, "not a pem")).toMatchObject({ state: "error", key: "badPem" });
    expect(await verifyJwt(base, "-----BEGIN PUBLIC KEY-----\nAAAA\n-----END PUBLIC KEY-----")).toMatchObject({ state: "error", key: "badKey" });
    expect(await verifyJwt(base, "{bad json")).toMatchObject({ state: "error", key: "badKey" });
    expect(await verifyJwt({ ...base, alg: "XX9" }, "k")).toMatchObject({ state: "error", key: "unsupported" });
    expect(await verifyJwt({ ...base, signature: "!!" }, "k")).toMatchObject({ state: "error", key: "badSignature" });
    expect(await verifyJwt({ ...base, alg: "none" }, "")).toEqual({ state: "none" });
    expect(isSymmetric("HS256")).toBe(true);
    expect(isSymmetric("RS256")).toBe(false);
  });
});
