import { describe, expect, it } from "vitest";
import { matchCities, cityName, cityKey, cachedWeather, condition, isObservation, latestOnly, subtitle } from "./weather";

describe("weather city picker", () => {
  it("returns a Beijing option for incomplete, Chinese, pinyin and localized forms without a network request", () => {
    for (const q of ["北", "北京", "北京市", "  BEI Jing  ", "Běijīng"]) {
      const beijing = matchCities(q)[0];
      expect(beijing?.name, q).toBe("北京");
      expect(cityName(beijing, false)).toBe("Beijing");
      expect(beijing.latitude).toBeCloseTo(39.91, 1);
      expect(beijing.longitude).toBeCloseTo(116.4, 1);
    }
    expect(matchCities("廣州")[0]?.name).toBe("广州");
    expect(matchCities("西安市")[0]?.name).toBe("西安");
    expect(matchCities("xian")[0]?.name).toBe("西安");
    expect(matchCities("shanghai")[0]?.name).toBe("上海");
    expect(matchCities("杭州市")[0]?.name).toBe("杭州");
  });
  it("ranks exact names ahead of prefixes and disambiguates by province", () => {
    const options = matchCities("Suzhou");
    expect(options.slice(0, 2).map((x) => x.name)).toEqual(["苏州", "宿州"]);
    expect(subtitle(options[0], true)).toContain("江苏");
    expect(subtitle(options[1], true)).toContain("安徽");
    expect(matchCities("江苏省苏州市")[0]?.name).toBe("苏州");
    expect(matchCities("")).toHaveLength(8);
    expect(matchCities("未知测试地点1234")).toEqual([]);
    expect(matchCities("Bei", 2).length).toBeLessThanOrEqual(2);
  });
  it("accepts zero degrees and calm wind but never displays an incomplete or wrong-city reading", () => {
    const a = matchCities("北京")[0],
      b = matchCities("成都")[0];
    const current = { temperature: 0, code: 0, wind: 0, time: "2026-12-27T01:15", timezone: "Asia/Shanghai", day: false };
    const snapshot = { location: cityKey(a), current, received: 4000 };
    expect(cachedWeather(a, snapshot, 9000)).toEqual(snapshot);
    expect(cachedWeather(b, snapshot, 9000)).toBeNull();
    expect(cachedWeather(a, current, 9000)).toBeNull();
    expect(cachedWeather(a, { ...snapshot, received: 900000 }, 100)).toBeNull();
    expect(isObservation({ ...current, temperature: null })).toBe(false);
    expect(isObservation({ ...current, time: "2026-18-99T72:62" })).toBe(false);
    expect(condition(current, true)).toMatchObject({ name: "moon", label: "晴" });
    expect(condition({ ...current, code: 61 }, false).name).toBe("cloud-rain");
  });
  it("ignores a late previous lookup, a second refresh and a response after disable", () => {
    const requests = latestOnly(),
      one = requests.begin(),
      two = requests.begin();
    expect(one()).toBe(false);
    expect(two()).toBe(true);
    requests.cancel();
    expect(two()).toBe(false);
  });
});
