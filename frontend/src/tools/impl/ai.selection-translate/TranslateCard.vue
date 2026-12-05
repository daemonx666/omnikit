<script setup lang="ts">
// The compact translate window opened by the global shortcut (float pages ai-translate and
// ai-translate-pin). It never changes settings: the target language is kept in localStorage.
import { computed, onMounted, onUnmounted, ref } from "vue";
import { Clipboard } from "@wailsio/runtime";
import CopyButton from "../../toolkit/CopyButton.vue";
import { aiConfigured, aiErrorText, effectiveModel, needsSetup, useAiRun } from "../../toolkit/ai";
import { floatData, hideFloat, onFloatShow, showMain } from "../../toolkit/desktop";
import { useToolI18n } from "../../toolkit/i18n";
import * as api from "./api";
import { LANGS, MAX_CHARS, TOOL_ID, buildTranslateRequest, clampText, defaultTarget } from "./logic";
import messages from "./messages";

const props = defineProps<{ name: string; pinned?: boolean }>();
const { t } = useToolI18n(messages);
const run = useAiRun();

const STORE_KEY = `omnikit.tool.${TOOL_ID}.opts`;
const source = ref("");
const showSource = ref(false);
const sel = ref<api.SelectionData | null>(null);
const choice = ref("auto");
const clipEmpty = ref(false);

const target = computed(() => defaultTarget(source.value, choice.value));
const model = computed(() => effectiveModel(TOOL_ID)?.label ?? "");
const cut = computed(() => clampText(source.value).truncated);
const noText = computed(() => !source.value.trim());

function storedTarget(): string {
  try {
    const raw = localStorage.getItem(STORE_KEY);
    const v = raw ? (JSON.parse(raw) as { target?: string }).target : "";
    return v && (v === "auto" || LANGS.some((l) => l.code === v)) ? v : "auto";
  } catch {
    return "auto";
  }
}
function storeTarget(v: string) {
  try {
    const raw = localStorage.getItem(STORE_KEY);
    const cur = raw ? JSON.parse(raw) : {};
    localStorage.setItem(STORE_KEY, JSON.stringify({ ...cur, target: v }));
  } catch {
    /* ignore */
  }
}

async function translate() {
  if (noText.value || !aiConfigured.value) return;
  await run.run(buildTranslateRequest(source.value, target.value));
}

function reset() {
  run.stop();
  run.text.value = "";
  run.error.value = null;
  clipEmpty.value = false;
  showSource.value = false;
}

function onShow(d: unknown) {
  reset();
  if (props.pinned) {
    const p = (d ?? { text: "", translation: "", target: "auto" }) as api.PinData;
    source.value = p.text ?? "";
    choice.value = p.target || "auto";
    sel.value = null;
    if (p.translation) run.text.value = p.translation;
    else void translate();
    return;
  }
  const s = (d ?? { text: "", source: "none", needsPermission: false }) as api.SelectionData;
  sel.value = s;
  source.value = s.text ?? "";
  choice.value = storedTarget();
  void translate();
}

function onTarget() {
  if (!props.pinned) storeTarget(choice.value);
  void translate();
}

async function useClipboard() {
  clipEmpty.value = false;
  let text = "";
  try {
    text = (await Clipboard.Text()) ?? "";
  } catch {
    /* outside the app */
  }
  if (!text.trim()) {
    clipEmpty.value = true;
    return;
  }
  source.value = text;
  await translate();
}

const close = () => {
  run.stop();
  void hideFloat(props.name);
};
async function openTranslate() {
  const text = source.value;
  close();
  await showMain("/tool/ai.translate", { toolId: "ai.translate", text });
}
async function openSettings() {
  close();
  await showMain("/settings/ai");
}
async function pin() {
  await api.pin({ text: source.value, translation: run.running.value ? "" : run.text.value, target: target.value });
}
function onKey(e: KeyboardEvent) {
  if (e.key === "Escape") {
    e.preventDefault();
    close();
  }
}

let off = () => {};
onMounted(async () => {
  window.addEventListener("keydown", onKey);
  off = onFloatShow(props.name, onShow);
  onShow(await floatData(props.name));
});
onUnmounted(() => {
  off();
  window.removeEventListener("keydown", onKey);
});
</script>

