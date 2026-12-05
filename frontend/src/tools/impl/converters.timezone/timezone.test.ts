import { describe, expect, it } from "vitest";
import { convertTime, dayDiffLabel, searchZones, zoneName } from "./timezone";

describe("timezone convert", () => {
  it("converts across DST start (New York 2024-03-10)", () => {
    const r = convertTime("2024-03-10T12:00:00", "America/New_York", ["Asia/Shanghai", "Europe/London"]);
    if (!r.ok) throw new Error("fail");
    expect(r.source.offset).toBe("UTC-4");
    expect(r.rows[0].date).toBe("2024-03-11");
    expect(r.rows[0].time).toBe("00:00:00");
    expect(r.rows[0].dayDiff).toBe(1);
    expect(r.rows[1].time).toBe("16:00:00");
    expect(r.rows[1].offset).toBe("UTC");
  });
  it("converts in winter and shows day differences", () => {
    const r = convertTime("2024-01-15 09:00", "Asia/Shanghai", ["Europe/London", "America/Los_Angeles", "Asia/Kolkata", "Pacific/Auckland"]);
    if (!r.ok) throw new Error("fail");
    expect(r.rows[0].time).toBe("01:00:00");
    expect(r.rows[0].dayDiff).toBe(0);
    expect(r.rows[1].date).toBe("2024-01-14");
    expect(r.rows[1].time).toBe("17:00:00");
    expect(r.rows[1].dayDiff).toBe(-1);
    expect(r.rows[2].time).toBe("06:30:00");
    expect(r.rows[2].offset).toBe("UTC+5:30");
    expect(r.rows[3].time).toBe("14:00:00");
  });
  it("is DST-correct in summer", () => {
    const r = convertTime("2024-07-01T12:00:00", "Europe/London", ["America/New_York"]);
    if (!r.ok) throw new Error("fail");
    expect(r.rows[0].time).toBe("07:00:00");
    expect(r.source.offset).toBe("UTC+1");
  });
  it("rejects invalid input", () => {
    expect(convertTime("nonsense", "UTC", []).ok).toBe(false);
    expect(convertTime("2023-02-30T10:00", "UTC", []).ok).toBe(false);
  });
  it("labels day differences", () => {
    expect(dayDiffLabel(1, true)).toBe("+1 天");
    expect(dayDiffLabel(-2, false)).toBe("-2 days");
    expect(dayDiffLabel(0, false)).toBe("");
  });
});

describe("timezone search", () => {
  it("finds by IANA id", () => {
    expect(searchZones("Asia/Shan")[0]).toBe("Asia/Shanghai");
    expect(searchZones("new_york")[0]).toBe("America/New_York");
    expect(searchZones("los angeles")[0]).toBe("America/Los_Angeles");
  });
  it("finds by Chinese city names", () => {
    const expected: Record<string, string> = {
      北京: "Asia/Shanghai",
      上海: "Asia/Shanghai",
      东京: "Asia/Tokyo",
      纽约: "America/New_York",
      伦敦: "Europe/London",
      洛杉矶: "America/Los_Angeles",
      悉尼: "Australia/Sydney",
      新加坡: "Asia/Singapore",
      香港: "Asia/Hong_Kong",
      台北: "Asia/Taipei",
      巴黎: "Europe/Paris",
      柏林: "Europe/Berlin",
      迪拜: "Asia/Dubai",
    };
    for (const [q, id] of Object.entries(expected)) expect(searchZones(q)[0], q).toBe(id);
  });
  it("finds by English city names and shows friendly names", () => {
    expect(searchZones("tokyo")[0]).toBe("Asia/Tokyo");
    expect(searchZones("dubai")[0]).toBe("Asia/Dubai");
    expect(zoneName("Asia/Tokyo", "zh-CN")).toBe("东京");
    expect(zoneName("Asia/Tokyo", "en")).toBe("Tokyo");
    expect(zoneName("America/Argentina/Salta", "en")).toBe("Salta");
  });
  it("returns nothing for gibberish", () => {
    expect(searchZones("zzzzqqq")).toEqual([]);
  });
});
