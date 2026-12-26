import { describe, expect, it } from "vitest";
import { TOOLS } from "./manifests";
import type { ToolMessages } from "./toolkit/i18n";

const pages = import.meta.glob("./impl/*/index.vue");
const messages = import.meta.glob<{ default: ToolMessages }>("./impl/*/messages.ts", { eager: true });
const folder = (p: string) => p.split("/")[2];
const ids = new Set(TOOLS.map((t) => t.id));

describe("tool implementations", () => {
  it("live in folders named after a manifest id", () => {
    for (const p of Object.keys(pages)) expect(ids.has(folder(p)), p).toBe(true);
  });
  it("exposes a page for every registered tool", () => {
    const implemented = new Set(Object.keys(pages).map(folder));
    for (const id of ids) expect(implemented.has(id), id).toBe(true);
  });
  it("each have a messages.ts", () => {
    const withMessages = new Set(Object.keys(messages).map(folder));
    for (const p of Object.keys(pages)) expect(withMessages.has(folder(p)), folder(p)).toBe(true);
  });
  for (const [p, mod] of Object.entries(messages)) {
    const m = mod.default;
    it(`${folder(p)} has matching zh-CN and en messages`, () => {
      expect(Object.keys(m.en).sort()).toEqual(Object.keys(m["zh-CN"]).sort());
      const ph = (s: string) => (s.match(/\{\w+\}/g) ?? []).sort();
      for (const k of Object.keys(m.en)) {
        expect(m.en[k], k).not.toBe("");
        expect(m["zh-CN"][k], k).not.toBe("");
        expect(ph(m["zh-CN"][k]), k).toEqual(ph(m.en[k]));
      }
    });
  }
});
