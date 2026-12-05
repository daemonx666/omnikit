<script setup lang="ts">
import { computed, ref } from "vue";
import { useRouter } from "vue-router";
import { useToolI18n } from "../../toolkit/i18n";
import { detect, type DetectedKind } from "../../../lib/detect";
import { getTool } from "../../registry";
import { settings } from "../../../stores/settings";
import { pendingInput } from "../../../stores/handoff";
import messages from "./messages";

const { t, locale } = useToolI18n(messages);
const router = useRouter();
const sample = ref("");
const result = computed(() => detect(sample.value));
const tool = computed(() => (result.value ? getTool(result.value.toolId) : undefined));
const KINDS: { kind: DetectedKind; example: string; toolId: string }[] = [
  { kind: "json", example: '{"a":1}', toolId: "dev.json-format" },
  { kind: "jwt", example: "eyJhbGciOi…", toolId: "dev.jwt" },
  { kind: "timestamp", example: "1764900000", toolId: "dev.timestamp" },
  { kind: "url", example: "https://example.com/?q=1", toolId: "dev.url" },
  { kind: "color", example: "#2f6bff", toolId: "design.color-convert" },
  { kind: "base64", example: "aGVsbG8gT21uaUtpdA==", toolId: "dev.base64" },
];
const kindLabel = (k: DetectedKind) => t(`kind_${k}` as const);
function open() {
  if (!result.value) return;
  pendingInput.value = { toolId: result.value.toolId, text: sample.value };
  router.push(`/tool/${result.value.toolId}`);
}
</script>

<template>
  <div class="tool-page scroll">
    <p class="muted intro">{{ t("intro") }}</p>
    <label class="check"><input v-model="settings.clipboardDetect" type="checkbox" /> {{ t("enabled") }}</label>
    <div class="pane">
      <div class="pane-head">{{ t("tryLabel") }}</div>
      <textarea v-model="sample" class="try mono" spellcheck="false" :placeholder="t('placeholder')" />
      <div class="result">
        <template v-if="result && tool">
          <span class="ok">✓ {{ t("detected", { kind: kindLabel(result.kind), tool: tool.name[locale] }) }}</span>
          <button class="btn primary" @click="open">{{ t("open", { tool: tool.name[locale] }) }}</button>
        </template>
        <span v-else-if="sample.trim()" class="muted">{{ t("none") }}</span>
      </div>
    </div>
    <div class="pane">
      <div class="pane-head">{{ t("supported") }}</div>
      <table class="data">
        <tbody>
          <tr v-for="k in KINDS" :key="k.kind">
            <td>{{ kindLabel(k.kind) }}</td>
            <td class="mono muted">{{ k.example }}</td>
            <td>→ {{ getTool(k.toolId)?.name[locale] }}</td>
          </tr>
        </tbody>
      </table>
    </div>
  </div>
</template>

<style scoped>
.intro {
  margin: 0;
}
.try {
  height: 90px;
  border: 0;
  background: transparent;
  resize: none;
  outline: none;
  padding: 10px 12px;
  font-size: 12.5px;
}
.result {
  display: flex;
  align-items: center;
  gap: 10px;
  min-height: 40px;
  padding: 6px 12px;
  border-top: 1px solid var(--line);
}
</style>
