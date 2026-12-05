import { ref } from "vue";

/** Text handed to a tool when it opens (from clipboard detection). Consumed once. */
export const pendingInput = ref<{ toolId: string; text: string } | null>(null);

export function takePendingInput(toolId: string): string | null {
  const p = pendingInput.value;
  if (!p || p.toolId !== toolId) return null;
  pendingInput.value = null;
  return p.text;
}