<template>
  <div class="tc">
    <header class="tc-head">
      <b>{{ t("cardTitle") }}</b>
      <span v-if="pinned" class="muted tc-pinned" :title="t('pinned')">📌</span>
      <span class="spacer" />
      <label class="tc-target">
        <span class="muted">{{ t("target") }}</span>
        <select v-model="choice" :aria-label="t('target')" @change="onTarget">
          <option value="auto">{{ t("targetAutoShort") }}</option>
          <option v-for="l in LANGS" :key="l.code" :value="l.code">{{ l.label }}</option>
        </select>
      </label>
      <button v-if="!pinned" class="icon-btn" :title="t('pin')" :aria-label="t('pin')" :disabled="noText" @click="pin">📌</button>
      <button class="icon-btn" :title="t('close')" :aria-label="t('close')" @click="close">×</button>
    </header>

    <div v-if="!aiConfigured" class="tc-body tc-setup">
      <b>{{ t("setupTitle") }}</b>
      <p class="muted">{{ t("setupBody") }}</p>
      <button class="btn primary" @click="openSettings">{{ t("openSettings") }}</button>
    </div>

    <div v-else class="tc-body">
      <div v-if="sel?.needsPermission" class="tc-note">
        <span>{{ t("clipboardNote") }}</span>
        <button class="btn" @click="api.openAccessibilitySettings()">{{ t("grant") }}</button>
        <small class="muted tc-why">{{ t("permWhy") }}</small>
      </div>

      <template v-if="noText">
        <div class="tc-empty">
          <p>{{ t("noSelection") }}</p>
          <p class="muted">{{ t("noSelectionHint") }}</p>
          <p v-if="sel?.error" class="danger">{{ sel.error }}</p>
          <p v-if="clipEmpty" class="danger">{{ t("clipboardEmpty") }}</p>
          <button class="btn primary" @click="useClipboard">{{ t("useClipboard") }}</button>
        </div>
      </template>

      <template v-else>
        <button class="tc-source selectable" :class="{ open: showSource }" :title="t('source')" @click="showSource = !showSource">{{ source }}</button>
        <small v-if="cut" class="muted">{{ t("sourceCut", { n: MAX_CHARS }) }}</small>
        <div class="tc-out selectable">
          <p v-if="!run.text.value && run.running.value" class="muted">{{ t("translating") }}</p>
          <pre v-else-if="run.text.value">{{ run.text.value }}</pre>
          <p v-if="run.error.value" class="danger">
            {{ aiErrorText(run.error.value) }}
            <button v-if="needsSetup(run.error.value)" class="btn" @click="openSettings">{{ t("openSettings") }}</button>
          </p>
        </div>
      </template>
    </div>

    <footer v-if="aiConfigured && !noText" class="tc-bar">
      <small class="muted tc-model" :title="t('sentTo', { model })">{{ t("sentTo", { model }) }}</small>
      <span class="spacer" />
      <button v-if="run.running.value" class="btn" @click="run.stop()">{{ t("stop") }}</button>
      <button v-else class="btn" :title="t('retry')" @click="translate">↻</button>
      <CopyButton :text="run.text.value" />
      <button class="btn" @click="openTranslate">{{ t("openInTranslate") }}</button>
    </footer>
  </div>
</template>

<style scoped>
.tc {
  height: 100vh;
  display: flex;
  flex-direction: column;
  background: var(--panel);
  color: var(--text);
  border: 1px solid var(--line);
  overflow: hidden;
}
.tc-head {
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 6px 8px 6px 12px;
  border-bottom: 1px solid var(--line);
  --wails-draggable: drag;
}
.tc-head > * {
  --wails-draggable: no-drag;
}
.tc-head b {
  --wails-draggable: drag;
}
.tc-target {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  font-size: 12px;
}
.tc-target select {
  max-width: 130px;
}
.tc-body {
  flex: 1;
  min-height: 0;
  display: flex;
  flex-direction: column;
  gap: 8px;
  padding: 10px 12px;
}
.tc-setup {
  align-items: flex-start;
}
.tc-setup p {
  margin: 0;
}
.tc-note {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 6px 8px;
  padding: 6px 8px;
  border-radius: 6px;
  background: var(--accent-soft);
  font-size: 12px;
}
.tc-why {
  flex-basis: 100%;
  line-height: 1.4;
}
.tc-source {
  all: unset;
  display: -webkit-box;
  -webkit-box-orient: vertical;
  -webkit-line-clamp: 2;
  overflow: hidden;
  cursor: pointer;
  color: var(--muted);
  font-size: 12px;
  line-height: 1.45;
  white-space: pre-wrap;
  word-break: break-word;
}
.tc-source.open {
  -webkit-line-clamp: unset;
  max-height: 110px;
  overflow: auto;
  display: block;
}
.tc-out {
  flex: 1;
  min-height: 0;
  overflow: auto;
  border-top: 1px solid var(--line);
  padding-top: 8px;
}
.tc-out pre {
  margin: 0;
  font: inherit;
  font-size: 14px;
  line-height: 1.6;
  white-space: pre-wrap;
  word-break: break-word;
}
.tc-out p {
  margin: 0;
}
.tc-empty p {
  margin: 0 0 8px;
}
.tc-bar {
  display: flex;
  align-items: center;
  gap: 6px;
  padding: 6px 10px;
  border-top: 1px solid var(--line);
}
.tc-model {
  min-width: 0;
  overflow: hidden;
  white-space: nowrap;
  text-overflow: ellipsis;
}
.tc-pinned {
  font-size: 12px;
}
</style>
