<script setup lang="ts">
// One message bubble: user text (plain) or assistant markdown (sanitized, remote images blocked) with code-block copy.
import { computed, onMounted, ref } from "vue";
import { Browser } from "@wailsio/runtime";
import { aiErrorText, type AiError } from "../../toolkit/ai";
import { copyText } from "../../toolkit/clipboard";
import { loadMarkdown, type MarkdownLib } from "../text.markdown/render";
import { useToolI18n } from "../../toolkit/i18n";
import messages from "./messages";
import type { ChatMsg } from "./chatlogic";

const props = defineProps<{ msg: Pick<ChatMsg, "role" | "text" | "images" | "files" | "error" | "inputTokens" | "outputTokens">; streaming?: boolean }>();
const { t } = useToolI18n(messages);

let lib: Promise<MarkdownLib> | null = null;
const md = ref<MarkdownLib | null>(null);
onMounted(async () => {
  md.value = await (lib ??= loadMarkdown());
});

const copyLabel = computed(() => t("copy"));
const html = computed(() => {
  if (!md.value || props.msg.role !== "assistant") return "";
  const raw = md.value.render(props.msg.text, { remoteImages: false });
  // wrap code blocks with a copy button (static markup added after sanitizing)
  return raw.replace(/<pre>/g, `<div class="codebox"><button type="button" class="code-copy">${copyLabel.value}</button><pre>`).replace(/<\/pre>/g, "</pre></div>");
});

async function onClick(e: MouseEvent) {
  const target = e.target as HTMLElement;
  const btn = target.closest("button.code-copy") as HTMLButtonElement | null;
  if (btn) {
    const pre = btn.nextElementSibling;
    if (pre) {
      await copyText(pre.textContent ?? "");
      btn.textContent = t("copied");
      setTimeout(() => (btn.textContent = copyLabel.value), 1200);
    }
    return;
  }
  const a = target.closest("a");
  if (!a) return;
  e.preventDefault();
  const href = a.getAttribute("href") ?? "";
  if (/^https?:\/\//i.test(href)) void Browser.OpenURL(href).catch(() => window.open(href, "_blank", "noopener"));
}

const errorText = computed(() => (props.msg.error && props.msg.error !== "AI_CANCELLED" ? aiErrorText({ code: props.msg.error, message: "" } as AiError) : ""));
</script>

<template>
  <div class="bubble selectable" :class="msg.role" @click="onClick">
    <div v-if="msg.images?.length" class="imgs">
      <img v-for="(src, i) in msg.images" :key="i" :src="src" alt="" />
    </div>
    <div v-if="msg.files?.length" class="chips">
      <span v-for="(f, i) in msg.files" :key="i" class="chip" :title="f.name">📄 {{ f.name }}</span>
    </div>
    <template v-if="msg.role === 'user'">
      <p v-if="msg.text" class="plain">{{ msg.text }}</p>
    </template>
    <template v-else>
      <div v-if="md && msg.text" class="md-body" v-html="html" />
      <p v-else-if="msg.text" class="plain">{{ msg.text }}</p>
      <span v-if="streaming" class="caret" />
    </template>
    <p v-if="msg.error === 'AI_CANCELLED'" class="muted note">{{ t("stopped") }}</p>
    <p v-if="errorText" class="danger note">{{ errorText }}</p>
  </div>
</template>

<style scoped>
.bubble {
  line-height: 1.65;
  font-size: 13.5px;
  min-width: 0;
  word-break: break-word;
}
.bubble.user {
  background: var(--accent-soft);
  border-radius: 10px;
  padding: 8px 12px;
}
.plain {
  margin: 0;
  white-space: pre-wrap;
}
.imgs {
  display: flex;
  flex-wrap: wrap;
  gap: 6px;
  margin-bottom: 6px;
}
.imgs img {
  max-height: 120px;
  max-width: 200px;
  border-radius: 6px;
  border: 1px solid var(--line);
  object-fit: cover;
}
.chips {
  display: flex;
  flex-wrap: wrap;
  gap: 6px;
  margin-bottom: 6px;
}
.chip {
  max-width: 220px;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  font-size: 12px;
  padding: 1px 8px;
  border-radius: 10px;
  background: var(--soft);
  border: 1px solid var(--line);
}
.note {
  margin: 4px 0 0;
  font-size: 12px;
}
.caret {
  display: inline-block;
  width: 7px;
  height: 14px;
  vertical-align: text-bottom;
  background: var(--accent);
  animation: blink 1s steps(2) infinite;
}
@keyframes blink {
  50% {
    opacity: 0;
  }
}
.md-body :deep(> :first-child) {
  margin-top: 0;
}
.md-body :deep(> :last-child) {
  margin-bottom: 0;
}
.md-body :deep(p) {
  margin: 0 0 8px;
}
.md-body :deep(.codebox) {
  position: relative;
  margin: 8px 0;
}
.md-body :deep(.code-copy) {
  position: absolute;
  top: 6px;
  right: 6px;
  font-size: 11px;
  padding: 1px 8px;
  border-radius: 4px;
  border: 1px solid var(--line);
  background: var(--panel);
  color: var(--muted);
  cursor: pointer;
  opacity: 0;
  transition: opacity 0.12s;
}
.md-body :deep(.codebox:hover .code-copy),
.md-body :deep(.code-copy:focus) {
  opacity: 1;
}
.md-body :deep(pre) {
  margin: 0;
  background: var(--soft);
  padding: 10px 12px;
  border-radius: 6px;
  overflow: auto;
}
.md-body :deep(code) {
  font-family: var(--mono);
  font-size: 12px;
}
.md-body :deep(:not(pre) > code) {
  background: var(--soft);
  padding: 1px 5px;
  border-radius: 4px;
}
.md-body :deep(table) {
  border-collapse: collapse;
}
.md-body :deep(th),
.md-body :deep(td) {
  border: 1px solid var(--line);
  padding: 4px 8px;
}
.md-body :deep(blockquote) {
  margin: 8px 0;
  padding-left: 10px;
  border-left: 3px solid var(--line);
  color: var(--muted);
}
.md-body :deep(a) {
  color: var(--accent);
}
.md-body :deep(img) {
  max-width: 100%;
}
</style>
