export function httpsURL(raw: string): string | null {
  try {
    const u = new URL(raw);
    return u.protocol === "https:" && !u.username && !u.password ? u.href : null;
  } catch {
    return null;
  }
}
export function wikiTitles(body: string): string[] {
  return Array.from(body.matchAll(/\[\[([^\]\n]+)\]\]/g), (m) => m[1].trim()).filter(Boolean);
}
