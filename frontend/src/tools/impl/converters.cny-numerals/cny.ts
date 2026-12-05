/**
 * 人民币大写金额 (PBOC rules for 票据填写) and Chinese lower-case numerals.
 *
 * Decisions (also tested):
 * - A leading 十 is always written 壹拾 in 大写 (banking practice): 10 -> 壹拾元整, 10.01 -> 壹拾元零壹分.
 * - 整 follows 元 when there are no 角/分 (壹佰元整). After 角 we do NOT write 整 (壹佰元壹角), and never after 分.
 * - Zero amounts: 零元整. Amounts below 1 yuan omit "零元": 0.05 -> 伍分, 0.5 -> 伍角.
 * - One 零 is written for any run of zero places inside the integer part, none at the end.
 *   When 角 is 0 but 分 is not, a 零 is written after 元 when the integer part is non-zero: 10.05 -> 壹拾元零伍分.
 * - Negative numbers are prefixed with 负.
 * - More than two decimals round half up to the cent; the caller is told via `rounded`.
 * - Range: integer part below 10^16 (9999万亿).
 */

export const CAP_DIGITS = ["零", "壹", "贰", "叁", "肆", "伍", "陆", "柒", "捌", "玖"];
export const CAP_UNITS = ["", "拾", "佰", "仟"];
export const LOW_DIGITS = ["零", "一", "二", "三", "四", "五", "六", "七", "八", "九"];
export const LOW_UNITS = ["", "十", "百", "千"];
const SECTION_UNITS = ["", "万", "亿", "万亿"];

export const MAX_INTEGER_DIGITS = 16;

interface Style {
  digits: string[];
  units: string[];
  /** Write 十 without 一 when it leads the whole number (一十二 -> 十二). */
  trimLeadingOne: boolean;
}
const CAP: Style = { digits: CAP_DIGITS, units: CAP_UNITS, trimLeadingOne: false };
const LOW: Style = { digits: LOW_DIGITS, units: LOW_UNITS, trimLeadingOne: true };

/** Integer string without leading zeros -> Chinese. "0" -> 零. */
function integerToChinese(int: string, style: Style): string {
  if (/^0*$/.test(int)) return style.digits[0];
  const s = int.replace(/^0+/, "");
  const padded = s.padStart(Math.ceil(s.length / 4) * 4, "0");
  const groups: string[] = [];
  for (let i = 0; i < padded.length; i += 4) groups.push(padded.slice(i, i + 4));
  let out = "";
  let pendingZero = false;
  groups.forEach((g, gi) => {
    const sectionIdx = groups.length - 1 - gi;
    if (/^0{4}$/.test(g)) {
      if (out) pendingZero = true;
      return;
    }
    let part = "";
    let zero = false;
    for (let i = 0; i < 4; i++) {
      const d = Number(g[i]);
      const place = 3 - i;
      if (d === 0) {
        zero = true;
        continue;
      }
      if (zero && part) part += style.digits[0];
      zero = false;
      part += style.digits[d] + style.units[place];
    }
    // Leading-zero group (e.g. 0001) after earlier output, or a skipped empty group in between, needs one 零.
    if (out && (pendingZero || g[0] === "0")) part = style.digits[0] + part;
    pendingZero = false;
    out += part + SECTION_UNITS[sectionIdx];
  });
  if (style.trimLeadingOne && /^一十/.test(out)) out = out.slice(1);
  return out;
}

export interface CnyOptions {
  /** Output 圆 instead of 元 (some banks prefer it). */
  yuanChar?: "元" | "圆";
}

export type CnyResult =
  | { ok: true; text: string; normalized: string; rounded: boolean }
  | { ok: false; error: "empty" | "invalid" | "tooLarge" };

interface ParsedAmount {
  negative: boolean;
  cents: bigint;
  rounded: boolean;
  intDigits: number;
}

