// Custom AI tools (settings.aiCustomTools) shown as ordinary tools: ids are
// "ai.custom.<slug>", names come from the user's text. Pure functions; the
// reactive list lives in registry.ts.
import type { AICustomTool } from "../../bindings/github.com/daemonx666/omnikit/internal/settings/models";
import type { ToolManifest } from "./types";

export const CUSTOM_PREFIX = "ai.custom.";
export const customToolId = (slug: string) => CUSTOM_PREFIX + slug;
export const isCustomToolId = (id: string) => id.startsWith(CUSTOM_PREFIX);
export const customSlug = (id: string) => (isCustomToolId(id) ? id.slice(CUSTOM_PREFIX.length) : "");

export function customManifest(t: AICustomTool): ToolManifest {
  const name = t.name.trim();
  const description = t.description?.trim();
  return {
    id: customToolId(t.id),
    category: "ai",
    name: { "zh-CN": name, en: name },
    description: description ? { "zh-CN": description, en: description } : undefined,
    keywords: ["custom", "自定义", "prompt", ...(description ? [description] : [])],
    icon: t.icon?.trim() || undefined,
    archetype: "ai",
    runtime: "ai",
  };
}

/** Manifests for the saved custom tools; entries without an id or name are skipped. */
export function customManifests(list: readonly AICustomTool[] | null | undefined): ToolManifest[] {
  const seen = new Set<string>();
  const out: ToolManifest[] = [];
  for (const t of list ?? []) {
    if (!t?.id || !t.name?.trim() || seen.has(t.id)) continue;
    seen.add(t.id);
    out.push(customManifest(t));
  }
  return out;
}
