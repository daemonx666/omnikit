// Pure helpers for the dictionary page.

/** ECDICT `tag` codes → message keys (the labels themselves live in messages.ts). */
export const TAG_KEYS = {
  zk: "tagZk",
  gk: "tagGk",
  cet4: "tagCet4",
  cet6: "tagCet6",
  ky: "tagKy",
  toefl: "tagToefl",
  ielts: "tagIelts",
  gre: "tagGre",
} as const;
export type TagKey = (typeof TAG_KEYS)[keyof typeof TAG_KEYS];

/** Exam order for display: the ones learners look for first. */
const TAG_ORDER = ["zk", "gk", "cet4", "cet6", "ky", "toefl", "ielts", "gre"];

export function sortTags(tags: string[]): string[] {
  const rank = (t: string) => {
    const i = TAG_ORDER.indexOf(t);
    return i < 0 ? TAG_ORDER.length : i;
  };
  return [...tags].sort((a, b) => rank(a) - rank(b));
}

/** ECDICT `exchange` kinds → message keys. */
export const FORM_KEYS: Record<string, string> = {
  p: "formPast",
  d: "formPastPart",
  i: "formIng",
  "3": "formThird",
  r: "formComp",
  t: "formSuper",
  s: "formPlural",
  "0": "formLemma",
};

/** True when the text contains Chinese characters (then it is a reverse search). */
export function hasChinese(s: string): boolean {
  return /[㐀-鿿豈-﫿]/.test(s);
}

export function lines(text: string): string[] {
  return text
    .split(/\r?\n/)
    .map((l) => l.trim())
    .filter(Boolean);
}

/** "n:46/v:54" → [{pos:"n", pct:46}, {pos:"v", pct:54}] (ECDICT's part-of-speech share). */
export function parsePos(pos: string): { pos: string; pct: number }[] {
  const out: { pos: string; pct: number }[] = [];
  for (const part of pos.split("/")) {
    const [p, n] = part.split(":");
    const pct = Number(n);
    if (p && Number.isFinite(pct)) out.push({ pos: p, pct });
  }
  return out;
}

/** "★★★☆☆" for Collins stars 0..5 (empty string when 0). */
export function stars(n: number): string {
  const k = Math.max(0, Math.min(5, Math.floor(n)));
  return k ? "★".repeat(k) + "☆".repeat(5 - k) : "";
}

export type Phase = "download" | "verify" | "import" | "done" | "cancelled" | "error";

/** 0..1 for the progress bar; -1 when unknown (indeterminate). */
export function progressFraction(done: number, total: number): number {
  if (!(total > 0) || !(done >= 0)) return -1;
  return Math.min(1, done / total);
}
