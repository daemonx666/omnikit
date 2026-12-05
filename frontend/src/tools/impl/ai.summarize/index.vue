<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref } from "vue";
import { useToolI18n } from "../../toolkit/i18n";
import { usePersisted } from "../../toolkit/persisted";
import { readText } from "../../toolkit/clipboard";
import { onFilesDropped } from "../../toolkit/files";
import { aiConfigured } from "../../toolkit/ai";
import AiModelPicker from "../../toolkit/AiModelPicker.vue";
import AiOutput from "../../toolkit/AiOutput.vue";
import AiSetup from "../../toolkit/AiSetup.vue";
import { takePendingInput } from "../../../stores/handoff";
import { expandDropped, fileErrorText, pickAndRead, readTexts, supportedExts, type AiFileText } from "../ai.chat/files";
import messages from "./messages";
import { joinSources, planFor, type SumFormat, type SumLang, type SumLength } from "./prompts";
import { summarizeUnits, type Unit } from "./summarize";
import { useAiTask } from "./task";

const ID = "ai.summarize";
const DROP_ID = "ai-summarize-drop";
const { t, locale } = useToolI18n(messages);

const pasted = ref(takePendingInput(ID) ?? "");
interface Doc extends AiFileText {
  use: boolean;
}
const docs = ref<Doc[]>([]);
const reading = ref(false);
const exts = ref<string[]>([]);

const length = usePersisted<SumLength>(ID, "length", "medium");
const format = usePersisted<SumFormat>(ID, "format", "bullets");
const lang = usePersisted<SumLang>(ID, "lang", "auto");
const perFile = usePersisted(ID, "perFile", false);

const task = useAiTask();
const num = (n: number) => n.toLocaleString(locale.value);

const usable = computed(() => docs.value.filter((d) => d.use && !d.error && d.text.trim()));
const sources = computed(() => usable.value.length + (pasted.value.trim() ? 1 : 0));
const separate = computed(() => perFile.value && sources.value > 1);

const units = computed<Unit[]>(() => {
  const p = pasted.value.trim();
  if (separate.value) {
    const list: Unit[] = [];
    if (p) list.push({ name: t("pastedName"), text: p });
    for (const d of usable.value) list.push({ name: d.name, text: d.text.trim() });
    return list;
  }
  const joined = joinSources(pasted.value, usable.value);
  return joined ? [{ name: "", text: joined }] : [];
});
const totalChars = computed(() => units.value.reduce((n, u) => n + u.text.length, 0));
const plans = computed(() => units.value.map((u) => planFor(u.text.length)));
const requests = computed(() => plans.value.reduce((n, p) => n + p.requests, 0));
const chunks = computed(() => plans.value.reduce((n, p) => n + p.chunks, 0));
const canRun = computed(() => aiConfigured.value && totalChars.value > 0 && !task.running.value && !reading.value);

async function addPaths(paths: string[]) {
  if (!paths.length) return;
  reading.value = true;
  try {
    const have = new Set(docs.value.map((d) => d.path));
    const read = await readTexts(paths.filter((p) => !have.has(p)));
    docs.value = [...docs.value, ...read.map((d) => ({ ...d, use: !d.error }))];
  } finally {
    reading.value = false;
  }
}
async function pick() {
  reading.value = true;
  try {
    const read = await pickAndRead();
    const have = new Set(docs.value.map((d) => d.path));
    docs.value = [...docs.value, ...read.filter((d) => !have.has(d.path)).map((d) => ({ ...d, use: !d.error }))];
  } finally {
    reading.value = false;
  }
}
let off = () => {};
onMounted(async () => {
  exts.value = await supportedExts();
  off = onFilesDropped(async (p) => {
    if (p.target === DROP_ID) await addPaths(await expandDropped(p.paths));
  });
});
onUnmounted(() => off());

async function summarize() {
  if (!canRun.value) return;
  const list = units.value;
  const o = { length: length.value, format: format.value, lang: lang.value };
  await task.run((h) => summarizeUnits(h, list, o));
}

async function paste() {
  try {
    pasted.value = await readText();
  } catch {
    /* clipboard unavailable */
  }
}
function clearAll() {
  pasted.value = "";
  docs.value = [];
}
const progressText = computed(() => {
  const p = task.progress.value;
  if (!p) return "";
  return p.label ? t("progressFile", { done: p.done + 1, total: p.total, name: p.label }) : t("progress", { done: p.done + 1, total: p.total });
});
const fileErrors = computed(() => docs.value.filter((d) => d.error));
const extList = computed(() => exts.value.map((e) => "." + e).join(" "));
</script>

