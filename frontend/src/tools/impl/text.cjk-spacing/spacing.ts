export interface SpacingOptions {
  /** Leave `inline code` and fenced code blocks untouched. */
  keepCode: boolean;
  /** Leave Markdown link/image URLs, reference definitions and HTML tags untouched. */
  keepLinks: boolean;
  /** Full-width letters/digits to half-width, half-width punctuation after Chinese to full-width, and so on. */
  normalizePunct: boolean;
  /** Remove spaces between two CJK characters. */
  removeCjkSpaces: boolean;
}

export const DEFAULT_OPTIONS: SpacingOptions = { keepCode: true, keepLinks: true, normalizePunct: false, removeCjkSpaces: false };

// Han, kana, bopomofo, CJK radicals/compat, extensions (same set as pangu.js; Hangul is not included).
const CJK = "\\u2e80-\\u2fdf\\u3040-\\u309f\\u30a0-\\u30fa\\u30fc-\\u30ff\\u3100-\\u312f\\u3200-\\u32ff\\u3400-\\u4dbf\\u4e00-\\u9fff\\uf900-\\ufaff\\u{20000}-\\u{323af}";
// CJK letters plus CJK / full-width punctuation: used to remove spaces between CJK characters.
const CJK_AND_PUNCT = CJK + "\\u3001-\\u3003\\u3008-\\u3011\\u3014-\\u301f\\uff01-\\uff0f\\uff1a-\\uff20\\uff3b-\\uff40\\uff5b-\\uff65";
// Latin letters, digits and a few other alphabets that are written with spaces.
const ALNUM = "A-Za-z0-9\\u00c0-\\u00d6\\u00d8-\\u00f6\\u00f8-\\u024f\\u0370-\\u03ff\\u0400-\\u04ff";
const FULLWIDTH_PUNCT_AFTER = "，。！？；：、）」』】》〉”’";
const FULLWIDTH_PUNCT_BEFORE = "（「『【《〈“‘";

/** Unused private-use code points standing in for protected text while the rules run. */
function pickPlaceholders(text: string): [string, string, string] {
  for (let base = 0xe000; base < 0xf8fc; base += 3) {
    const trio = [0, 1, 2].map((i) => String.fromCharCode(base + i)) as [string, string, string];
    if (!trio.some((c) => text.includes(c))) return trio;
  }
  throw new Error("no free placeholder characters");
}

