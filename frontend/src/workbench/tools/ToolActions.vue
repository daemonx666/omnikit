<script setup lang="ts">
import { computed, ref, inject, watch, onMounted, onBeforeUnmount } from "vue";
import { useRouter } from "vue-router";
import { settings } from "../../stores/settings";
import { sendToTool, outputChannel, textTargets as targets } from "../../stores/handoff";
import { allTools } from "../../tools/registry";
import { acceleratorFromEvent, shortcutFeedbackText, useShortcutBindings } from "../../tools/toolkit/desktop";
import { copyText } from "../../tools/toolkit/clipboard";
import { useI18n } from "../../i18n/i18n";
import Icon from "../Icon.vue";
import { capture } from "../store";
import { presetDefaults, readPreset, applyPreset } from "./presets";
const activeOutput = inject(outputChannel)!;
const props = defineProps<{ toolId: string }>();
const { locale } = useI18n();
const zh = () => locale.value !== "en";
const t = (a: string, b: string) => (zh() ? a : b);
const router = useRouter();
const shortcuts = useShortcutBindings();
const shortcutId = computed(() => "tool:" + props.toolId);
const shortcutState = computed(() => shortcuts.statusFor(shortcutId.value));
const shortcutBusy = computed(() => ["pending", "restoring"].includes(shortcutState.value?.kind ?? ""));
const shortcutNote = computed(() => shortcutFeedbackText(
  shortcutState.value, zh(), !!settings.shortcuts?.[shortcutId.value],
));
const open = ref(false),
  message = ref(""),
  destination = ref("dev.json-format");

