export const WARNING_KEYS = [
  "straightRow",
  "keyPattern",
  "simpleRepeat",
  "extendedRepeat",
  "sequences",
  "recentYears",
  "dates",
  "topTen",
  "topHundred",
  "common",
  "similarToCommon",
  "wordByItself",
  "namesByThemselves",
  "commonNames",
  "userInputs",
  "pwned",
] as const;

export const SUGGESTION_KEYS = [
  "l33t",
  "reverseWords",
  "allUppercase",
  "capitalization",
  "dates",
  "recentYears",
  "associatedYears",
  "sequences",
  "repeated",
  "longerKeyboardPattern",
  "anotherWord",
  "useWords",
  "noNeed",
  "pwned",
] as const;

const TIME_KEYS = [
  "ltSecond", "second", "seconds", "minute", "minutes", "hour", "hours", "day", "days", "month", "months", "year", "years", "centuries",
] as const;

/** Message-key names that the UI looks up in messages.ts. */
export const warningMessageKey = (k: string) => `warn_${k}`;
export const suggestionMessageKey = (k: string) => `sug_${k}`;

/** zxcvbn translations whose values are our own message keys, so the UI can show them in any language. */
export function keyTranslations() {
  const w = Object.fromEntries(WARNING_KEYS.map((k) => [k, warningMessageKey(k)]));
  const s = Object.fromEntries(SUGGESTION_KEYS.map((k) => [k, suggestionMessageKey(k)]));
  const t = Object.fromEntries(TIME_KEYS.map((k) => [k, `time_${k}`]));
  return { warnings: w, suggestions: s, timeEstimation: t } as never;
}

export interface CrackTimes {
  onlineThrottled: number;
  onlineFast: number;
  offlineSlow: number;
  offlineFast: number;
}

export interface StrengthResult {
  score: 0 | 1 | 2 | 3 | 4;
  /** Message keys (warn_*), or null. */
  warning: string | null;
  /** Message keys (sug_*). */
  suggestions: string[];
  crackSeconds: CrackTimes;
  /** zxcvbn's guess count expressed in bits. */
  entropyBits: number;
}

type Checker = (password: string) => StrengthResult;
let checkerPromise: Promise<Checker> | null = null;

/** Loads zxcvbn-ts and its dictionaries on first use. */
export function loadChecker(): Promise<Checker> {
  checkerPromise ??= (async () => {
    const [core, common, en] = await Promise.all([
      import("@zxcvbn-ts/core"),
      import("@zxcvbn-ts/language-common"),
      import("@zxcvbn-ts/language-en"),
    ]);
    const zx = new core.ZxcvbnFactory({
      translations: keyTranslations(),
      graphs: common.adjacencyGraphs,
      dictionary: { ...common.dictionary, ...en.dictionary },
    });
    return (password: string): StrengthResult => {
      const r = zx.check(password);
      return {
        score: r.score as StrengthResult["score"],
        warning: r.feedback.warning,
        suggestions: r.feedback.suggestions,
        crackSeconds: {
          onlineThrottled: r.crackTimes.onlineThrottlingXPerHour.seconds,
          onlineFast: r.crackTimes.onlineNoThrottlingXPerSecond.seconds,
          offlineSlow: r.crackTimes.offlineSlowHashingXPerSecond.seconds,
          offlineFast: r.crackTimes.offlineFastHashingXPerSecond.seconds,
        },
        entropyBits: Math.max(0, r.guessesLog10 * Math.log2(10)),
      };
    };
  })();
  checkerPromise.catch(() => (checkerPromise = null));
  return checkerPromise;
}

export interface Duration {
  unit: "ltSecond" | "second" | "seconds" | "minute" | "minutes" | "hour" | "hours" | "day" | "days" | "month" | "months" | "year" | "years" | "centuries";
  n: number;
}

/** Human duration using zxcvbn's calendar (month = 31 days, year = 12 months). */
export function durationParts(seconds: number): Duration {
  const MIN = 60;
  const HOUR = MIN * 60;
  const DAY = HOUR * 24;
  const MONTH = DAY * 31;
  const YEAR = MONTH * 12;
  const CENTURY = YEAR * 100;
  const pick = (n: number, one: Duration["unit"], many: Duration["unit"]): Duration => ({ unit: n === 1 ? one : many, n });
  if (!(seconds >= 1)) return { unit: "ltSecond", n: 0 };
  if (seconds < MIN) return pick(Math.round(seconds), "second", "seconds");
  if (seconds < HOUR) return pick(Math.round(seconds / MIN), "minute", "minutes");
  if (seconds < DAY) return pick(Math.round(seconds / HOUR), "hour", "hours");
  if (seconds < MONTH) return pick(Math.round(seconds / DAY), "day", "days");
  if (seconds < YEAR) return pick(Math.round(seconds / MONTH), "month", "months");
  if (seconds < CENTURY) return pick(Math.round(seconds / YEAR), "year", "years");
  return { unit: "centuries", n: 0 };
}

export interface CharClasses {
  length: number;
  lower: boolean;
  upper: boolean;
  digit: boolean;
  symbol: boolean;
  other: boolean;
  classes: number;
}

export function charClasses(pw: string): CharClasses {
  const chars = Array.from(pw);
  let lower = false, upper = false, digit = false, symbol = false, other = false;
  for (const c of chars) {
    if (/[a-z]/.test(c)) lower = true;
    else if (/[A-Z]/.test(c)) upper = true;
    else if (/[0-9]/.test(c)) digit = true;
    else if (/[\x20-\x7e]/.test(c)) symbol = true;
    else other = true;
  }
  return { length: chars.length, lower, upper, digit, symbol, other, classes: [lower, upper, digit, symbol, other].filter(Boolean).length };
}
