// Small pure helpers for the OCR page (tested in logic.test.ts).

export interface OcrLineLike {
  text: string;
  confidence: number;
}
export interface OcrResultLike {
  lines: OcrLineLike[] | null;
  text: string;
  paragraphs: string;
}

export type JoinMode = "lines" | "paragraphs";

/** The text to show or copy for a result. */
export function textOf(r: OcrResultLike | null | undefined, join: JoinMode): string {
  if (!r) return "";
  return join === "paragraphs" ? r.paragraphs : r.text;
}

/** Mean confidence in percent (0..100), or null when the engine reports none. */
export function avgConfidence(r: OcrResultLike | null | undefined): number | null {
  const ls = (r?.lines ?? []).filter((l) => l.confidence > 0);
  if (!ls.length) return null;
  return Math.round((ls.reduce((s, l) => s + l.confidence, 0) / ls.length) * 100);
}

/** Several results in one text: with more than one file each block gets its file name as a heading. */
export function combineTexts(parts: { name: string; text: string }[]): string {
  const nonEmpty = parts.filter((p) => p.text.trim() !== "");
  if (nonEmpty.length <= 1) return nonEmpty[0]?.text ?? "";
  return nonEmpty.map((p) => `# ${p.name}\n${p.text}`).join("\n\n");
}

const PREFERRED = ["zh-Hans", "zh-Hant", "en-US", "ja-JP", "ko-KR", "en-GB", "zh-CN", "zh-TW", "en"];

/** Put the common languages first, the rest alphabetically. */
export function sortLanguages(tags: string[]): string[] {
  const rank = (t: string) => {
    const i = PREFERRED.indexOf(t);
    return i < 0 ? PREFERRED.length : i;
  };
  return [...tags].sort((a, b) => rank(a) - rank(b) || a.localeCompare(b));
}

/** "zh-Hans" → "中文（简体）" in the UI language; falls back to the tag. */
export function languageLabel(tag: string, uiLocale: string): string {
  try {
    const name = new Intl.DisplayNames([uiLocale], { type: "language" }).of(tag);
    return name && name !== tag ? `${name} · ${tag}` : tag;
  } catch {
    return tag;
  }
}

/** The explicit language list to send: empty means automatic. Only tags the engine supports are kept. */
export function chosenLanguages(mode: "auto" | "custom", picked: string[], supported: string[]): string[] {
  if (mode === "auto") return [];
  return picked.filter((p) => supported.includes(p));
}

export async function blobToBase64(blob: Blob): Promise<string> {
  const bytes = new Uint8Array(await blob.arrayBuffer());
  let s = "";
  for (let i = 0; i < bytes.length; i += 0x8000) s += String.fromCharCode(...bytes.subarray(i, i + 0x8000));
  return btoa(s);
}
