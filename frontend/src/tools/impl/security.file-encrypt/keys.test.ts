import { describe, expect, it } from "vitest";
import { identityFromFile, keyFileText, splitKeys, validIdentity, validRecipients } from "./keys";

// Valid-format sample keys (the age README's test vectors are not needed: only the bech32 shape is checked).
const PUB = "age1" + "q".repeat(58);
const SEC = "AGE-SECRET-KEY-1" + "Q".repeat(58);

describe("age keys", () => {
  it("splits pasted lists and drops comments", () => {
    expect(splitKeys(`# my keys\n${PUB}, ${PUB}\n\n  x  `)).toEqual([PUB, PUB, "x"]);
    expect(splitKeys("")).toEqual([]);
  });
  it("separates good and bad recipients", () => {
    expect(validRecipients(`${PUB}\nage1short\nssh-ed25519 AAAA`)).toEqual({ keys: [PUB], bad: ["age1short", "ssh-ed25519", "AAAA"] });
    expect(validRecipients(PUB.toUpperCase()).keys).toEqual([]);
  });
  it("checks identities", () => {
    expect(validIdentity(SEC)).toBe(true);
    expect(validIdentity(`# created\n# public key: ${PUB}\n${SEC}\n`)).toBe(true);
    expect(validIdentity("AGE-SECRET-KEY-1SHORT")).toBe(false);
    expect(validIdentity("")).toBe(false);
    expect(validIdentity(PUB)).toBe(false);
  });
  it("writes and reads key files like age-keygen", () => {
    const text = keyFileText(PUB, SEC, new Date("2026-01-02T03:04:05Z"));
    expect(text).toBe(`# created: 2026-01-02T03:04:05.000Z\n# public key: ${PUB}\n${SEC}\n`);
    expect(identityFromFile(text)).toBe(SEC);
    expect(identityFromFile("nothing here")).toBe("");
  });
});