/** Parse "1,234.5" / "¥-12.345" exactly (no floats), rounding half up to cents. */
export function parseAmount(input: string | number): ParsedAmount | "empty" | "invalid" {
  let s = (typeof input === "number" ? (Number.isFinite(input) ? input.toFixed(20).replace(/\.?0+$/, "") : "x") : input)
    .trim()
    .replace(/[¥￥,，\s_]/g, "")
    .replace(/[−–]/g, "-");
  if (!s) return "empty";
  let negative = false;
  if (s[0] === "-" || s[0] === "+") {
    negative = s[0] === "-";
    s = s.slice(1);
  }
  if (!/^(\d+\.?\d*|\.\d+)$/.test(s)) return "invalid";
  const [i = "", f = ""] = s.split(".");
  const intPart = i.replace(/^0+/, "") || "0";
  const frac = f.padEnd(3, "0");
  let cents = BigInt(intPart) * 100n + BigInt(frac.slice(0, 2));
  const rounded = /[1-9]/.test(f.slice(2));
  if (frac[2] >= "5") cents += 1n;
  return { negative: negative && cents !== 0n, cents, rounded, intDigits: intPart === "0" ? 1 : intPart.length };
}

export function toCnyUpper(input: string | number, options: CnyOptions = {}): CnyResult {
  const p = parseAmount(input);
  if (p === "empty" || p === "invalid") return { ok: false, error: p };
  const yuanChar = options.yuanChar ?? "元";
  const intStr = (p.cents / 100n).toString();
  if (intStr.length > MAX_INTEGER_DIGITS) return { ok: false, error: "tooLarge" };
  const rem = Number(p.cents % 100n);
  const jiao = Math.floor(rem / 10);
  const fen = rem % 10;
  const intZero = intStr === "0";
  let text = "";
  if (!intZero) text += integerToChinese(intStr, CAP) + yuanChar;
  if (jiao === 0 && fen === 0) {
    if (intZero) text = CAP_DIGITS[0] + yuanChar;
    text += "整";
  } else {
    if (jiao > 0) text += CAP_DIGITS[jiao] + "角";
    else if (!intZero) text += "零";
    if (fen > 0) text += CAP_DIGITS[fen] + "分";
  }
  const normalized = `${p.negative ? "-" : ""}${intStr}.${String(rem).padStart(2, "0")}`;
  return { ok: true, text: (p.negative ? "负" : "") + text, normalized, rounded: p.rounded };
}

/** 中文小写数字: 1234 -> 一千二百三十四, 12.5 -> 十二点五. Decimals are read digit by digit (not rounded). */
export function toChineseLower(input: string | number): string | null {
  let s = (typeof input === "number" ? String(input) : input).trim().replace(/[,，\s_]/g, "").replace(/[−–]/g, "-");
  if (!/^[+-]?(\d+\.?\d*|\.\d+)$/.test(s)) return null;
  let neg = false;
  if (s[0] === "-" || s[0] === "+") {
    neg = s[0] === "-";
    s = s.slice(1);
  }
  const [i = "", f = ""] = s.split(".");
  const intPart = i.replace(/^0+/, "") || "0";
  if (intPart.length > MAX_INTEGER_DIGITS) return null;
  let out = integerToChinese(intPart, LOW);
  if (f.replace(/0+$/, "")) out += "点" + [...f.replace(/0+$/, "")].map((c) => LOW_DIGITS[Number(c)]).join("");
  return (neg && /[1-9]/.test(s) ? "负" : "") + out;
}

// ---- Reverse: Chinese amount -> number ----

const DIGIT_VALUE: Record<string, number> = {};
[...CAP_DIGITS].forEach((c, i) => (DIGIT_VALUE[c] = i));
[...LOW_DIGITS].forEach((c, i) => (DIGIT_VALUE[c] = i));
Object.assign(DIGIT_VALUE, { 〇: 0, 两: 2, 陸: 6, 貳: 2, 參: 3, 叁: 3 });
const SMALL_UNIT: Record<string, bigint> = { 拾: 10n, 十: 10n, 佰: 100n, 百: 100n, 仟: 1000n, 千: 1000n };

