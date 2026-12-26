<script setup lang="ts">
import { computed, onMounted, onBeforeUnmount, ref, nextTick } from "vue";
import { useRouter } from "vue-router";
import { lang, dialog, say } from "../store";
import { clipboard, dismissClipboard } from "../../stores/clipboard";
import { paletteOpen } from "../../stores/ui";
import { sendToTool, stageComparison } from "../../stores/handoff";
import { readText } from "../../tools/toolkit/clipboard";
import { locale } from "../../i18n/i18n";
import { getTool } from "../../tools/registry";
import { stageFiles } from "./openFiles";
import { intentFor, maxPaste, pairedTool } from "./intent";
import OpenFiles from "./OpenFiles.vue";
import ToolGlyph from "./ToolGlyph.vue";
import Icon from "../Icon.vue";
const router = useRouter(),
  draft = ref(""),
  left = ref(""),
  picking = ref(false),
  slot = ref<HTMLElement>();
const mod = navigator.platform.startsWith("Mac") ? "⌘" : "Ctrl";
const available = computed(() => !!clipboard.detection && !!clipboard.text && !left.value);
const value = computed(() => draft.value || (available.value ? clipboard.text : ""));
const info = computed(() => intentFor(value.value));
const kind = computed(
  () =>
    (
      ({
        json: "JSON",
        env: lang("环境变量", "Environment variables"),
        text: lang("文本", "Text"),
        lines: lang("多行文本", "Lines"),
        xml: "XML",
        sql: "SQL",
        cidr: "IPv4",
        logs: lang("日志", "Logs"),
        table: lang("表格", "Table"),
        cron: "Cron",
        timestamp: lang("时间戳", "Unix time"),
        color: lang("颜色", "Color"),
        base64: "Base64",
        url: "URL",
        jwt: "JWT",
      }) as Record<string, string>
    )[info.value.kind],
);
const tools = computed(() => info.value.tools.flatMap((id) => getTool(id) ?? []));
let disposed = false;
function clear() {
  draft.value = left.value = "";
  if (clipboard.detection) dismissClipboard();
}
function arm() {
  left.value = value.value;
  draft.value = "";
  if (clipboard.detection) dismissClipboard();
  void nextTick(() => slot.value?.focus({ preventScroll: true }));
}
async function openTool(id: string) {
  const input = value.value;
  if (clipboard.detection) dismissClipboard();
  if (!(await sendToTool(router, id, input)) && !disposed) say(lang("工具打开失败", "Could not open tool"));
}
async function accept(input: string) {
  if (!input) {
    say(lang("剪贴板中没有文本", "No text on the clipboard"));
    return;
  }
  if (input.length > maxPaste || new TextEncoder().encode(input).length > maxPaste) {
    say(lang("粘贴内容超过 2 MiB，请使用文件入口", "Paste up to 2 MiB, or open a file"));
    return;
  }
  if (left.value) {
    const target = pairedTool(left.value, input);
    const cleanup =
      target === "text.diff"
        ? stageComparison(left.value, input)
        : stageFiles(
            target,
            [left.value, input].map(
              (value, i) =>
                new File(
                  [value],
                  (i ? "after" : "before") + (target === "dev.env" ? ".env" : value.includes("\t") ? ".tsv" : ".csv"),
                  { type: "text/plain" },
                ),
            ),
          );
    if (clipboard.detection) dismissClipboard();
    try {
      if (!(await router.push("/tool/" + target))) {
        setTimeout(cleanup, 15000);
        return;
      }
    } catch {
      say(lang("无法打开对比工具", "Could not open comparison"));
    }
    cleanup();
    return;
  }
  draft.value = input;
  await nextTick();
  slot.value?.focus({ preventScroll: true });
}
async function paste() {
  if (picking.value) return;
  picking.value = true;
  try {
    const input = await readText();
    if (!disposed && !paletteOpen.value && !dialog.value) await accept(input);
  } catch {
    say(lang("请使用键盘粘贴文本", "Use the paste shortcut instead"));
  } finally {
    picking.value = false;
  }
}
function editable(target: EventTarget | null) {
  return (
    target instanceof HTMLElement &&
    (target.isContentEditable || !!target.closest("input,textarea,select,dialog,[role=dialog]"))
  );
}
function onPaste(e: ClipboardEvent) {
  if (e.defaultPrevented || paletteOpen.value || dialog.value || editable(e.target) || e.clipboardData?.files?.length)
    return;
  const input = e.clipboardData?.getData("text/plain");
  if (input) {
    e.preventDefault();
    void accept(input);
  }
}
function key(e: KeyboardEvent) {
  if (e.isComposing || e.defaultPrevented || paletteOpen.value || dialog.value || editable(e.target)) return;
  if (e.key === "Escape" && (left.value || value.value)) {
    e.preventDefault();
    clear();
  }
}
onMounted(() => {
  window.addEventListener("paste", onPaste);
  window.addEventListener("keydown", key);
});
onBeforeUnmount(() => {
  disposed = true;
  window.removeEventListener("paste", onPaste);
  window.removeEventListener("keydown", key);
});
</script>
<template>
  <div class="hub">
    <div class="bar">
      <button class="search-command" @click="paletteOpen = true">
        <Icon name="search" :size="20" /><span class="wb-clip">{{
          lang("搜索工具、笔记或任务", "Search tools, notes or tasks")
        }}</span>
        <kbd>{{ mod }} K</kbd>
      </button>
      <i />
      <button
        class="paste"
        :disabled="picking"
        @click="paste"
        :title="lang('粘贴文本并选择工具', 'Paste text and choose a tool') + ' · ' + mod + ' V'"
      >
        <Icon name="clipboard-paste" :size="17" />{{ left ? lang("粘贴右侧", "Paste right") : lang("粘贴", "Paste") }}
      </button>
      <OpenFiles />
    </div>
    <Transition name="suggest">
      <div
        v-if="value || left"
        class="options"
        tabindex="-1"
        ref="slot"
        role="region"
        :aria-label="lang('处理粘贴内容', 'Paste actions')"
        @keydown.enter.self.prevent="left ? paste() : openTool(tools[0].id)"
      >
        <div class="kind" aria-live="polite">
          <Icon :name="left ? 'columns-2' : 'clipboard-check'" :size="16" />
          <strong>{{ left ? lang("已设为左侧", "Left ready") : kind }}</strong>
          <small>{{ (left || value).length.toLocaleString() }} {{ lang("字符", "chars") }}</small>
        </div>
        <div v-if="left" class="compare-help">
          {{ lang("再粘贴一段文本即可对比", "Paste a second text to compare") }} <kbd>{{ mod }} V</kbd>
        </div>
        <template v-else>
          <button v-for="tool in tools.slice(0, 3)" :key="tool.id" @click="openTool(tool.id)">
            <ToolGlyph :id="tool.id" :size="21" />{{ tool.name[locale] }}
          </button>
          <button class="pair" @click="arm">
            <Icon name="columns-2" :size="15" />{{ lang("设为左侧", "Set as left") }}
          </button>
        </template>
        <button class="close" @click="clear" :title="lang('丢弃临时内容', 'Discard temporary input')">
          <Icon name="x" :size="15" />
        </button>
      </div>
    </Transition>
  </div>
