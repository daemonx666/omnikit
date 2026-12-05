/** Currency conversion on top of ECB reference rates (via frankfurter.app). Rates are stored against EUR. */

export interface CurrencyInfo {
  code: string;
  zh: string;
  en: string;
}

export const CURRENCIES: CurrencyInfo[] = [
  { code: "CNY", zh: "人民币", en: "Chinese Yuan" },
  { code: "USD", zh: "美元", en: "US Dollar" },
  { code: "EUR", zh: "欧元", en: "Euro" },
  { code: "JPY", zh: "日元", en: "Japanese Yen" },
  { code: "HKD", zh: "港元", en: "Hong Kong Dollar" },
  { code: "GBP", zh: "英镑", en: "British Pound" },
  { code: "KRW", zh: "韩元", en: "South Korean Won" },
  { code: "TWD", zh: "新台币", en: "New Taiwan Dollar" },
  { code: "SGD", zh: "新加坡元", en: "Singapore Dollar" },
  { code: "AUD", zh: "澳大利亚元", en: "Australian Dollar" },
  { code: "CAD", zh: "加拿大元", en: "Canadian Dollar" },
  { code: "CHF", zh: "瑞士法郎", en: "Swiss Franc" },
  { code: "NZD", zh: "新西兰元", en: "New Zealand Dollar" },
  { code: "THB", zh: "泰铢", en: "Thai Baht" },
  { code: "MYR", zh: "马来西亚林吉特", en: "Malaysian Ringgit" },
  { code: "INR", zh: "印度卢比", en: "Indian Rupee" },
  { code: "IDR", zh: "印尼盾", en: "Indonesian Rupiah" },
  { code: "PHP", zh: "菲律宾比索", en: "Philippine Peso" },
  { code: "BRL", zh: "巴西雷亚尔", en: "Brazilian Real" },
  { code: "MXN", zh: "墨西哥比索", en: "Mexican Peso" },
  { code: "ZAR", zh: "南非兰特", en: "South African Rand" },
  { code: "TRY", zh: "土耳其里拉", en: "Turkish Lira" },
  { code: "SEK", zh: "瑞典克朗", en: "Swedish Krona" },
  { code: "NOK", zh: "挪威克朗", en: "Norwegian Krone" },
  { code: "DKK", zh: "丹麦克朗", en: "Danish Krone" },
  { code: "PLN", zh: "波兰兹罗提", en: "Polish Zloty" },
  { code: "CZK", zh: "捷克克朗", en: "Czech Koruna" },
  { code: "HUF", zh: "匈牙利福林", en: "Hungarian Forint" },
  { code: "ILS", zh: "以色列新谢克尔", en: "Israeli Shekel" },
  { code: "ISK", zh: "冰岛克朗", en: "Icelandic Krona" },
  { code: "RON", zh: "罗马尼亚列伊", en: "Romanian Leu" },
  { code: "BGN", zh: "保加利亚列弗", en: "Bulgarian Lev" },
  { code: "RUB", zh: "俄罗斯卢布", en: "Russian Ruble" },
  { code: "AED", zh: "阿联酋迪拉姆", en: "UAE Dirham" },
  { code: "SAR", zh: "沙特里亚尔", en: "Saudi Riyal" },
  { code: "VND", zh: "越南盾", en: "Vietnamese Dong" },
];

/** The short list shown as quick conversions. */
export const COMMON_CODES = ["CNY", "USD", "EUR", "JPY", "HKD", "GBP", "KRW", "TWD", "SGD", "AUD", "CAD", "CHF"];

export interface RateTable {
  /** Rates per 1 EUR. */
  rates: Record<string, number>;
  /** Publication date of the rates, as reported by the source (YYYY-MM-DD). */
  date: string;
  /** When we fetched them (epoch ms). */
  fetchedAt: number;
}

export type ManualRates = Record<string, number>;

export const ENDPOINT = "https://api.frankfurter.app/latest?from=EUR";

export const manualKey = (from: string, to: string) => `${from}>${to}`;

export function currencyName(code: string, locale: string): string {
  const c = CURRENCIES.find((x) => x.code === code);
  if (!c) return code;
  return locale.startsWith("zh") ? c.zh : c.en;
}

/** Validate and normalise a frankfurter response. EUR is always 1. */
export function parseRatesResponse(json: unknown, now = Date.now()): RateTable {
  const o = json as { base?: unknown; date?: unknown; rates?: unknown } | null;
  if (!o || typeof o !== "object" || typeof o.date !== "string" || !o.rates || typeof o.rates !== "object") {
    throw new Error("Unexpected response");
  }
  const base = typeof o.base === "string" ? o.base : "EUR";
  const raw = o.rates as Record<string, unknown>;
  const rates: Record<string, number> = {};
  for (const [k, v] of Object.entries(raw)) if (typeof v === "number" && v > 0 && Number.isFinite(v)) rates[k] = v;
  if (base !== "EUR") {
    // Re-base to EUR through the base currency.
    const eur = rates.EUR;
    if (!eur) throw new Error("Unexpected base currency");
    const perEur: Record<string, number> = { EUR: 1 };
    for (const [k, v] of Object.entries(rates)) perEur[k] = v / eur;
    perEur[base] = 1 / eur;
    return { rates: perEur, date: o.date, fetchedAt: now };
  }
  rates.EUR = 1;
  if (Object.keys(rates).length < 2) throw new Error("Empty rate table");
  return { rates, date: o.date, fetchedAt: now };
}

/** Fetch the latest rates with a hard timeout. Never throws synchronously; rejects with an Error. */
export async function fetchRates(timeoutMs = 8000, fetchImpl: typeof fetch = fetch): Promise<RateTable> {
  const ctl = new AbortController();
  const timer = setTimeout(() => ctl.abort(), timeoutMs);
  try {
    const res = await fetchImpl(ENDPOINT, { signal: ctl.signal, headers: { Accept: "application/json" } });
    if (!res.ok) throw new Error(`HTTP ${res.status}`);
    return parseRatesResponse(await res.json());
  } catch (e) {
    if (ctl.signal.aborted) throw new Error("timeout");
    throw e instanceof Error ? e : new Error(String(e));
  } finally {
    clearTimeout(timer);
  }
}

export interface RateResult {
  rate: number;
  source: "manual" | "ecb";
}

/** Units of `to` per 1 unit of `from`; a manual rate wins over the table. */
export function getRate(from: string, to: string, table: RateTable | null, manual: ManualRates = {}): RateResult | null {
  if (from === to) return { rate: 1, source: "ecb" };
  const m = manual[manualKey(from, to)];
  if (m && m > 0) return { rate: m, source: "manual" };
  const inv = manual[manualKey(to, from)];
  if (inv && inv > 0) return { rate: 1 / inv, source: "manual" };
  if (!table) return null;
  const a = table.rates[from];
  const b = table.rates[to];
  if (!a || !b) return null;
  return { rate: b / a, source: "ecb" };
}

export function convertAmount(amount: number, rate: number): number {
  return amount * rate;
}

/** Fraction digits that make a currency amount readable. */
export function amountDigits(code: string): number {
  return code === "JPY" || code === "KRW" || code === "VND" || code === "IDR" ? 0 : 2;
}
