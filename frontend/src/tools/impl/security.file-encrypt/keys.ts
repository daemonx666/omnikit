// Light checks on age keys so the UI can say what is wrong before Go does the real parsing.

/** age X25519 public keys are bech32 "age1" + 58 chars. */
const RECIPIENT = /^age1[02-9ac-hj-np-z]{58}$/;
/** Secret keys are bech32 "AGE-SECRET-KEY-1" + 58 chars (upper case). */
const IDENTITY = /^AGE-SECRET-KEY-1[02-9AC-HJ-NP-Z]{58}$/;

/** Split a pasted list (spaces, commas, newlines; "#" comment lines are ignored). */
export function splitKeys(text: string): string[] {
  return text
    .split(/\r?\n/)
    .filter((l) => !l.trim().startsWith("#"))
    .join(" ")
    .split(/[\s,]+/)
    .filter(Boolean);
}

export function validRecipients(text: string): { keys: string[]; bad: string[] } {
  const all = splitKeys(text);
  return { keys: all.filter((k) => RECIPIENT.test(k)), bad: all.filter((k) => !RECIPIENT.test(k)) };
}

export function validIdentity(text: string): boolean {
  const all = splitKeys(text);
  return all.length > 0 && all.every((k) => IDENTITY.test(k));
}

/** Content of a downloadable key file, in the format `age-keygen` writes. */
export function keyFileText(pub: string, secret: string, created = new Date()): string {
  return `# created: ${created.toISOString()}\n# public key: ${pub}\n${secret}\n`;
}

/** Pull the secret key out of a key file the user opened (a line starting with AGE-SECRET-KEY-1). */
export function identityFromFile(text: string): string {
  return text.split(/\r?\n/).map((l) => l.trim()).find((l) => l.startsWith("AGE-SECRET-KEY-1")) ?? "";
}