</template>
<style scoped>
.hub {
  position: relative;
  z-index: 2;
}
.bar,
.bar button,
.bar :deep(.pick),
.options,
.kind,
.options button,
.compare-help {
  display: flex;
  align-items: center;
}
.bar {
  gap: 5px;
  padding: 7px 9px 7px 17px;
  border-radius: 15px;
  border: 1px solid color-mix(in srgb, var(--wb-edge) 80%, transparent);
  background: var(--panel);
  box-shadow:
    0 5px 15px #30230e08,
    0 1px 3px #16130409;
  transition:
    box-shadow 0.22s,
    border-color 0.22s;
}
.bar:hover,
.bar:focus-within {
  box-shadow:
    0 8px 24px #30230e0d,
    0 1px 3px #16130410;
  border-color: color-mix(in srgb, var(--muted) 46%, var(--line));
}
.bar .search-command {
  flex: 1;
  min-width: 0;
  gap: 12px;
  text-align: left;
  color: var(--muted);
  font-size: 14px;
  height: 38px;
}
.search-command kbd {
  margin-left: auto;
}
kbd {
  display: inline-block;
  border: 1px solid var(--line);
  border-radius: 6px;
  background: var(--bg);
  padding: 2px 7px;
  color: var(--muted);
  font: 500 12px/1.4 var(--mono);
  white-space: nowrap;
}
.bar i {
  height: 21px;
  width: 1px;
  background: var(--line);
  margin: 0 9px;
}
.bar .paste,
.bar :deep(.pick) {
  gap: 7px;
  padding: 8px 12px;
  font-size: 13px;
  border-radius: 9px;
  font-weight: 520;
}
.bar :deep(.pick) {
  background: var(--soft);
  color: var(--text);
}
.bar .paste:hover,
.bar :deep(.pick:hover) {
  color: var(--accent);
  background: var(--accent-soft);
}
.bar :deep(.pick span) {
  display: inline-flex;
}
.options {
  gap: 8px;
  flex-wrap: wrap;
  padding: 9px 3px 0;
  outline: none;
}
.options button {
  font-size: 12px;
  gap: 6px;
  padding: 5px 8px;
  border-radius: 8px;
  white-space: nowrap;
}
.options button:hover {
  background: var(--soft);
  color: var(--accent);
}
.options .pair {
  background: var(--accent-soft);
  color: var(--accent);
  padding: 6px 10px;
}
.kind {
  gap: 7px;
  padding-right: 11px;
  color: var(--muted);
  font-size: 12.5px;
  white-space: nowrap;
}
.kind strong {
  font-weight: 550;
  color: var(--text);
}
.compare-help {
  gap: 10px;
  font-size: 13px;
}
.options .close {
  margin-left: auto;
  color: var(--muted);
}
.suggest-enter-active,
.suggest-leave-active {
  transition:
    opacity 0.18s,
    transform 0.18s var(--ease);
}
.suggest-enter-from,
.suggest-leave-to {
  opacity: 0;
  transform: translateY(-5px);
}
@media (max-width: 1010px) {
  .bar .paste,
  .bar :deep(.pick) {
    padding: 7px 9px;
  }
  .options {
    gap: 3px;
  }
  .kind {
    padding-right: 4px;
  }
}
</style>
