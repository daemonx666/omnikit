import tsv from "./cities.tsv?raw";

export interface City {
  name: string;
  en?: string;
  region?: string;
  country: string;
  countryCode?: string;
  latitude: number;
  longitude: number;
}
export interface Observation {
  temperature: number;
  code: number;
  wind: number;
  time: string;
  timezone: string;
  day: boolean;
}
export interface Snapshot {
  location: string;
  received: number;
  current: Observation;
}

export const refreshAfter = 15 * 60 * 1000;
export const cityKey = (c: City) => c.latitude.toFixed(4) + "," + c.longitude.toFixed(4);
export const cityName = (c: City, zh: boolean) => (zh || !c.en ? c.name : c.en);
export function isCity(value: unknown): value is City {
  const c = value as City | null;
  return (
    !!c &&
    typeof c.name === "string" &&
    !!c.name.trim() &&
    Number.isFinite(c.latitude) &&
    Math.abs(c.latitude) <= 90 &&
    Number.isFinite(c.longitude) &&
    Math.abs(c.longitude) <= 180
  );
}
export function isObservation(value: unknown): value is Observation {
  const w = value as Observation | null;
  return (
    !!w &&
    Number.isFinite(w.temperature) &&
    Number.isInteger(w.code) &&
    Number.isFinite(w.wind) &&
    w.wind >= 0 &&
    typeof w.day === "boolean" &&
    !!w.timezone &&
    typeof w.timezone === "string" &&
    typeof w.time === "string" &&
    /^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}$/.test(w.time) &&
    Number.isFinite(Date.parse(w.time + "Z"))
  );
}
export function cachedWeather(city: City | null, data: unknown, now = Date.now()): Snapshot | null {
  const entry = data as Snapshot | null;
  if (
    !city ||
    !entry ||
    entry.location !== cityKey(city) ||
    !isObservation(entry.current) ||
    !Number.isFinite(entry.received) ||
    entry.received <= 0 ||
    entry.received > now + 60000
  )
    return null;
  return entry;
}

function fold(text: string) {
  return text
    .trim()
    .toLowerCase()
    .normalize("NFD")
    .replace(/[\u0300-\u036f\s'’.-]/g, "")
    .replace(/市$/u, "");
}
const featured = ["北京", "上海", "广州", "深圳", "杭州", "成都", "重庆", "武汉"];
type Indexed = { city: City; keys: string[] };
let index: Indexed[] | undefined;
function getIndex() {
  if (index) return index;
  index = [];
  for (const row of tsv.split(/\r?\n/)) {
    if (!row || row.startsWith("#")) continue;
    const [name, en, countryCode, region, lat, lon, aliases = ""] = row.split("\t");
    const city = { name, en, countryCode, region, country: "", latitude: Number(lat), longitude: Number(lon) };
    if (!isCity(city)) continue;
    const qualified = region && region !== name ? [region + name, region + "省" + name] : [];
    const keys = Array.from(new Set([name, en, ...qualified, ...aliases.split(" ")].map(fold).filter(Boolean)));
    index.push({ city, keys });
  }
  return index;
}

export function matchCities(query: string, limit = 8): City[] {
  const needle = fold(query);
  const all = getIndex();
  if (!needle)
    return query.trim()
      ? []
      : featured
          .map((name) => all.find((x) => x.city.name === name)?.city)
          .filter(isCity)
          .slice(0, limit);
  const exact: City[] = [],
    prefix: City[] = [];
  for (const row of all) {
    if (row.keys.includes(needle)) exact.push(row.city);
    else if (row.keys.some((key) => key.startsWith(needle))) prefix.push(row.city);
  }
  return [...exact, ...prefix].slice(0, limit);
}

const regionNames = new Map<string, Intl.DisplayNames>();
export function subtitle(c: City, zh: boolean) {
  let country = c.country || "";
  if (c.countryCode) {
    try {
      const tag = zh ? "zh-CN" : "en";
      if (!regionNames.has(tag)) regionNames.set(tag, new Intl.DisplayNames(tag, { type: "region" }));
      country = regionNames.get(tag)?.of(c.countryCode) || country;
    } catch {
      country ||= c.countryCode;
    }
  }
  const region = zh || !c.en ? c.region : "";
  const name = cityName(c, zh);
  return Array.from(new Set([region, country].filter((x) => x && x !== name))).join(" · ") || (zh ? c.en : c.name) || "";
}
export function condition(w: Observation, zh: boolean) {
  const icon = (name: string, cn: string, en: string) => ({ name, label: zh ? cn : en });
  const c = w.code;
  if (c === 0) return icon(w.day ? "sun" : "moon", "晴", "Clear");
  if (c === 1 || c === 2) return icon(w.day ? "cloud-sun" : "cloud-moon", "多云", "Partly cloudy");
  if (c === 3) return icon("cloud", "阴", "Overcast");
  if (c === 45 || c === 48) return icon("cloud-fog", "雾", "Fog");
  if (c >= 51 && c <= 57) return icon("cloud-rain", "毛毛雨", "Drizzle");
  if (c >= 61 && c <= 67) return icon("cloud-rain", "雨", "Rain");
  if ((c >= 71 && c <= 77) || c === 85 || c === 86) return icon("cloud-snow", "雪", "Snow");
  if (c >= 80 && c <= 82) return icon("cloud-rain", "阵雨", "Showers");
  if (c === 95 || c === 96 || c === 99) return icon("cloud-lightning", "雷雨", "Thunderstorms");
  return icon("cloud", "天气", "Weather");
}

// Check cancellation by sequence as well as coordinates. Two quick requests
// for the same city can complete in reverse order.
export function latestOnly() {
  let generation = 0;
  return {
    begin() {
      const ticket = ++generation;
      return () => ticket === generation;
    },
    cancel() {
      generation++;
    },
  };
}
