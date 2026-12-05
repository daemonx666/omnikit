import { computed, defineAsyncComponent, type Component } from "vue";
import { TOOLS } from "./manifests";
import type { CategoryId, ToolManifest } from "./types";
import { buildIndex } from "../lib/search";
import { settings } from "../stores/settings";
import { customManifests, isCustomToolId } from "./custom";

export { TOOLS };

/**
 * Tool pages are discovered automatically: a tool is implemented when
 * `impl/<tool id>/index.vue` exists. No central list to edit.
 */
const pages = import.meta.glob<{ default: Component }>("./impl/*/index.vue");
const IMPLEMENTED: Record<string, () => Promise<{ default: Component }>> = Object.fromEntries(
  Object.entries(pages).map(([path, load]) => [path.split("/")[2], load]),
);

const byId = new Map(TOOLS.map((t) => [t.id, t]));
const components = new Map<string, Component>();

/** Custom AI tools (Settings → aiCustomTools) as tools; rebuilt when the list changes. */
const customTools = computed(() => customManifests(settings.aiCustomTools));
/** Built-in tools followed by the user's custom AI tools. */
export const allTools = computed(() => [...TOOLS, ...customTools.value]);

export const getTool = (id: string): ToolManifest | undefined => byId.get(id) ?? (isCustomToolId(id) ? customTools.value.find((t) => t.id === id) : undefined);
export const isImplemented = (id: string) => id in IMPLEMENTED || (isCustomToolId(id) && !!getTool(id));
export const implementedIds = () => Object.keys(IMPLEMENTED);
export const toolsIn = (c: CategoryId) => allTools.value.filter((t) => t.category === c);

const customRunner = defineAsyncComponent(() => import("./impl/ai.custom-tools/Runner.vue"));

export function toolComponent(id: string): Component | null {
  if (isCustomToolId(id)) return getTool(id) ? customRunner : null;
  const loader = IMPLEMENTED[id];
  if (!loader) return null;
  if (!components.has(id)) components.set(id, defineAsyncComponent(loader));
  return components.get(id)!;
}

const baseIndex = buildIndex(TOOLS);
/** Search index over built-in and custom tools. Only the custom part is rebuilt when custom tools change. */
export const searchIndex = computed(() => [...baseIndex, ...buildIndex(customTools.value)]);
