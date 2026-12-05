<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref } from "vue";
import { useToolI18n } from "../../toolkit/i18n";
import { usePersisted } from "../../toolkit/persisted";
import { readText } from "../../toolkit/clipboard";
import { onFilesDropped } from "../../toolkit/files";
import { saveFile } from "../../toolkit/file";
import { aiConfigured, aiErrorText, needsSetup } from "../../toolkit/ai";
import AiModelPicker from "../../toolkit/AiModelPicker.vue";
import AiSetup from "../../toolkit/AiSetup.vue";
import CopyButton from "../../toolkit/CopyButton.vue";
import { takePendingInput } from "../../../stores/handoff";
import { expandDropped, fileErrorText, pickAndRead, readTexts, supportedExts, type AiFileText } from "../ai.chat/files";
import { joinSources } from "../ai.summarize/prompts";
import { useAiTask } from "../ai.summarize/task";
import messages from "./messages";
import { extractAll, resultCsv, resultJson, type Row, type Unit } from "./run";
import { FIELD_TYPES, SAMPLE_FIELDS, checkFields, columnsFor, fieldsToSchema, parseSchemaText, tableRows, cellText, type Field, type FieldType, type JsonSchema } from "./schema";

const ID = "ai.extract-json";
const DROP_ID = "ai-extract-drop";
const { t, locale } = useToolI18n(messages);
const num = (n: number) => n.toLocaleString(locale.value);

const pasted = ref(takePendingInput(ID) ?? "");
interface Doc extends AiFileText {
  use: boolean;
}
const docs = ref<Doc[]>([]);
const reading = ref(false);
const exts = ref<string[]>([]);

const schemaMode = usePersisted<"fields" | "schema">(ID, "schemaMode", "fields");
const fields = usePersisted<Field[]>(ID, "fields", SAMPLE_FIELDS.map((f) => ({ ...f })));
const schemaText = usePersisted(ID, "schemaText", "");
const batch = usePersisted(ID, "batch", false);
const batchFormat = usePersisted<"json" | "csv">(ID, "batchFormat", "json");
const includeFile = usePersisted(ID, "includeFile", true);
const view = ref<"result" | "table" | "raw">("result");

const task = useAiTask();
const rows = ref<Row[]>([]);
const ranBatch = ref(false);
const ranSchema = ref<JsonSchema>({});

// --- schema ---
const schemaState = computed<{ schema: JsonSchema | null; error: string }>(() => {
  if (schemaMode.value === "fields") {
    const p = checkFields(fields.value);
    if (p?.code === "empty") return { schema: null, error: t("errEmpty") };
    if (p?.code === "duplicate") return { schema: null, error: t("errDuplicate", { name: p.name ?? "" }) };
    return { schema: fieldsToSchema(fields.value), error: "" };
  }
  if (!schemaText.value.trim()) return { schema: null, error: "" };
  const r = parseSchemaText(schemaText.value);
  if (r.error === "invalid") return { schema: null, error: t("errInvalid", { detail: r.detail ?? "" }) };
  if (r.error === "notObject") return { schema: null, error: t("errNotObject") };
  return { schema: r.schema!, error: "" };
});
function addField() {
  fields.value = [...fields.value, { name: "", type: "string", description: "", required: false }];
}
function useSample() {
  fields.value = SAMPLE_FIELDS.map((f) => ({ ...f }));
}
function showSchemaJson() {
  schemaText.value = JSON.stringify(fieldsToSchema(fields.value), null, 2);
  schemaMode.value = "schema";
}

// --- input ---
const usable = computed(() => docs.value.filter((d) => d.use && !d.error && d.text.trim()));
const units = computed<Unit[]>(() => {
  const p = pasted.value.trim();
  if (batch.value) {
    const list: Unit[] = [];
    if (p) list.push({ name: t("pastedName"), text: p });
    for (const d of usable.value) list.push({ name: d.name, text: d.text.trim() });
    return list;
  }
  const joined = joinSources(pasted.value, usable.value);
  return joined ? [{ name: "", text: joined }] : [];
});
const totalChars = computed(() => units.value.reduce((n, u) => n + u.text.length, 0));
const canRun = computed(() => aiConfigured.value && !!schemaState.value.schema && totalChars.value > 0 && !task.running.value && !reading.value);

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
let off = () => {};
onMounted(async () => {
  exts.value = await supportedExts();
  off = onFilesDropped(async (p) => {
    if (p.target === DROP_ID) await addPaths(await expandDropped(p.paths));
  });
});
onUnmounted(() => off());

