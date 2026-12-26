import { isInApp } from "../../stores/settings";
import { call } from "./api";
import { isCity, isObservation, type City, type Observation } from "./weather";

// The browser preview has no Wails bridge. Keep it on the same two fixed
// providers as the desktop client and never include the query in a UI error.
async function request(path: string, options: Record<string, string>) {
  const controller = new AbortController();
  const timer = setTimeout(() => controller.abort(), 8000);
  try {
    const res = await fetch(path + "?" + new URLSearchParams(options), {
      signal: controller.signal,
      credentials: "omit",
      redirect: "error",
      referrerPolicy: "no-referrer",
    });
    if (res.status === 429) throw Error("WEATHER_RATE_LIMIT");
    if (!res.ok) throw Error("WEATHER_UNAVAILABLE");
    return await res.json();
  } catch (error) {
    if (controller.signal.aborted) throw Error("WEATHER_TIMEOUT");
    throw error;
  } finally {
    clearTimeout(timer);
  }
}

export async function findMore(query: string, zh: boolean): Promise<City[]> {
  if (isInApp()) return ((await call<City[]>("Cities", query)) ?? []).filter(isCity);
  const result = await request("https://geocoding-api.open-meteo.com/v1/search", {
    name: query,
    language: zh ? "zh" : "en",
    count: "12",
  });
  if (result?.error) throw Error("WEATHER_INVALID_DATA");
  return (result?.results ?? []).filter(isCity).map((item: City & { admin1?: string; country_code?: string }) => ({
    ...item,
    region: item.admin1,
    countryCode: item.country_code,
  }));
}

export async function getWeather(c: City): Promise<Observation> {
  let value: Observation;
  if (isInApp()) {
    value = await call<Observation>("Weather", c.latitude, c.longitude);
  } else {
    const result = await request("https://api.open-meteo.com/v1/forecast", {
      latitude: c.latitude.toFixed(5),
      longitude: c.longitude.toFixed(5),
      timezone: "auto",
      current: "temperature_2m,weather_code,wind_speed_10m,is_day",
    });
    const v = result?.current;
    if (!v || (v.is_day !== 0 && v.is_day !== 1)) throw Error("WEATHER_INVALID_DATA");
    value = {
      temperature: v.temperature_2m,
      code: v.weather_code,
      wind: v.wind_speed_10m,
      day: v.is_day === 1,
      time: v.time,
      timezone: result.timezone,
    };
  }
  if (!isObservation(value)) throw Error("WEATHER_INVALID_DATA");
  return value;
}
