import { listTimeZones, offsetLabel, parseLocalDateTime, tzOffsetMinutes, zonedParts, zonedToMs } from "../dev.timestamp/timestamp";

export { listTimeZones, offsetLabel };

/** Common city names (zh, en aliases) -> IANA id. Used for search and for friendly display names. */
export const CITY_ALIASES: Record<string, { zh: string; en: string; alt?: string[] }> = {
  "Asia/Shanghai": { zh: "北京 / 上海", en: "Beijing / Shanghai", alt: ["北京", "上海", "中国", "广州", "深圳", "beijing", "shanghai", "china", "guangzhou", "shenzhen", "chongqing", "重庆"] },
  "Asia/Hong_Kong": { zh: "香港", en: "Hong Kong", alt: ["hongkong"] },
  "Asia/Macau": { zh: "澳门", en: "Macau", alt: ["macao"] },
  "Asia/Taipei": { zh: "台北", en: "Taipei", alt: ["台湾", "taiwan"] },
  "Asia/Tokyo": { zh: "东京", en: "Tokyo", alt: ["日本", "大阪", "japan", "osaka"] },
  "Asia/Seoul": { zh: "首尔", en: "Seoul", alt: ["韩国", "korea"] },
  "Asia/Singapore": { zh: "新加坡", en: "Singapore" },
  "Asia/Bangkok": { zh: "曼谷", en: "Bangkok", alt: ["泰国", "thailand"] },
  "Asia/Jakarta": { zh: "雅加达", en: "Jakarta", alt: ["印尼", "indonesia"] },
  "Asia/Manila": { zh: "马尼拉", en: "Manila", alt: ["菲律宾", "philippines"] },
  "Asia/Kuala_Lumpur": { zh: "吉隆坡", en: "Kuala Lumpur", alt: ["马来西亚", "malaysia"] },
  "Asia/Ho_Chi_Minh": { zh: "胡志明市", en: "Ho Chi Minh City", alt: ["越南", "saigon", "vietnam", "河内", "hanoi"] },
  "Asia/Kolkata": { zh: "孟买 / 新德里", en: "Mumbai / New Delhi", alt: ["印度", "孟买", "新德里", "mumbai", "delhi", "india", "calcutta"] },
  "Asia/Dubai": { zh: "迪拜", en: "Dubai", alt: ["阿联酋", "uae", "abu dhabi", "阿布扎比"] },
  "Asia/Riyadh": { zh: "利雅得", en: "Riyadh", alt: ["沙特", "saudi"] },
  "Asia/Tehran": { zh: "德黑兰", en: "Tehran", alt: ["伊朗", "iran"] },
  "Asia/Karachi": { zh: "卡拉奇", en: "Karachi", alt: ["巴基斯坦", "pakistan"] },
  "Asia/Kathmandu": { zh: "加德满都", en: "Kathmandu", alt: ["尼泊尔", "nepal"] },
  "Asia/Dhaka": { zh: "达卡", en: "Dhaka", alt: ["孟加拉", "bangladesh"] },
  "Asia/Jerusalem": { zh: "耶路撒冷", en: "Jerusalem", alt: ["以色列", "israel", "tel aviv", "特拉维夫"] },
  "Europe/London": { zh: "伦敦", en: "London", alt: ["英国", "uk", "britain", "england"] },
  "Europe/Paris": { zh: "巴黎", en: "Paris", alt: ["法国", "france"] },
  "Europe/Berlin": { zh: "柏林", en: "Berlin", alt: ["德国", "germany", "法兰克福", "frankfurt", "慕尼黑", "munich"] },
  "Europe/Madrid": { zh: "马德里", en: "Madrid", alt: ["西班牙", "spain"] },
  "Europe/Rome": { zh: "罗马", en: "Rome", alt: ["意大利", "italy", "米兰", "milan"] },
  "Europe/Amsterdam": { zh: "阿姆斯特丹", en: "Amsterdam", alt: ["荷兰", "netherlands"] },
  "Europe/Zurich": { zh: "苏黎世", en: "Zurich", alt: ["瑞士", "switzerland", "日内瓦", "geneva"] },
  "Europe/Stockholm": { zh: "斯德哥尔摩", en: "Stockholm", alt: ["瑞典", "sweden"] },
  "Europe/Moscow": { zh: "莫斯科", en: "Moscow", alt: ["俄罗斯", "russia"] },
  "Europe/Istanbul": { zh: "伊斯坦布尔", en: "Istanbul", alt: ["土耳其", "turkey"] },
  "Europe/Lisbon": { zh: "里斯本", en: "Lisbon", alt: ["葡萄牙", "portugal"] },
  "Europe/Dublin": { zh: "都柏林", en: "Dublin", alt: ["爱尔兰", "ireland"] },
  "Africa/Cairo": { zh: "开罗", en: "Cairo", alt: ["埃及", "egypt"] },
  "Africa/Johannesburg": { zh: "约翰内斯堡", en: "Johannesburg", alt: ["南非", "south africa", "开普敦", "cape town"] },
  "Africa/Lagos": { zh: "拉各斯", en: "Lagos", alt: ["尼日利亚", "nigeria"] },
  "Africa/Nairobi": { zh: "内罗毕", en: "Nairobi", alt: ["肯尼亚", "kenya"] },
  "America/New_York": { zh: "纽约", en: "New York", alt: ["美东", "华盛顿", "波士顿", "eastern", "washington", "boston", "miami", "迈阿密", "atlanta"] },
  "America/Chicago": { zh: "芝加哥", en: "Chicago", alt: ["美中", "central", "dallas", "达拉斯", "houston", "休斯顿"] },
  "America/Denver": { zh: "丹佛", en: "Denver", alt: ["mountain"] },
  "America/Los_Angeles": { zh: "洛杉矶", en: "Los Angeles", alt: ["旧金山", "西雅图", "美西", "san francisco", "seattle", "pacific", "硅谷", "silicon valley"] },
  "America/Anchorage": { zh: "安克雷奇", en: "Anchorage", alt: ["阿拉斯加", "alaska"] },
  "Pacific/Honolulu": { zh: "檀香山", en: "Honolulu", alt: ["夏威夷", "hawaii"] },
  "America/Toronto": { zh: "多伦多", en: "Toronto", alt: ["加拿大", "canada", "渥太华", "ottawa", "蒙特利尔", "montreal"] },
  "America/Vancouver": { zh: "温哥华", en: "Vancouver" },
  "America/Mexico_City": { zh: "墨西哥城", en: "Mexico City", alt: ["墨西哥", "mexico"] },
  "America/Sao_Paulo": { zh: "圣保罗", en: "Sao Paulo", alt: ["巴西", "brazil", "里约", "rio"] },
  "America/Argentina/Buenos_Aires": { zh: "布宜诺斯艾利斯", en: "Buenos Aires", alt: ["阿根廷", "argentina"] },
  "America/Bogota": { zh: "波哥大", en: "Bogota", alt: ["哥伦比亚", "colombia"] },
  "America/Lima": { zh: "利马", en: "Lima", alt: ["秘鲁", "peru"] },
  "Australia/Sydney": { zh: "悉尼", en: "Sydney", alt: ["澳大利亚", "australia", "堪培拉", "canberra"] },
  "Australia/Melbourne": { zh: "墨尔本", en: "Melbourne" },
  "Australia/Perth": { zh: "珀斯", en: "Perth" },
  "Australia/Brisbane": { zh: "布里斯班", en: "Brisbane" },
  "Pacific/Auckland": { zh: "奥克兰", en: "Auckland", alt: ["新西兰", "new zealand", "惠灵顿", "wellington"] },
  UTC: { zh: "协调世界时", en: "Coordinated Universal Time", alt: ["utc", "gmt", "世界时", "格林尼治", "greenwich"] },
};