// --- run ---
async function extract() {
  if (!canRun.value) return;
  const list = units.value;
  const schema = schemaState.value.schema!;
  rows.value = [];
  ranBatch.value = batch.value;
  ranSchema.value = schema;
  view.value = "result";
  await task.run((h) => extractAll(h, list, schema, (r) => (rows.value = [...rows.value, r])));
}

// --- output ---
const asCsv = computed(() => ranBatch.value && batchFormat.value === "csv");
const output = computed(() => {
  if (!rows.value.length) return "";
  return asCsv.value ? resultCsv(rows.value, ranSchema.value, includeFile.value) : resultJson(rows.value, ranBatch.value, includeFile.value);
});
const rawText = computed(() => (task.running.value ? task.text.value : (rows.value[0]?.raw ?? task.text.value)));
const failed = computed(() => rows.value.filter((r) => r.errors.length));
const retried = computed(() => rows.value.some((r) => r.retried));
const done = computed(() => rows.value.length > 0 && !task.running.value && !task.error.value);
const single = computed(() => tableRows(rows.value[0]?.value));
const batchCols = computed(() => columnsFor(ranSchema.value, rows.value.map((r) => (r.value && typeof r.value === "object" ? (r.value as Record<string, unknown>) : {}))));
const cell = (r: Row, c: string) => cellText(r.value && typeof r.value === "object" ? (r.value as Record<string, unknown>)[c] : "");
// While a single request streams, show the raw text as it arrives.
const liveText = computed(() => (task.running.value && !ranBatch.value ? task.text.value : output.value));

const savedPath = ref("");
async function download() {
  const csv = asCsv.value;
  const name = ranBatch.value ? `extract.${csv ? "csv" : "json"}` : "extract.json";
  const data = csv ? "﻿" + output.value : output.value;
  const p = await saveFile(name, data);
  savedPath.value = p ?? "";
}

const progressText = computed(() => {
  const p = task.progress.value;
  return p && p.total > 1 ? t("progress", { done: p.done + 1, total: p.total, name: p.label }) : "";
});
const typeLabel = (k: FieldType) => t(k);
const fileErrors = computed(() => docs.value.filter((d) => d.error));
const extList = computed(() => exts.value.map((e) => "." + e).join(" "));
</script>