/** Parse a segment below 万 (units 拾佰仟). Returns null when malformed. */
function parseBelowWan(s: string, leadingTenAllowed: boolean): bigint | null {
  let total = 0n;
  let pending: bigint | null = null;
  let lastUnit = 10000n;
  for (let idx = 0; idx < s.length; idx++) {
    const c = s[idx];
    if (c === "零" || c === "〇") {
      if (pending !== null) return null;
      continue;
    }
    if (c in DIGIT_VALUE) {
      if (pending !== null) return null;
      pending = BigInt(DIGIT_VALUE[c]);
      continue;
    }
    const u = SMALL_UNIT[c];
    if (u === undefined) return null;
    if (u >= lastUnit) return null; // units must decrease: 仟 佰 拾
    if (pending === null) {
      if (u === 10n && leadingTenAllowed && total === 0n) pending = 1n;
      else return null;
    }
    total += pending * u;
    pending = null;
    lastUnit = u;
  }
  return total + (pending ?? 0n);
}

function parseSection(s: string, leadingTenAllowed = true): bigint | null {
  if (!s) return null;
  const wy = s.indexOf("万亿");
  if (wy >= 0) {
    const hi = parseBelowWan(s.slice(0, wy), leadingTenAllowed);
    if (hi === null || hi === 0n) return null;
    const rest = s.slice(wy + 2);
    const lo = rest ? parseSection(rest, false) : 0n;
    return lo === null || lo >= 1000000000000n ? null : hi * 1000000000000n + lo;
  }
  const yi = s.lastIndexOf("亿");
  if (yi >= 0) {
    const hi = parseSection(s.slice(0, yi), leadingTenAllowed);
    if (hi === null) return null;
    const rest = s.slice(yi + 1);
    const lo = rest ? parseSection(rest, false) : 0n;
    return lo === null || lo >= 100000000n ? null : hi * 100000000n + lo;
  }
  const wi = s.lastIndexOf("万");
  if (wi >= 0) {
    const hi = parseSection(s.slice(0, wi), leadingTenAllowed);
    if (hi === null) return null;
    const rest = s.slice(wi + 1);
    const lo = rest ? parseBelowWan(rest, false) : 0n;
    return lo === null || lo >= 10000n ? null : hi * 10000n + lo;
  }
  return parseBelowWan(s, leadingTenAllowed);
}

export type ParseResult = { ok: true; value: string } | { ok: false; error: "empty" | "invalid" };

/** 大写/小写 amount text -> decimal string such as "-1234.50". Accepts 元/圆, 角, 分, 整/正, 负. */
export function parseCnyUpper(text: string): ParseResult {
  let s = text.replace(/[\s,，。]/g, "");
  if (!s) return { ok: false, error: "empty" };
  let neg = false;
  if (s.startsWith("负") || s.startsWith("負")) {
    neg = true;
    s = s.slice(1);
  }
  s = s.replace(/[整正]$/, "");
  if (!s) return { ok: false, error: "invalid" };
  let intText = s;
  let rest = "";
  const yi = s.search(/[元圆圓]/);
  if (yi >= 0) {
    intText = s.slice(0, yi);
    rest = s.slice(yi + 1);
  } else if (/[角分]/.test(s)) {
    intText = "";
    rest = s;
  }
  let intVal = 0n;
  if (intText) {
    const v = parseSection(intText);
    if (v === null) return { ok: false, error: "invalid" };
    intVal = v;
  } else if (yi >= 0) return { ok: false, error: "invalid" };
  let jiao = 0;
  let fen = 0;
  if (rest) {
    rest = rest.replace(/^零/, "");
    const m = rest.match(/^(?:([^角分])角)?(?:零?([^角分])分)?$/);
    if (!m || (m[1] === undefined && m[2] === undefined)) return { ok: false, error: "invalid" };
    if (m[1] !== undefined) {
      if (!(m[1] in DIGIT_VALUE) || m[1] === "零") return { ok: false, error: "invalid" };
      jiao = DIGIT_VALUE[m[1]];
    }
    if (m[2] !== undefined) {
      if (!(m[2] in DIGIT_VALUE) || m[2] === "零") return { ok: false, error: "invalid" };
      fen = DIGIT_VALUE[m[2]];
    }
  }
  const frac = `${jiao}${fen}`;
  const isZero = intVal === 0n && jiao === 0 && fen === 0;
  const value = `${neg && !isZero ? "-" : ""}${intVal}${frac === "00" ? "" : "." + frac.replace(/0$/, "")}`;
  return { ok: true, value };
}
