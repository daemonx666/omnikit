import { ref, watch, type Ref } from "vue";

/**
 * A ref saved in localStorage under `omnikit.tool.<toolId>.<key>`, for tool options
 * (indent, units, last choice). Never use it for secrets; use secureLoad/secureSave.
 */
export function usePersisted<T>(toolId: string, key: string, initial: T): Ref<T> {
  const storageKey = `omnikit.tool.${toolId}.${key}`;
  let start = initial;
  try {
    const raw = localStorage.getItem(storageKey);
    if (raw !== null) start = JSON.parse(raw) as T;
  } catch {
    /* ignore corrupt value */
  }
  const r = ref(start) as Ref<T>;
  watch(r, (v) => localStorage.setItem(storageKey, JSON.stringify(v)), { deep: true });
  return r;
}