<template>
  <div class="tool-page">
    <AiSetup v-if="!aiConfigured" compact />
    <div class="opts-row">
      <label class="check"><input v-model="batch" type="checkbox" /> {{ t("batch") }}</label>
      <template v-if="batch">
        <div class="seg">
          <button :class="{ on: batchFormat === 'json' }" @click="batchFormat = 'json'">{{ t("asJson") }}</button>
          <button :class="{ on: batchFormat === 'csv' }" @click="batchFormat = 'csv'">{{ t("asCsv") }}</button>
        </div>
        <label class="check"><input v-model="includeFile" type="checkbox" /> {{ t("includeFile") }}</label>
      </template>
      <span class="spacer" />
      <AiModelPicker :tool-id="ID" />
    </div>

    <div class="grid2">
      <div class="left">
        <div :id="DROP_ID" class="pane input" data-file-drop-target>
          <div class="pane-head">
            {{ t("input") }}
            <small class="muted">{{ t("chars", { n: num(pasted.trim().length) }) }}</small>
            <span class="spacer" />
            <button class="icon-btn" @click="paste">{{ t("paste") }}</button>
            <button class="icon-btn" @click="pick">{{ t("pick") }}</button>
            <button class="icon-btn" :disabled="!pasted && !docs.length" @click="clearAll">{{ t("clear") }}</button>
          </div>
          <textarea v-model="pasted" spellcheck="false" :placeholder="t('placeholder')" />
          <div v-if="docs.length || reading" class="files">
            <p v-if="reading" class="muted line">{{ t("reading") }}</p>
            <div v-for="d in docs" :key="d.path" class="file">
              <input v-model="d.use" type="checkbox" :disabled="!!d.error" :aria-label="d.name" />
              <span class="fname" :title="d.path">{{ d.name }}</span>
              <small v-if="d.error" class="danger">{{ fileErrorText(d.error) }}</small>
              <template v-else>
                <small v-if="d.truncated" class="danger">{{ t("truncated") }}</small>
                <small class="muted">{{ t("chars", { n: num(d.chars) }) }}</small>
              </template>
              <button class="icon-btn" :title="t('remove')" @click="docs = docs.filter((x) => x !== d)">✕</button>
            </div>
          </div>
          <p v-else-if="extList" class="muted line formats">{{ t("dropHint") }} {{ extList }}</p>
        </div>

        <div class="pane schema">
          <div class="pane-head">
            {{ t("schema") }}
            <div class="seg">
              <button :class="{ on: schemaMode === 'fields' }" @click="schemaMode = 'fields'">{{ t("modeFields") }}</button>
              <button :class="{ on: schemaMode === 'schema' }" @click="schemaMode === 'fields' ? showSchemaJson() : (schemaMode = 'schema')">{{ t("modeSchema") }}</button>
            </div>
            <span class="spacer" />
            <template v-if="schemaMode === 'fields'">
              <button class="icon-btn" @click="useSample">{{ t("sample") }}</button>
              <button class="icon-btn" @click="addField">＋ {{ t("addField") }}</button>
            </template>
          </div>
          <div v-if="schemaMode === 'fields'" class="fields">
            <div class="frow fhead muted">
              <span>{{ t("fName") }}</span><span>{{ t("fType") }}</span><span>{{ t("fDesc") }}</span><span>{{ t("fRequired") }}</span><span />
            </div>
            <div v-for="(f, i) in fields" :key="i" class="frow">
              <input v-model="f.name" type="text" spellcheck="false" :aria-label="t('fName')" />
              <span class="typecell">
                <select v-model="f.type" :aria-label="t('fType')">
                  <option v-for="k in FIELD_TYPES" :key="k" :value="k">{{ typeLabel(k) }}</option>
                </select>
                <select v-if="f.type === 'array'" v-model="f.items" class="items">
                  <option value="string">{{ t("string") }}</option>
                  <option value="number">{{ t("number") }}</option>
                  <option value="boolean">{{ t("boolean") }}</option>
                </select>
              </span>
              <input v-model="f.description" type="text" :aria-label="t('fDesc')" />
              <input v-model="f.required" type="checkbox" :aria-label="t('fRequired')" />
              <button class="icon-btn" @click="fields = fields.filter((_, j) => j !== i)">✕</button>
            </div>
          </div>
          <textarea v-else v-model="schemaText" class="mono schema-text" spellcheck="false" :placeholder="t('schemaPlaceholder')" />
          <p v-if="schemaState.error" class="danger line pad">{{ schemaState.error }}</p>
        </div>
      </div>

      <div class="pane result">
        <div class="pane-head">
          <div class="seg">
            <button :class="{ on: view === 'result' }" @click="view = 'result'">{{ t("viewResult") }}</button>
            <button :class="{ on: view === 'table' }" @click="view = 'table'">{{ t("viewTable") }}</button>
            <button v-if="!ranBatch" :class="{ on: view === 'raw' }" @click="view = 'raw'">{{ t("viewRaw") }}</button>
          </div>
          <span v-if="done && !failed.length" class="ok">✓ {{ t("valid") }}</span>
          <span v-else-if="done && failed.length" class="danger">{{ t("invalidRows", { count: failed.length }) }}</span>
          <span class="spacer" />
          <button class="icon-btn" :disabled="!output || task.running.value" @click="download">{{ t("download") }}</button>
          <CopyButton :text="output" />
        </div>
        <div class="body selectable">
          <template v-if="view === 'result'">
            <pre v-if="liveText" class="out mono">{{ liveText }}</pre>
            <p v-else-if="!task.error.value" class="muted pad">{{ t("resultPlaceholder") }}</p>
          </template>
          <template v-else-if="view === 'table'">
            <table v-if="!ranBatch && single.length" class="data">
              <thead><tr><th>{{ t("colKey") }}</th><th>{{ t("colType") }}</th><th>{{ t("colValue") }}</th></tr></thead>
              <tbody>
                <tr v-for="r in single" :key="r.key"><td class="mono">{{ r.key }}</td><td class="muted">{{ r.type }}</td><td class="val">{{ r.value }}</td></tr>
              </tbody>
            </table>
            <table v-else-if="ranBatch && rows.length" class="data">
              <thead>
                <tr><th>{{ t("colFile") }}</th><th v-for="c in batchCols" :key="c">{{ c }}</th></tr>
              </thead>
              <tbody>
                <tr v-for="(r, i) in rows" :key="i" :class="{ bad: r.errors.length }">
                  <td class="mono">{{ r.name }}</td><td v-for="c in batchCols" :key="c" class="val">{{ cell(r, c) }}</td>
                </tr>
              </tbody>
            </table>
            <p v-else class="muted pad">{{ t("tableEmpty") }}</p>
          </template>
          <pre v-else class="out mono">{{ rawText }}</pre>

          <div v-if="failed.length" class="problems pad">
            <p v-if="retried" class="muted line">{{ t("stillInvalid") }}</p>
            <ul>
              <li v-for="r in failed" :key="r.name" class="danger">
                <b v-if="ranBatch">{{ r.name }}: </b>{{ r.errors.slice(0, 5).join(" · ") }}
              </li>
            </ul>
          </div>
          <p v-else-if="retried && done" class="muted pad line">{{ t("retried") }}</p>
          <p v-if="task.error.value" class="danger pad">
            {{ aiErrorText(task.error.value) }}
            <RouterLink v-if="needsSetup(task.error.value)" to="/settings/ai">→</RouterLink>
          </p>
        </div>
      </div>
    </div>

    <div class="opts-row foot">
      <div class="notes">
        <small class="muted">
          {{ !totalChars ? t("nothing") : batch ? t("willSendBatch", { files: units.length, n: num(totalChars) }) : t("willSend", { n: num(totalChars) }) }}
        </small>
        <small v-if="progressText" class="muted">{{ progressText }}</small>
        <small v-else-if="task.cancelled.value" class="muted">{{ t("stopped") }}</small>
        <small v-if="fileErrors.length" class="danger">{{ t("fileError", { name: fileErrors[0].name, error: fileErrorText(fileErrors[0].error) }) }}</small>
      </div>
      <span class="spacer" />
      <button v-if="task.running.value" class="btn" @click="task.stop">{{ t("cancel") }}</button>
      <button class="btn primary" :disabled="!canRun" @click="extract">{{ t("extract") }}</button>
    </div>
  </div>
