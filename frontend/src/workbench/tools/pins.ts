import { ref, watch } from "vue";
const key = "omnikit.workbench.pinnedTools";
function load(): string[] {
  try {
    const v = JSON.parse(localStorage.getItem(key) ?? "[]");
    return Array.isArray(v) ? v.filter((x) => typeof x === "string") : [];
  } catch {
    return [];
  }
}
export const pinnedTools = ref<string[]>(load());
watch(pinnedTools, (v) => localStorage.setItem(key, JSON.stringify(v)), { deep: true });
export function togglePinned(id: string): void {
  pinnedTools.value = pinnedTools.value.includes(id) ? pinnedTools.value.filter((x) => x !== id) : [...pinnedTools.value, id];
}