export function formatText(input: string, options: Partial<SpacingOptions> = {}): string {
  const o = { ...DEFAULT_OPTIONS, ...options };
  if (!input) return input;
  const [ATOM, INERT, LINKURL] = pickPlaceholders(input);
  const stash: Record<string, string[]> = { [ATOM]: [], [INERT]: [], [LINKURL]: [] };
  const keep = (ph: string) => (m: string) => {
    stash[ph].push(m);
    return ph;
  };
  const PH_ALL = `${ATOM}${INERT}${LINKURL}`;
  let s = input;

  if (o.keepCode) {
    // fenced blocks (an unterminated fence runs to the end), then inline code
    s = s.replace(/^[ \t]*(`{3,}|~{3,})[^\n]*\n[\s\S]*?(?:^[ \t]*\1[`~]*[ \t]*$|(?![\s\S]))/gm, keep(INERT));
    s = s.replace(/(?<!`)(`+)(?!`)([^\n]*?[^`\n])\1(?!`)/g, keep(ATOM));
  }
  if (o.keepLinks) {
    s = s.replace(/<\/?[A-Za-z][^<>\n]*>/g, keep(INERT));
    s = s.replace(/\]\((?:[^()\s]|\([^()\s]*\))*(?:\s+(?:"[^"\n]*"|'[^'\n]*'))?\)/g, (m) => {
      stash[LINKURL].push(m.slice(1));
      return "]" + LINKURL;
    });
    s = s.replace(/^([ \t]{0,3}\[[^\]\n]+\]:[ \t]*)(<[^>\n]*>|\S+)/gm, (_m, head: string, url: string) => {
      stash[INERT].push(url);
      return head + INERT;
    });
  }
  // Bare URLs and e-mail addresses are always kept intact (they stop at CJK characters).
  const URL_CHARS = `[^\\s<>"'\`${PH_ALL}${CJK}\\u3000-\\u303f\\uff00-\\uffef]`;
  s = s.replace(new RegExp(`\\b(?:(?:https?|ftp|ftps|file):\\/\\/|www\\.)${URL_CHARS}+`, "gu"), (m) => {
    let url = m;
    let tail = "";
    for (;;) {
      const last = url[url.length - 1];
      const unbalanced = (open: string, close: string) => last === close && url.split(close).length > url.split(open).length;
      if (/[.,;:!?*_~]/.test(last) || unbalanced("(", ")") || unbalanced("[", "]")) {
        tail = last + tail;
        url = url.slice(0, -1);
      } else break;
    }
    if (!url) return m;
    stash[ATOM].push(url);
    return ATOM + tail;
  });
  s = s.replace(/[A-Za-z0-9._%+-]+@[A-Za-z0-9-]+(?:\.[A-Za-z0-9-]+)+/g, keep(ATOM));

  if (o.removeCjkSpaces) s = removeSpacesBetweenCjk(s);
  if (o.normalizePunct) s = normalizePunctuation(s, PH_ALL);
  s = applySpacing(s, ATOM, LINKURL);

  const used: Record<string, number> = { [ATOM]: 0, [INERT]: 0, [LINKURL]: 0 };
  return s.replace(new RegExp(`[${PH_ALL}]`, "g"), (c) => stash[c][used[c]++]);
}

export function removeSpacesBetweenCjk(s: string): string {
  return s.replace(new RegExp(`(?<=[${CJK_AND_PUNCT}])[ \\t\\u3000]+(?=[${CJK_AND_PUNCT}])`, "gu"), "");
}

function normalizePunctuation(s: string, ph: string): string {
  // full-width letters and digits -> half-width
  s = s.replace(/[Ａ-Ｚａ-ｚ０-９]/g, (c) => String.fromCharCode(c.charCodeAt(0) - 0xfee0));
  s = s.replace(new RegExp(`([${CJK}])\\.{3,}`, "gu"), "$1……");
  s = s.replace(new RegExp(`([${CJK}])([,!?:;])`, "gu"), (_m, a: string, p: string) => a + ({ ",": "，", "!": "！", "?": "？", ":": "：", ";": "；" } as Record<string, string>)[p]);
  s = s.replace(new RegExp(`([${CJK}])\\.(?=\\s|$|[${CJK}])`, "gu"), "$1。");
  s = fullWidthParens(s, ph);
  // no spaces around full-width punctuation
  s = s.replace(new RegExp(`[ \\t]+(?=[${FULLWIDTH_PUNCT_AFTER}])`, "g"), "");
  s = s.replace(new RegExp(`(?<=[${FULLWIDTH_PUNCT_BEFORE}${FULLWIDTH_PUNCT_AFTER}])[ \\t]+`, "g"), "");
  return s;
}

/** Turn (中文) into （中文）: only matched pairs whose content has CJK and that do not follow a word (function calls). */
function fullWidthParens(s: string, ph: string): string {
  const stack: number[] = [];
  const pairs: [number, number][] = [];
  for (let i = 0; i < s.length; i++) {
    if (s[i] === "(") stack.push(i);
    else if (s[i] === ")" && stack.length) pairs.push([stack.pop()!, i]);
  }
  if (!pairs.length) return s;
  const cjk = new RegExp(`[${CJK}]`, "u");
  const word = new RegExp(`[A-Za-z0-9_${ph}]`);
  const chars = s.split("");
  for (const [i, j] of pairs) {
    if (cjk.test(s.slice(i + 1, j)) && !(i > 0 && word.test(s[i - 1]))) {
      chars[i] = "（";
      chars[j] = "）";
    }
  }
  return chars.join("");
}

function applySpacing(s: string, ATOM: string, LINKURL: string): string {
  const A = `${ALNUM}${ATOM}`;
  // after these, a CJK character needs a space (C++ / C# / 50% / 25°C)
  const LEFT = `(?:[${A}]|(?<=[A-Za-z])[+#]+|[%‰°℃℉])`;
  s = s.replace(new RegExp(`([${CJK}])(?=[${A}])`, "gu"), "$1 ");
  s = s.replace(new RegExp(`(${LEFT})(?=[${CJK}])`, "gu"), "$1 ");
  // half-width brackets: space outside when the bracket touches Latin text / digits inside
  s = s.replace(new RegExp(`([${CJK}])([(\\[{])(?=[${A}])`, "gu"), "$1 $2");
  s = s.replace(new RegExp(`([${A}%‰°℃℉])([)\\]}])(${LINKURL})?(?=[${CJK}])`, "gu"), "$1$2$3 ");
  // straight double quotes, paired per line
  return s
    .split("\n")
    .map((line) => spaceQuotes(line))
    .join("\n");
}

function spaceQuotes(line: string): string {
  const idx: number[] = [];
  for (let i = 0; i < line.length; i++) if (line[i] === '"') idx.push(i);
  if (idx.length < 2) return line;
  if (idx.length % 2) idx.pop();
  const cjk = new RegExp(`[${CJK}]`, "u");
  const before = new Set<number>();
  const after = new Set<number>();
  idx.forEach((pos, k) => {
    if (k % 2 === 0) {
      const prev = line.codePointAt(pos - 1 >= 0 && /[\udc00-\udfff]/.test(line[pos - 1]) ? pos - 2 : pos - 1);
      if (pos > 0 && prev !== undefined && cjk.test(String.fromCodePoint(prev))) before.add(pos);
    } else {
      const next = line.codePointAt(pos + 1);
      if (next !== undefined && cjk.test(String.fromCodePoint(next))) after.add(pos);
    }
  });
  if (!before.size && !after.size) return line;
  let out = "";
  for (let i = 0; i < line.length; i++) {
    if (before.has(i)) out += " ";
    out += line[i];
    if (after.has(i)) out += " ";
  }
  return out;
}