const holder = ref<HTMLElement>();
function outside(e: Event) {
  if (open.value && !holder.value?.contains(e.target as Node)) open.value = false;
}
onMounted(() => document.addEventListener("pointerdown", outside));
onBeforeUnmount(() => document.removeEventListener("pointerdown", outside));
const supported = computed(() => !!presetDefaults[props.toolId]);
const presetKey = computed(() => `omnikit.workbench.preset.${props.toolId}`);
const hasPreset = ref(false);
function refresh() {
  hasPreset.value = !!localStorage.getItem(presetKey.value);
  message.value = "";
  if (destination.value === props.toolId) destination.value = targets.find((id) => id !== props.toolId) ?? "";
}
watch(() => props.toolId, refresh, { immediate: true });
function savePreset() {
  const values = readPreset(props.toolId, localStorage);
  if (!values) return;
  localStorage.setItem(presetKey.value, JSON.stringify(values));
  refresh();
  message.value = t("已保存参数", "Preset saved");
}
function restore() {
  try {
    const values = JSON.parse(localStorage.getItem(presetKey.value) ?? "null");
    if (!values || !supported.value) throw Error("No preset");
    applyPreset(props.toolId, values, localStorage);
    message.value = t("已恢复参数，下次打开该工具时生效", "Preset restored; reopen the tool to apply");
  } catch (e) {
    message.value = String(e);
  }
}
function output() {
  return activeOutput.value?.() ?? "";
}
async function copy() {
  const text = output();
  if (!text) {
    message.value = t("当前工具没有可读取的文本结果", "No readable text result in this tool");
    return;
  }
  try {
    await copyText(text);
    message.value = t("已复制", "Copied");
  } catch (e) {
    message.value = String(e);
  }
}
async function note() {
  const text = output();
  if (!text) {
    message.value = t("当前工具没有可读取的文本结果", "No readable text result in this tool");
    return;
  }
  try {
    await capture("note", allTools.value.find((x) => x.id === props.toolId)?.name[locale.value] ?? props.toolId, text);
    message.value = t("已保存笔记", "Note saved");
  } catch (e) {
    message.value = String(e);
  }
}
function send() {
  const text = output();
  if (!text) {
    message.value = t("当前工具没有可读取的文本结果", "No readable text result in this tool");
    return;
  }
  if (destination.value === props.toolId) {
    message.value = t("请选择其他工具", "Choose another tool");
    return;
  }
  void sendToTool(router, destination.value, text);
  open.value = false;
}
function shortcut(e: KeyboardEvent) {
  if (e.key === "Tab") return;
  e.preventDefault();
  e.stopPropagation();
  if (e.key === "Escape") {
    (e.target as HTMLElement).blur();
    return;
  }
  const key = shortcutId.value;
  if ((e.key === "Backspace" || e.key === "Delete") && !e.metaKey && !e.ctrlKey && !e.altKey) {
    shortcuts.setShortcut(key, "");
    message.value = "";
    (e.target as HTMLElement).blur();
    return;
  }
  const acc = acceleratorFromEvent(e);
  if (acc === "") return;
  if (acc === null) {
    message.value = t("请使用修饰键组合", "Use a modifier key");
    return;
  }
  const conflict = shortcuts.setShortcut(key, acc);
  if (conflict) {
    message.value = t("快捷键已被使用：", "Shortcut already used: ") + conflict;
    return;
  }
  message.value = "";
  (e.target as HTMLElement).blur();
}
function retryShortcut() {
  const retry = shortcutState.value?.retry;
  if (retry === undefined) return;
  const conflict = shortcuts.setShortcut(shortcutId.value, retry);
  message.value = conflict ? t("快捷键已被使用：", "Shortcut already used: ") + conflict : "";
}
</script>
<template>
  <div
    ref="holder"
    class="holder"
    @keydown.esc="open = false"
    @focusout="$event.relatedTarget && !holder?.contains($event.relatedTarget as Node) && (open = false)"
  >
    <button
      class="icon-btn"
      :title="t('工具操作', 'Tool actions')"
      :aria-expanded="open"
      @click="
        open = !open;
        message = '';
      "
    >
      <Icon name="ellipsis" :size="18" />
    </button>
    <div v-if="open" class="popover">
      <strong>{{ t("工具操作", "Tool actions") }}</strong>
      <div v-if="supported" class="row">
        <button :disabled="!supported" @click="savePreset">{{ t("保存参数", "Save preset") }}</button><button
          :disabled="!supported || !hasPreset"
          @click="restore"
        >
          {{ t("恢复参数", "Restore preset") }}
        </button>
      </div>
      <template v-if="activeOutput">
        <div class="row">
          <button :disabled="!output()" @click="copy">{{ t("复制结果", "Copy result") }}</button><button
            :disabled="!output()"
            @click="note"
          >
            {{ t("存为笔记", "Save note") }}
          </button>
        </div>
        <div class="row">
          <select :aria-label="t('目标工具', 'Destination')" v-model="destination">
            <option v-for="id in targets.filter((x) => x !== toolId)" :key="id" :value="id">
              {{ allTools.find((x) => x.id === id)?.name[locale] ?? id }}
            </option></select
          ><button :disabled="!output()" @click="send">{{ t("发送", "Send") }}</button>
        </div>
      </template>
      <label
        >{{ t("全局快捷键", "Global shortcut")
        }}<input
          readonly
          :disabled="shortcutBusy"
          :value="settings.shortcuts?.['tool:' + toolId] ?? ''"
          :placeholder="t('点击后按组合键', 'Click and press keys')"
          @keydown="shortcut" /></label
      ><small>{{ t("删除键清除快捷键。", "Press Delete to clear the shortcut.") }}</small
      ><small v-if="shortcutNote" role="status">{{ shortcutNote }}</small>
      <button v-if="shortcutState?.retry !== undefined && !shortcutBusy" @click="retryShortcut">
        {{ t("重试", "Retry") }}
      </button>
      <small v-if="message" role="status">{{ message }}</small>
    </div>
  </div>
</template>
<style scoped>
.holder {
  position: relative;
}
.popover {
  position: absolute;
  z-index: 40;
  right: 0;
  top: 100%;
  width: 320px;
  padding: 12px;
  display: grid;
  gap: 10px;
  background: var(--panel);
  border: 1px solid var(--line);
  border-radius: 9px;
  box-shadow: 0 8px 28px #0002;
}
.row {
  display: flex;
  gap: 6px;
}
.row > * {
  flex: 1;
  min-width: 0;
}
button,
select,
input {
  font: inherit;
  color: var(--text);
  border: 1px solid var(--line);
  background: var(--panel);
  border-radius: 6px;
  padding: 6px;
}
button:disabled {
  opacity: 0.45;
}
label {
  display: grid;
  gap: 4px;
}
small {
  color: var(--muted);
}
.holder > button {
  display: grid;
  place-items: center;
  background: none;
  border-color: transparent;
  color: var(--muted);
}
.holder > button:is(:hover, [aria-expanded="true"]) {
  background: var(--soft);
  color: var(--text);
}
.popover {
  border-radius: 13px;
  box-shadow:
    0 14px 50px #0b203122,
    0 2px 8px #0b203111;
  padding: 15px;
}
.popover button:hover:not(:disabled) {
  color: var(--accent);
  border-color: var(--accent);
}
</style>