</template>

<style scoped>
.grid2 {
  flex: 1;
  min-height: 0;
  display: grid;
  grid-template-columns: minmax(0, 1.05fr) minmax(0, 1fr);
  gap: 12px;
}
.left {
  display: flex;
  flex-direction: column;
  gap: 10px;
  min-height: 0;
  min-width: 0;
}
.left > .pane {
  flex: 1;
  min-height: 0;
}
.input textarea {
  flex: 1;
  min-height: 50px;
  margin: 0;
  padding: 8px 12px;
  border: 0;
  background: transparent;
  resize: none;
  outline: none;
  font-size: 13px;
  line-height: 1.55;
}
.files {
  max-height: 80px;
  overflow: auto;
  border-top: 1px solid var(--line);
  padding: 3px 8px;
}
.file {
  display: flex;
  align-items: center;
  gap: 8px;
  min-width: 0;
}
.fname {
  flex: 1;
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.line {
  margin: 2px 0;
  font-size: 12px;
}
.formats {
  padding: 0 12px 6px;
}
.fields {
  flex: 1;
  min-height: 0;
  overflow: auto;
  padding: 6px 8px;
}
.frow {
  display: grid;
  grid-template-columns: 110px 120px minmax(0, 1fr) 44px 26px;
  gap: 6px;
  align-items: center;
  margin-bottom: 4px;
}
.fhead {
  font-size: 11px;
}
.frow input[type="text"],
.frow select {
  width: 100%;
  min-width: 0;
}
.typecell {
  display: flex;
  gap: 3px;
}
.typecell select {
  min-width: 0;
  flex: 1;
}
.typecell .items {
  flex: 0 0 52px;
}
.schema-text {
  flex: 1;
  min-height: 0;
  margin: 0;
  padding: 8px 12px;
  border: 0;
  background: transparent;
  resize: none;
  outline: none;
  font: 12.5px/1.5 var(--mono);
}
.pad {
  padding: 8px 12px;
  margin: 0;
}
.body {
  flex: 1;
  min-height: 0;
  overflow: auto;
}
.out {
  margin: 0;
  padding: 10px 12px;
  white-space: pre-wrap;
  word-break: break-word;
  font: 12.5px/1.55 var(--mono);
}
.val {
  white-space: pre-wrap;
  word-break: break-word;
}
tr.bad td {
  color: var(--danger);
}
.problems ul {
  margin: 0;
  padding-left: 16px;
  font-size: 12px;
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
</style>
