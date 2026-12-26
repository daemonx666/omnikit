import { describe, expect, it } from "vitest";
import zhCN from "./locales/zh-CN.json";
import en from "./locales/en.json";
import { resolveLocale, translate } from "./i18n";
import { TOOLS } from "../tools/manifests";
import { CATEGORIES } from "../tools/categories";

describe("locale files", () => {
  it("have exactly the same keys", () => {
    expect(Object.keys(en).sort()).toEqual(Object.keys(zhCN).sort());
  });
  it("have no empty strings", () => {
    for (const [k, v] of [...Object.entries(en), ...Object.entries(zhCN)]) expect(v, k).not.toBe("");
  });
  it("use the same placeholders in both languages", () => {
    const ph = (s: string) => (s.match(/\{\w+\}/g) ?? []).sort();
    for (const k of Object.keys(en) as (keyof typeof en)[]) expect(ph(zhCN[k]), k).toEqual(ph(en[k]));
  });
  it("name every category", () => {
    for (const c of CATEGORIES) expect(Object.keys(en)).toContain(`category.${c.id}`);
  });
});

describe("tool manifests", () => {
  it("have 111 unique ids with both names", () => {
    expect(TOOLS).toHaveLength(111);
    expect(new Set(TOOLS.map((t) => t.id)).size).toBe(111);
    for (const t of TOOLS) {
      expect(t.name["zh-CN"], t.id).toBeTruthy();
      expect(t.name.en, t.id).toBeTruthy();
      expect(t.id.startsWith(t.category + "."), t.id).toBe(true);
    }
  });
});

describe("translate", () => {
  it("fills placeholders", () => {
    expect(translate("en", "home.categoryCount", { ready: 2, total: 5 })).toBe("2 ready · 5 tools");
  });
  it("resolves system locale from the WebView language", () => {
    expect(resolveLocale("system", "zh-Hans-CN")).toBe("zh-CN");
    expect(resolveLocale("system", "en-US")).toBe("en");
    expect(resolveLocale("system", "ja-JP")).toBe("en");
    expect(resolveLocale("zh-CN", "en-US")).toBe("zh-CN");
  });
});
