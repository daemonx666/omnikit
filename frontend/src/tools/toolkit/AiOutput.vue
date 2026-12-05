<script setup lang="ts">
// Streamed AI answer: markdown (sanitized, remote images blocked) or plain text,
// with stop / regenerate / copy and the error with a link to settings.
import { computed, onMounted, ref } from "vue";
import { Browser } from "@wailsio/runtime";
import { defineMessages, useToolI18n } from "./i18n";
import { aiErrorText, needsSetup, type AiError, type Usage } from "./ai";
import CopyButton from "./CopyButton.vue";
import { loadMarkdown, type MarkdownLib } from "../impl/text.markdown/render";

const props = withDefaults(
  defineProps<{
    text: string;
    running?: boolean;
    error?: AiError | null;
    usage?: Usage | null;
    /** Render markdown (default) or show plain text. */
    markdown?: boolean;
    placeholder?: string;
    canRegenerate?: boolean;
  }>(),
  { running: false, error: null, usage: null, markdown: true, placeholder: "", canRegenerate: true },
);
const emit = defineEmits<{ stop: []; regenerate: [] }>();
const { t } = useToolI18n(
  defineMessages({
    "zh-CN": { stop: "停止", regenerate: "重新生成", thinking: "正在生成…", tokens: "输入 {in} · 输出 {out} tokens", settings: "打开 AI 设置" },
    en: { stop: "Stop", regenerate: "Regenerate", thinking: "Generating…", tokens: "{in} in · {out} out tokens", settings: "Open AI settings" },
  }),
);
const md = ref<MarkdownLib | null>(null);
onMounted(async () => {
  if (props.markdown) md.value = await loadMarkdown();
});
const html = computed(() => (md.value && props.markdown ? md.value.render(props.text, { remoteImages: false }) : ""));
function onClick(e: MouseEvent) {
  const a = (e.target as HTMLElement).closest("a");
  if (!a) return;
  e.preventDefault();
  const href = a.getAttribute("href") ?? "";
  if (/^https?:\/\//i.test(href)) void Browser.OpenURL(href).catch(() => window.open(href, "_blank", "noopener"));
}
</script>

<template>
  <div class="ai-out pane">
    <div class="ai-out-body selectable" @click="onClick">
      <p v-if="!text && running" class="muted">{{ t("thinking") }}</p>
      <p v-else-if="!text && !error" class="muted">{{ placeholder }}</p>
      <div v-else-if="markdown && md" class="md-body" v-html="html" />
      <pre v-else class="ai-plain">{{ text }}</pre>
      <p v-if="error" class="danger ai-err">
        {{ aiErrorText(error) }}
        <RouterLink v-if="needsSetup(error)" to="/settings/ai">{{ t("settings") }}</RouterLink>
      </p>
    </div>
    <div class="ai-out-bar">
      <small v-if="usage && (usage.inputTokens || usage.outputTokens)" class="muted">
        {{ t("tokens", { in: usage.inputTokens, out: usage.outputTokens }) }}
      </small>
      <span class="spacer" />
      <slot name="actions" />
      <button v-if="running" class="btn" @click="emit('stop')">{{ t("stop") }}</button>
      <button v-else-if="canRegenerate && (text || error)" class="btn" @click="emit('regenerate')">{{ t("regenerate") }}</button>
      <CopyButton v-if="text" :text="text" />
    </div>
  </div>
</template>

<style scoped>
.ai-out {
  display: flex;
  flex-direction: column;
  min-height: 0;
}
.ai-out-body {
  flex: 1;
  overflow: auto;
  padding: 12px 14px;
  line-height: 1.6;
}
.ai-out-body p {
  margin: 0 0 8px;
}
.ai-plain {
  margin: 0;
  white-space: pre-wrap;
  word-break: break-word;
  font: inherit;
}
.ai-err a {
  margin-left: 6px;
  color: var(--accent);
}
.ai-out-bar {
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 8px 10px;
  border-top: 1px solid var(--line);
}
.spacer {
  flex: 1;
}
.md-body :deep(pre) {
  background: var(--soft);
  padding: 10px 12px;
  border-radius: 6px;
  overflow: auto;
}
.md-body :deep(code) {
  font-family: var(--mono);
  font-size: 12px;
}
.md-body :deep(table) {
  border-collapse: collapse;
}
.md-body :deep(th),
.md-body :deep(td) {
  border: 1px solid var(--line);
  padding: 4px 8px;
}
</style>