<template>
  <div class="tool-page">
    <AiSetup v-if="!aiConfigured" compact />
    <div class="opts-row">
      <span class="muted">{{ t("length") }}</span>
      <div class="seg">
        <button v-for="k in ['short', 'medium', 'detailed'] as const" :key="k" :class="{ on: length === k }" @click="length = k">{{ t(k) }}</button>
      </div>
      <span class="muted">{{ t("format") }}</span>
      <div class="seg">
        <button v-for="k in ['bullets', 'paragraphs', 'keypoints'] as const" :key="k" :class="{ on: format === k }" @click="format = k">{{ t(k) }}</button>
      </div>
      <label class="lang">
        <span class="muted">{{ t("language") }}</span>
        <select v-model="lang">
          <option value="auto">{{ t("auto") }}</option>
          <option value="zh">{{ t("zh") }}</option>
          <option value="en">{{ t("en") }}</option>
        </select>
      </label>
      <label v-if="sources > 1" class="check"><input v-model="perFile" type="checkbox" /> {{ t("perFile") }}</label>
      <span class="spacer" />
      <AiModelPicker :tool-id="ID" />
    </div>

    <div class="panes">
      <div :id="DROP_ID" class="pane" data-file-drop-target>
        <div class="pane-head">
          {{ t("input") }}
          <span class="spacer" />
          <small class="muted">{{ t("pasted", { n: num(pasted.trim().length) }) }}</small>
          <button class="icon-btn" @click="paste">{{ t("paste") }}</button>
          <button class="icon-btn" @click="pick">{{ t("pick") }}</button>
          <button class="icon-btn" :disabled="!pasted && !docs.length" @click="clearAll">{{ t("clear") }}</button>
        </div>
        <textarea v-model="pasted" spellcheck="false" :placeholder="t('placeholder')" />
        <div class="files">
          <p v-if="reading" class="muted line">{{ t("reading") }}</p>
          <div v-for="d in docs" :key="d.path" class="file" :class="{ bad: d.error }">
            <input v-model="d.use" type="checkbox" :disabled="!!d.error" :aria-label="d.name" />
            <span class="fname" :title="d.path">{{ d.name }}</span>
            <small v-if="d.error" class="danger">{{ fileErrorText(d.error) }}</small>
            <template v-else>
              <small v-if="d.truncated" class="danger">{{ t("truncated") }}</small>
              <small class="muted num">{{ t("chars", { n: num(d.chars) }) }}</small>
            </template>
            <button class="icon-btn" :title="t('remove')" @click="docs = docs.filter((x) => x !== d)">✕</button>
          </div>
          <p class="muted line hint-line">{{ t("dropHint") }}</p>
          <p v-if="extList" class="muted line mono formats">{{ t("formats", { list: extList }) }}</p>
        </div>
      </div>
      <AiOutput
        :text="task.text.value"
        :running="task.running.value"
        :error="task.error.value"
        :usage="task.usage.value"
        :placeholder="t('resultPlaceholder')"
        :can-regenerate="canRun"
        @stop="task.stop"
        @regenerate="summarize"
      />
    </div>

    <div class="opts-row foot">
      <div class="notes">
        <small class="muted">{{ totalChars ? t("willSend", { n: num(totalChars) }) : t("nothing") }}</small>
        <small v-if="totalChars" class="muted">{{ requests > 1 ? t("chunked", { chunks, requests }) : t("single") }}</small>
        <small v-if="progressText" class="muted">{{ progressText }}</small>
        <small v-else-if="task.cancelled.value" class="muted">{{ t("stopped") }}</small>
        <small v-if="fileErrors.length" class="danger">{{ t("fileError", { name: fileErrors[0].name, error: fileErrorText(fileErrors[0].error) }) }}</small>
      </div>
      <span class="spacer" />
      <progress v-if="task.progress.value" class="bar" :value="task.progress.value.done" :max="task.progress.value.total" />
      <button v-if="task.running.value" class="btn" @click="task.stop">{{ t("cancel") }}</button>
      <button class="btn primary" :disabled="!canRun" @click="summarize">{{ t("summarize") }}</button>
    </div>
  </div>
</template>

<style scoped>
.lang {
  display: inline-flex;
  align-items: center;
  gap: 6px;
}
.panes {
  flex: 1;
  min-height: 0;
  display: grid;
  grid-template-columns: 1fr 1fr;
  gap: 12px;
}
.panes textarea {
  flex: 1;
  min-height: 80px;
  margin: 0;
  padding: 10px 12px;
  border: 0;
  background: transparent;
  resize: none;
  outline: none;
  font-size: 13px;
  line-height: 1.6;
}
.files {
  flex: 0 1 auto;
  max-height: 42%;
  overflow: auto;
  border-top: 1px solid var(--line);
  padding: 4px 8px;
}
.file {
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 2px 0;
  min-width: 0;
}
.fname {
  flex: 1;
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.num {
  font-variant-numeric: tabular-nums;
}
.line {
  margin: 2px 0;
  font-size: 12px;
}
.formats {
  font-size: 11px;
  word-break: break-word;
}
.foot {
  flex-wrap: nowrap;
}
.notes {
  display: flex;
  flex-direction: column;
  gap: 1px;
  min-width: 0;
}
.bar {
  width: 120px;
}
</style>
