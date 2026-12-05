<script setup lang="ts">
import { computed } from "vue";
import { useRouter } from "vue-router";
import type { Detection } from "../lib/detect";
import { getTool } from "../tools/registry";
import { useI18n, type MessageKey } from "../i18n/i18n";
import { pendingInput } from "../stores/handoff";

const props = defineProps<{ detection: Detection; text: string }>();
const emit = defineEmits<{ dismiss: [] }>();
const router = useRouter();
const { t, locale } = useI18n();
const tool = computed(() => getTool(props.detection.toolId));
const preview = computed(() => props.text.trim().replace(/\s+/g, " ").slice(0, 80));

function open() {
  pendingInput.value = { toolId: props.detection.toolId, text: props.text };
  emit("dismiss");
  router.push(`/tool/${props.detection.toolId}`);
}
</script>

<template>
  <div v-if="tool" class="suggest">
    <span>📋 {{ t(`clipboard.${detection.kind}` as MessageKey) }}</span>
    <code class="selectable">{{ preview }}</code>
    <span class="spacer" />
    <button class="icon-btn" @click="emit('dismiss')">{{ t("clipboard.dismiss") }}</button>
    <button class="btn primary" @click="open">{{ t("clipboard.open", { tool: tool.name[locale] }) }} ↵</button>
  </div>
</template>

<style scoped>
.suggest {
  display: flex;
  align-items: center;
  gap: 10px;
  background: var(--accent-soft);
  border-radius: var(--radius);
  padding: 7px 8px 7px 12px;
  margin-bottom: 14px;
}
code {
  font: 12px var(--mono);
  background: var(--panel);
  padding: 1px 6px;
  border-radius: 4px;
  min-width: 0;
  overflow: hidden;
  white-space: nowrap;
  text-overflow: ellipsis;
}
</style>
