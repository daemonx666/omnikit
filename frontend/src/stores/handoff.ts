import { shallowRef, type InjectionKey, type ShallowRef } from "vue";
import type { Router } from "vue-router";

/** Text handed to a tool when it opens (from clipboard detection). Consumed once. */
export const pendingInput = shallowRef<{ toolId: string; text: string } | null>(null);

let transferSequence = 0;
let targetTimer: ReturnType<typeof setTimeout> | undefined;

// Each navigation owns a single use transfer. A late cancellation must never clear
// a newer handoff, even when the user sends the same contents twice.
export async function sendToTool(
  router: Pick<Router, "push" | "currentRoute">,
  toolId: string,
  text: string,
): Promise<boolean> {
  clearTimeout(targetTimer);
  const seq = ++transferSequence;
  pendingInput.value = { toolId, text };
  comparison = null;
  const clear = () => {
    if (transferSequence === seq) pendingInput.value = null;
  };
  const path = "/tool/" + encodeURIComponent(toolId);
  try {
    const failed = await router.push(
      router.currentRoute.value.path === path ? { path, query: { transfer: String(seq) } } : path,
    );
    if (failed || router.currentRoute.value.path !== path) {
      clear();
      return false;
    }
    if (seq === transferSequence && pendingInput.value) targetTimer = setTimeout(clear, 15000);
    return true;
  } catch {
    clear();
    return false;
  }
}

export function takePendingInput(toolId: string): string | null {
  const p = pendingInput.value;
  if (!p || p.toolId !== toolId) return null;
  clearTimeout(targetTimer);
  pendingInput.value = null;
  return p.text;
}

// Volatile transfers only. The source view owns its output until it unmounts.
export const outputChannel: InjectionKey<ShallowRef<(() => string) | null>> = Symbol("tool-output");
export const textTargets = [
  "text.diff",
  "data.clean",
  "text.batch",
  "dev.env",
  "data.json-query",
  "dev.json-format",
  "dev.json-convert",
  "dev.log-viewer",
  "dev.escape",
  "data.table-diff",
  "text.list-compare",
  "dev.cron",
  "dev.cidr",
  "utilities.qr",
  "dev.base64",
  "dev.url",
  "dev.sql-format",
  "dev.code-format",
  "dev.xml-format",
  "text.find-replace",
  "text.counter",
  "text.cjk-spacing",
  "text.zh-convert",
  "text.markdown",
  "ai.chat",
  "ai.summarize",
  "ai.translate",
];
let comparison: { left: string; right: string } | null = null;
export function stageComparison(left: string, right: string) {
  clearTimeout(targetTimer);
  const seq = ++transferSequence;
  comparison = { left, right };
  pendingInput.value = null;
  return () => {
    if (seq === transferSequence) comparison = null;
  };
}
export const hasComparison = () => comparison !== null;
export function takeComparison() {
  const pair = comparison;
  comparison = null;
  return pair;
}
