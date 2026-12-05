export interface TextStats {
  chars: number;
  charsNoSpace: number;
  chinese: number;
  words: number;
  numbers: number;
  punctuation: number;
  lines: number;
  nonEmptyLines: number;
  paragraphs: number;
  bytes: number;
  /** Estimated reading time in seconds (Chinese 300 chars/min, English 200 words/min, combined). */
  readingSeconds: number;
}

export const ZH_PER_MIN = 300;
export const EN_PER_MIN = 200;

const HAN = /\p{Script=Han}/gu;
const WORD = /\p{Script=Latin}+(?:['’-]\p{Script=Latin}+)*/gu;
const NUMBER = /\d+(?:[.,]\d+)*/g;
const PUNCT = /\p{P}/gu;
const SPACE = /^\s+$/u;
// Anything that can glue code points into one grapheme; without these, code points == graphemes.
const NEEDS_SEGMENTER =
  /[̀-ͯ҃-҉֑-ֽ؀-؅ً-ٟऀ-෿฀-๿ᄀ-ᇿ᪰-᫿᷀-᷿‌-‏⃐-⃿゙゚︀-️︠-︯\r\u{1f1e6}-\u{1f1ff}\u{1f3fb}-\u{1f3ff}\u{e0020}-\u{e007f}\u{e0100}-\u{e01ef}가-힯]/u;

function count(re: RegExp, s: string): number {
  let n = 0;
  re.lastIndex = 0;
  while (re.exec(s)) n++;
  return n;
}

function codePointCount(s: string): number {
  let n = 0;
  for (let i = 0; i < s.length; i++) {
    const c = s.charCodeAt(i);
    if (c >= 0xd800 && c <= 0xdbff && i + 1 < s.length) {
      const d = s.charCodeAt(i + 1);
      if (d >= 0xdc00 && d <= 0xdfff) i++;
    }
    n++;
  }
  return n;
}

/** Grapheme count and the count of graphemes that are not whitespace. */
export function graphemeCounts(text: string): { chars: number; noSpace: number } {
  if (!text) return { chars: 0, noSpace: 0 };
  if (typeof Intl === "undefined" || !("Segmenter" in Intl) || !NEEDS_SEGMENTER.test(text)) {
    const chars = codePointCount(text);
    const spaces = count(/\s/gu, text);
    return { chars, noSpace: chars - spaces };
  }
  const seg = new Intl.Segmenter(undefined, { granularity: "grapheme" });
  let chars = 0;
  let noSpace = 0;
  for (const { segment } of seg.segment(text)) {
    chars++;
    if (!SPACE.test(segment)) noSpace++;
  }
  return { chars, noSpace };
}

function utf8Length(s: string): number {
  let n = 0;
  for (let i = 0; i < s.length; i++) {
    const c = s.charCodeAt(i);
    if (c < 0x80) n += 1;
    else if (c < 0x800) n += 2;
    else if (c >= 0xd800 && c <= 0xdbff && i + 1 < s.length && (s.charCodeAt(i + 1) & 0xfc00) === 0xdc00) {
      n += 4;
      i++;
    } else n += 3; // BMP char or lone surrogate (encoded as U+FFFD)
  }
  return n;
}

export function readingSeconds(chinese: number, words: number): number {
  return Math.round((chinese / ZH_PER_MIN + words / EN_PER_MIN) * 60);
}

export function countText(text: string): TextStats {
  if (!text) {
    return { chars: 0, charsNoSpace: 0, chinese: 0, words: 0, numbers: 0, punctuation: 0, lines: 0, nonEmptyLines: 0, paragraphs: 0, bytes: 0, readingSeconds: 0 };
  }
  const g = graphemeCounts(text);
  const chinese = count(HAN, text);
  const words = count(WORD, text);
  let lines = 0;
  let nonEmptyLines = 0;
  let paragraphs = 0;
  let prevBlank = true;
  for (const line of text.split(/\r\n|\r|\n/)) {
    lines++;
    const blank = line.trim() === "";
    if (!blank) {
      nonEmptyLines++;
      if (prevBlank) paragraphs++;
    }
    prevBlank = blank;
  }
  return {
    chars: g.chars,
    charsNoSpace: g.noSpace,
    chinese,
    words,
    numbers: count(NUMBER, text),
    punctuation: count(PUNCT, text),
    lines,
    nonEmptyLines,
    paragraphs,
    bytes: utf8Length(text),
    readingSeconds: readingSeconds(chinese, words),
  };
}