export function zoneName(id: string, locale: string): string {
  const a = CITY_ALIASES[id];
  if (a) return locale.startsWith("zh") ? a.zh : a.en;
  const last = id.split("/").pop() ?? id;
  return last.replace(/_/g, " ");
}

const norm = (s: string) => s.toLowerCase().replace(/[_\s/-]+/g, " ").trim();

/** Search IANA ids and city names (both languages). Best matches first. */
export function searchZones(query: string, zones: string[] = listTimeZones(), limit = 30): string[] {
  const q = norm(query);
  if (!q) return zones.slice(0, limit);
  const scored: [number, string][] = [];
  const all = new Set([...zones, ...Object.keys(CITY_ALIASES)]);
  for (const id of all) {
    let score = 0;
    const idn = norm(id);
    const last = norm(id.split("/").pop() ?? id);
    const a = CITY_ALIASES[id];
    const names = a ? [a.zh, a.en, ...(a.alt ?? [])].map(norm) : [];
    if (idn === q || last === q || names.includes(q)) score = 100;
    else if (last.startsWith(q) || names.some((n) => n.startsWith(q))) score = 80;
    else if (names.some((n) => n.includes(q))) score = 60;
    else if (idn.includes(q)) score = 40;
    if (score) scored.push([score, id]);
  }
  scored.sort((x, y) => y[0] - x[0] || x[1].localeCompare(y[1]));
  return scored.slice(0, limit).map((s) => s[1]);
}

