/** Width of a string in the current font, in px. Injected so the logic can be tested without a canvas. */
export type Measure = (s: string) => number;

// Han, kana, bopomofo, CJK symbols/punctuation and full-width forms: a line may break between any two of them.
const CJK_CHAR = /[⺀-⿟　-〿぀-ヿ㄀-ㄯ㈀-㏿㐀-䶿一-鿿豈-﫿︰-﹏＀-￯\u{20000}-\u{323af}]/u;
const EMOJI = /^\p{Extended_Pictographic}|^[\u{1f1e6}-\u{1f1ff}]/u;

/** Characters that must not start a line (closing brackets and quotes, sentence punctuation, ellipsis, dashes). */
const NO_LINE_START = new Set(
  "，。、；：？！）］｝〕〉》」』】〗〙〛”’…‥—～·・％‰°℃,.;:?!)]}%、。，．：；！？）］｝ー々",
);
/** Characters that must not end a line (opening brackets and quotes). */
const NO_LINE_END = new Set("（［｛〔〈《「『【〖〘〚“‘([{（［｛");

export function graphemes(s: string): string[] {
  if (typeof Intl !== "undefined" && "Segmenter" in Intl) {
    return Array.from(new Intl.Segmenter(undefined, { granularity: "grapheme" }).segment(s), (x) => x.segment);
  }
  return Array.from(s);
}

interface Unit {
  text: string;
  space: boolean;
}

/** Split into break units: single CJK characters, whole non-CJK words, single emoji, and spaces. */
export function tokenize(paragraph: string): Unit[] {
  const raw: Unit[] = [];
  let run = "";
  const flush = () => {
    if (run) raw.push({ text: run, space: false }), (run = "");
  };
  for (const g of graphemes(paragraph)) {
    if (g === " " || g === "\t") {
      flush();
      raw.push({ text: g === "\t" ? "    " : " ", space: true });
    } else if (CJK_CHAR.test(g[0] + (g.length > 1 && /[\ud800-\udbff]/.test(g[0]) ? g[1] : ""))) {
      flush();
      raw.push({ text: g, space: false });
    } else if (EMOJI.test(g)) {
      flush();
      raw.push({ text: g, space: false });
    } else run += g;
  }
  flush();

  // Kinsoku: glue closing punctuation to the previous unit and opening punctuation to the next one.
  const out: Unit[] = [];
  let glueNext = false;
  for (const u of raw) {
    const prev = out[out.length - 1];
    if (u.space) {
      out.push(u);
      glueNext = false;
      continue;
    }
    const first = u.text[0];
    if (prev && !prev.space && (glueNext || NO_LINE_START.has(first))) prev.text += u.text;
    else out.push({ ...u });
    const last = out[out.length - 1];
    glueNext = NO_LINE_END.has(last.text[last.text.length - 1]);
  }
  return out;
}

/**
 * Greedy line breaking for mixed Chinese / Latin text.
 *  - explicit newlines are kept (a blank line stays a blank line)
 *  - breaks fall between CJK characters; Latin words stay whole unless longer than a line
 *  - closing punctuation never starts a line, opening punctuation never ends one
 *  - spaces at a wrap are dropped; leading indentation of a paragraph is kept
 */
export function breakLines(text: string, maxWidth: number, measure: Measure): string[] {
  if (!text) return [];
  const cache = new Map<string, number>();
  const width = (s: string) => {
    let w = cache.get(s);
    if (w === undefined) cache.set(s, (w = measure(s)));
    return w;
  };
  const lines: string[] = [];
  for (const paragraph of text.replace(/\r\n?/g, "\n").split("\n")) {
    if (paragraph.trim() === "") {
      lines.push("");
      continue;
    }
    let cur = "";
    let curW = 0;
    let pending = ""; // spaces waiting to be placed before the next unit
    let pendingW = 0;
    let atParagraphStart = true;
    const wrap = () => {
      lines.push(cur);
      cur = "";
      curW = 0;
      pending = "";
      pendingW = 0;
    };
    const hardSplit = (unit: string) => {
      for (const g of graphemes(unit)) {
        const gw = width(g);
        if (cur && curW + gw > maxWidth) wrap();
        cur += g;
        curW += gw;
      }
    };
    for (const u of tokenize(paragraph)) {
      if (u.space) {
        pending += u.text;
        pendingW += width(u.text);
        continue;
      }
      const w = width(u.text);
      if (cur !== "" && curW + pendingW + w > maxWidth) wrap();
      if (cur === "") {
        // Start of a line: spaces from a wrap are dropped, a paragraph's own indentation is kept if it fits.
        if (!atParagraphStart || pendingW + w > maxWidth) {
          pending = "";
          pendingW = 0;
        }
        if (w > maxWidth) hardSplit(u.text);
        else {
          cur = pending + u.text;
          curW = pendingW + w;
        }
      } else {
        cur += pending + u.text;
        curW += pendingW + w;
      }
      pending = "";
      pendingW = 0;
      atParagraphStart = false;
    }
    lines.push(cur);
  }
  return lines;
}
