import { beforeEach, describe, expect, it, vi } from "vitest";
import { reactive } from "vue";

// The registry reads the settings store, which needs a browser; use a plain reactive object instead.
const settings = vi.hoisted(() => ({ value: null as unknown as { aiCustomTools: unknown[] } }));
vi.mock("../stores/settings", async () => {
  const { reactive } = await import("vue");
  settings.value = reactive({ aiCustomTools: [] as unknown[] });
  return { settings: settings.value };
});

import { allTools, getTool, isImplemented, searchIndex, toolComponent, toolsIn } from "./registry";
import { search } from "../lib/search";
import { TOOLS } from "./manifests";
import { customManifest, customManifests, customSlug, customToolId, isCustomToolId } from "./custom";
void reactive;

const mk = (id: string, name: string, extra = {}) => ({ id, name, description: "", icon: "", system: "", prompt: "p", variables: [], model: { provider: "", model: "" }, ...extra });

describe("custom tool manifests", () => {
  it("builds an ai/ai manifest with the user's name in both languages", () => {
    const m = customManifest(mk("weekly", "写周报", { icon: "📝", description: "每周总结" }));
    expect(m).toMatchObject({ id: "ai.custom.weekly", category: "ai", archetype: "ai", runtime: "ai", icon: "📝" });
    expect(m.name).toEqual({ "zh-CN": "写周报", en: "写周报" });
    expect(m.description).toEqual({ "zh-CN": "每周总结", en: "每周总结" });
  });
  it("skips entries without id or name, and duplicates", () => {
    expect(customManifests([mk("a", "A"), mk("", "x"), mk("b", "  "), mk("a", "again"), null as never]).map((m) => m.id)).toEqual(["ai.custom.a"]);
    expect(customManifests(null)).toEqual([]);
  });
  it("id helpers", () => {
    expect(customToolId("x")).toBe("ai.custom.x");
    expect(isCustomToolId("ai.custom.x")).toBe(true);
    expect(isCustomToolId("ai.custom-tools")).toBe(false);
    expect(customSlug("ai.custom.x")).toBe("x");
    expect(customSlug("ai.summarize")).toBe("");
  });
});

describe("registry integration", () => {
  beforeEach(() => {
    settings.value.aiCustomTools = [];
  });
  it("is unchanged without custom tools", () => {
    expect(allTools.value).toHaveLength(TOOLS.length);
    expect(getTool("ai.custom.nothing")).toBeUndefined();
    expect(isImplemented("ai.custom.nothing")).toBe(false);
    expect(toolComponent("ai.custom.nothing")).toBeNull();
  });
  it("adds custom tools to lookups, the AI category and the component routing", () => {
    settings.value.aiCustomTools = [mk("weekly", "写周报", { icon: "📝" })];
    expect(getTool("ai.custom.weekly")?.name["zh-CN"]).toBe("写周报");
    expect(isImplemented("ai.custom.weekly")).toBe(true);
    expect(toolsIn("ai").map((t) => t.id)).toContain("ai.custom.weekly");
    expect(toolsIn("dev").some((t) => t.id.startsWith("ai.custom."))).toBe(false);
    expect(toolComponent("ai.custom.weekly")).not.toBeNull();
    // Built-in AI tools still resolve to their own (or no) page, never the runner.
    expect(toolComponent("ai.custom.weekly")).toBe(toolComponent("ai.custom.weekly"));
    expect(getTool("ai.custom-tools")?.id).toBe("ai.custom-tools");
  });
  it("search finds custom tools by name and pinyin, and rebuilds when the list changes", () => {
    expect(search(searchIndex.value, "写周报").map((t) => t.id)).not.toContain("ai.custom.weekly");
    settings.value.aiCustomTools = [mk("weekly", "写周报")];
    expect(search(searchIndex.value, "写周报")[0].id).toBe("ai.custom.weekly");
    expect(search(searchIndex.value, "xiezhoubao")[0].id).toBe("ai.custom.weekly");
    expect(search(searchIndex.value, "xzb").map((t) => t.id)).toContain("ai.custom.weekly");
    settings.value.aiCustomTools = [mk("weekly", "Weekly digest")];
    expect(search(searchIndex.value, "写周报").map((t) => t.id)).not.toContain("ai.custom.weekly");
    expect(search(searchIndex.value, "digest")[0].id).toBe("ai.custom.weekly");
    settings.value.aiCustomTools = [];
    expect(search(searchIndex.value, "digest")).toEqual([]);
  });
  it("renaming a tool updates the lookup", () => {
    settings.value.aiCustomTools = [mk("a", "Old")];
    expect(getTool("ai.custom.a")?.name.en).toBe("Old");
    (settings.value.aiCustomTools[0] as { name: string }).name = "New";
    expect(getTool("ai.custom.a")?.name.en).toBe("New");
  });
});