export interface ZoneRow {
  zone: string;
  ms: number;
  offsetMin: number;
  offset: string;
  date: string; // YYYY-MM-DD
  time: string; // HH:mm:ss
  weekday: number;
  /** Calendar-day difference from the source zone's date. */
  dayDiff: number;
}

const p2 = (n: number) => String(n).padStart(2, "0");

export function rowFor(ms: number, zone: string, sourceDate: { year: number; month: number; day: number }): ZoneRow {
  const p = zonedParts(ms, zone);
  const off = tzOffsetMinutes(ms, zone);
  const dayDiff = Math.round((Date.UTC(p.year, p.month - 1, p.day) - Date.UTC(sourceDate.year, sourceDate.month - 1, sourceDate.day)) / 86400000);
  return {
    zone,
    ms,
    offsetMin: off,
    offset: offsetLabel(off),
    date: `${p.year}-${p2(p.month)}-${p2(p.day)}`,
    time: `${p2(p.hour)}:${p2(p.minute)}:${p2(p.second)}`,
    weekday: p.weekday,
    dayDiff,
  };
}

export type ConvertResult = { ok: true; ms: number; source: ZoneRow; rows: ZoneRow[] } | { ok: false };

/** Convert a wall-clock date-time in `source` into every target zone (DST-correct through Intl). */
export function convertTime(dateTime: string, source: string, targets: string[]): ConvertResult {
  const p = parseLocalDateTime(dateTime);
  if (!p) return { ok: false };
  try {
    const ms = zonedToMs(p.y, p.mo, p.d, p.h, p.mi, p.s, source, p.ms);
    const sp = zonedParts(ms, source);
    const src = { year: sp.year, month: sp.month, day: sp.day };
    return { ok: true, ms, source: rowFor(ms, source, src), rows: targets.map((z) => rowFor(ms, z, src)) };
  } catch {
    return { ok: false };
  }
}

export const DEFAULT_TARGETS = ["Asia/Shanghai", "America/New_York", "Europe/London", "Asia/Tokyo", "America/Los_Angeles"];

export function dayDiffLabel(n: number, zh: boolean): string {
  if (n === 0) return "";
  const abs = Math.abs(n);
  const sign = n > 0 ? "+" : "-";
  return zh ? `${sign}${abs} 天` : `${sign}${abs} day${abs > 1 ? "s" : ""}`;
}
