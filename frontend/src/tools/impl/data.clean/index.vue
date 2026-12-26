<script setup lang="ts">
import { computed, inject, nextTick, onBeforeUnmount, onMounted, ref, shallowRef, watch } from "vue";
import { Call } from "@wailsio/runtime";
import Icon from "../../../workbench/Icon.vue";
import { useEditorId, useWorkingDocument } from "../../../workbench/tools/workingDocument";
import { readText, receiveFiles, type WorkspaceFile } from "../../../workbench/tools/openFiles";
import { outputChannel, takePendingInput } from "../../../stores/handoff";
import { isInApp } from "../../../stores/settings";
import { baseName, onFilesDropped, pickFiles, statFile } from "../../toolkit/files";
import { saveFile } from "../../toolkit/file";
import { copyText } from "../../toolkit/clipboard";
import { useToolI18n } from "../../toolkit/i18n";
import messages from "./messages";
import {
  CLEAN_MAX_BYTES,
  CLEAN_MASK,
  redactCleanupResult,
  CleanupError,
  cleanupTable,
  exportCleanup,
  parseCleanup,
  type CleanDelimiter,
  type CleanupResult,
} from "./clean";
const { t, locale } = useToolI18n(messages);
const editorId = useEditorId();
const root = ref<HTMLElement>();
const text = ref(takePendingInput("data.clean") ?? ""),
  delimiter = ref<CleanDelimiter>(""),
  hasHeader = ref(true),
  showSource = ref(true);
const rulesTab = ref<"clean" | "mask">("clean");
const trim = ref(true),
  removeBlank = ref(true),
  dedupe = ref(false),
  keyMode = ref<"whole" | "selected">("whole"),
  keys = ref<number[]>([]),
  keep = ref<"first" | "last">("first"),
  mask = ref<number[]>([]);
const result = shallowRef<CleanupResult | null>(null),
  stale = ref(false),
  loading = ref(false),
  processing = ref(false),
  exporting = ref(false),
  error = ref(""),
  note = ref("");
const page = ref(1),
  view = ref<"result" | "changes">("result"),
  expanded = ref<number | null>(null),
  exportDelimiter = ref<"," | "\t">(","),
  dragging = ref(false);
const fileInput = ref<HTMLInputElement>(),
  sourceInput = ref<HTMLTextAreaElement>(),
  scroller = ref<HTMLElement>();
type Source = { name: string; path?: string; sheet?: string; sheets?: string[] };
const source = ref<Source | null>(null);
let loadRevision = 0,
  runRevision = 0,
  runOperation = 0;
const busy = computed(() => loading.value || processing.value || exporting.value);
useWorkingDocument(() => !!(text.value || source.value || result.value));
const parsed = computed(() => {
  if (!text.value) return { table: null, error: "" };
  try {
    return { table: parseCleanup(text.value, source.value?.sheet ? "," : delimiter.value, hasHeader.value), error: "" };
  } catch (e) {
    return { table: null, error: describeError(e) };
  }
});
const columns = computed(() => Array.from({ length: parsed.value.table?.columns ?? 0 }, (_, index) => index));
function columnName(index: number) {
  return (parsed.value.table?.headers[index] || t("column", { n: index + 1 })).slice(0, 100);
}
function describeError(reason: unknown) {
  return reason instanceof CleanupError ? t(reason.code, { record: reason.record }) : t("failure");
}
function editSource() {
  loadRevision++;
  loading.value = false;
  if (source.value?.sheet) delimiter.value = "";
  source.value = null;
}
function toggleSource() {
  showSource.value = !showSource.value;
  if (showSource.value) void nextTick(() => sourceInput.value?.focus());
}
function resultColumnName(index: number) {
  return (result.value?.table.headers[index] || t("column", { n: index + 1 })).slice(0, 100);
}
watch(
  () => mask.value.join(","),
  () => {
    if (mask.value.length || result.value) showSource.value = false;
    expanded.value = null;
    if (result.value) {
      result.value = redactCleanupResult(result.value, mask.value);
      stale.value = true;
    }
  },
  { flush: "sync" },
);
function rulesKey(event: KeyboardEvent) {
  if (event.isComposing || !["ArrowLeft", "ArrowRight", "Home", "End"].includes(event.key)) return;
  event.preventDefault();
  rulesTab.value =
    event.key === "Home" ? "clean" : event.key === "End" ? "mask" : rulesTab.value === "clean" ? "mask" : "clean";
  void nextTick(() =>
    document.getElementById(editorId(rulesTab.value === "clean" ? "cleanup-rules-tab" : "cleanup-mask-tab"))?.focus(),
  );
}
function isMasked(column: number) {
  return mask.value.includes(column) || (result.value?.maskedColumns.includes(column) ?? false);
}
function displayCell(value: string | undefined, column: number) {
  return value !== undefined && value !== "" && isMasked(column) ? CLEAN_MASK : (value ?? "");
}
watch(
  [text, delimiter, hasHeader, trim, removeBlank, dedupe, keyMode, keys, keep, mask],
  () => {
    runRevision++;
    if (result.value) stale.value = true;
    error.value = "";
    note.value = "";
  },
  { deep: true, flush: "sync" },
);
watch(
  () => parsed.value.table?.columns,
  (count) => {
    if (count === undefined) return;
    keys.value = keys.value.filter((index) => index < count);
    mask.value = mask.value.filter((index) => index < count);
  },
);
function resetResult() {
  result.value = null;
  stale.value = false;
  page.value = 1;
  expanded.value = null;
}
function sample() {
  loadRevision++;
  source.value = null;
  text.value =
    locale.value === "en"
      ? "id\tname\temail\tteam\n00128\t Alex Chen \talex.chen@example.test\tPlatform\n00129\tNoor Ali\tnoor.ali@example.test\tData\n00128\tAlex Chen\talex.chen@example.test\tPlatform\n\t \t\t\n00130\t Morgan Lee \tmorgan.lee@example.test\tPlatform"
      : "编号\t姓名\t邮箱\t团队\n00128\t 林晓 \tlin.xiao@example.test\t平台\n00129\t周宁\tzhou.ning@example.test\t数据\n00128\t林晓\tlin.xiao@example.test\t平台\n\t \t\t\n00130\t 陈语 \tchen.yu@example.test\t平台";
  delimiter.value = "\t";
  hasHeader.value = true;
  trim.value = true;
  removeBlank.value = true;
  dedupe.value = true;
  keyMode.value = "selected";
  keys.value = [0];
  keep.value = "first";
  mask.value = [2];
  rulesTab.value = "mask";
  showSource.value = false;
  resetResult();
  void nextTick(() => run());
}
function clear() {
  loadRevision++;
  runRevision++;
  runOperation++;
  text.value = "";
  source.value = null;
  keys.value = [];
  mask.value = [];
  error.value = note.value = "";
  loading.value = processing.value = false;
  showSource.value = true;
  resetResult();
}
async function run() {
  if (busy.value) return;
  error.value = note.value = "";
  processing.value = true;
  const operation = ++runOperation,
    revision = ++runRevision;
  try {
    await new Promise((resolve) => setTimeout(resolve, 0));
    if (revision !== runRevision) return;
    const table = parsed.value.table;
    if (!table) throw new CleanupError(text.value ? "invalidCsv" : "noData");
    if (dedupe.value && keyMode.value === "selected" && !keys.value.length) throw new CleanupError("chooseKeys");
    result.value = cleanupTable(table, {
      trim: trim.value,
      removeBlank: removeBlank.value,
      dedupe: dedupe.value,
      keys: keyMode.value === "selected" ? keys.value : [],
      keep: keep.value,
      mask: mask.value,
    });
    stale.value = false;
    page.value = 1;
    view.value = "result";
    expanded.value = null;
    showSource.value = false;
    note.value = t("ready");
  } catch (reason) {
    error.value = describeError(reason);
  } finally {
    if (operation === runOperation) processing.value = false;
  }
}
type PreviewRow = {
  sourceRow: number;
  values: string[];
  before: string[];
  after?: string[];
  kind: "same" | "changed" | "blank" | "duplicate";
  changed: number[];
};
const previewRows = computed<PreviewRow[]>(() =>
  !result.value
    ? []
    : view.value === "result"
      ? result.value.rows.map((row): PreviewRow => ({
          sourceRow: row.sourceRow,
          values: row.values,
          before: row.original,
          after: row.values,
          kind: row.changed.length ? "changed" : "same",
          changed: row.changed,
        }))
      : result.value.changes.map((row): PreviewRow => ({
          sourceRow: row.sourceRow,
          values: row.after ?? row.before,
          before: row.before,
          after: row.after,
          kind: row.kind,
          changed: row.columns,
        })),
);
const pageSize = computed(() => Math.max(5, Math.min(50, Math.floor(2400 / ((result.value?.table.columns ?? 1) + 2)))));
const pages = computed(() => Math.max(1, Math.ceil(previewRows.value.length / pageSize.value)));
const visible = computed(() => previewRows.value.slice((page.value - 1) * pageSize.value, page.value * pageSize.value));
const detail = computed(() => visible.value.find((row) => row.sourceRow === expanded.value));
const detailColumns = computed(() =>
  detail.value
    ? detail.value.changed.length
      ? detail.value.changed
      : Array.from({ length: result.value?.table.columns ?? 0 }, (_, index) => index)
    : [],
);
const fmt = (value: number) => value.toLocaleString(locale.value);
const canExport = computed(
  () => !!result.value && !stale.value && !busy.value && (!!result.value.rows.length || result.value.table.hasHeader),
);
const cell = (value: string) => (value.length > 160 ? value.slice(0, 160) + "…" : value);
const kindLabel = (kind: PreviewRow["kind"]) => t(kind === "same" ? "unchanged" : kind === "blank" ? "blankRow" : kind);
function changePage(value: number) {
  page.value = Math.max(1, Math.min(pages.value, value));
  expanded.value = null;
  void nextTick(() => {
    if (scroller.value) scroller.value.scrollTop = 0;
  });
}
watch(view, () => changePage(1));
function inspect(row: PreviewRow) {
  expanded.value = expanded.value === row.sourceRow ? null : row.sourceRow;
}
function keydown(event: KeyboardEvent) {
  if (event.isComposing || event.keyCode === 229) return;
  if ((event.ctrlKey || event.metaKey) && event.key === "Enter") {
    event.preventDefault();
    void run();
  } else if (event.altKey && (event.key === "ArrowLeft" || event.key === "ArrowRight")) {
    event.preventDefault();
    changePage(page.value + (event.key === "ArrowLeft" ? -1 : 1));
  }
}
async function loadFiles(files: WorkspaceFile[], sheet = "") {
  if (!files.length) return;
  if (files.length !== 1) {
    error.value = t("maxFiles");
    return;
  }
  const current = ++loadRevision;
  loading.value = true;
  error.value = note.value = "";
  const file = files[0]!,
    name = typeof file === "string" ? baseName(file) : file.name;
  try {
    let nextText: string,
      nextSource: Source = { name },
      nextDelimiter: CleanDelimiter = name.toLowerCase().endsWith(".tsv") ? "\t" : "";
    if (name.toLowerCase().endsWith(".xlsx")) {
      if (typeof file !== "string" || !isInApp()) throw new Error("desktop");
      try {
        const data = (await Call.ByName(
          "github.com/daemonx666/omnikit/internal/tools/officetools.Service.ComparisonSheet",
          file,
          sheet,
        )) as { sheet: string; sheets: string[]; csv: string };
        nextText = data.csv;
        nextSource = { name, path: file, sheet: data.sheet, sheets: data.sheets };
        nextDelimiter = ",";
      } catch (reason) {
        const message = String(reason);
        throw new Error(
          message.includes("sheet_header")
            ? "sheetHeader"
            : message.includes("sheet_limit")
              ? "sheetLimit"
              : "workbookError",
        );
      }
    } else {
      if (typeof file === "string") {
        const info = await statFile(file);
        if (info.size > CLEAN_MAX_BYTES) throw new CleanupError("tooLarge");
        if (info.isDir) throw new Error("textError");
      } else if (file.size > CLEAN_MAX_BYTES) throw new CleanupError("tooLarge");
      try {
        nextText = await readText(file, CLEAN_MAX_BYTES);
      } catch {
        throw new Error("textError");
      }
    }
    if (current !== loadRevision) return;
    parseCleanup(nextText, nextDelimiter, hasHeader.value);
    source.value = nextSource;
    delimiter.value = nextDelimiter;
    text.value = nextText;
    keys.value = [];
    mask.value = [];
    showSource.value = false;
    resetResult();
  } catch (reason) {
    if (current === loadRevision) {
      const key = reason instanceof Error ? reason.message : "";
      error.value =
        reason instanceof CleanupError
          ? describeError(reason)
          : ["desktop", "sheetHeader", "sheetLimit", "workbookError", "textError"].includes(key)
            ? t(key as "desktop" | "sheetHeader" | "sheetLimit" | "workbookError" | "textError")
            : t("failure");
    }
  } finally {
    if (current === loadRevision) loading.value = false;
  }
}
async function open() {
  try {
    if (isInApp()) await loadFiles(await pickFiles({ exts: ["csv", "tsv", "txt", "xlsx"], multiple: false }));
    else fileInput.value?.click();
  } catch {
    error.value = t("failure");
  }
}
function chooseFile(event: Event) {
  const element = event.target as HTMLInputElement;
  const files = Array.from(element.files ?? []);
  element.value = "";
  void loadFiles(files);
}
function selectSheet(event: Event) {
  const element = event.target as HTMLSelectElement;
  const selected = element.value;
  element.value = source.value?.sheet ?? "";
  if (source.value?.path) void loadFiles([source.value.path], selected);
}
function drop(event: DragEvent) {
  dragging.value = false;
  void loadFiles(Array.from(event.dataTransfer?.files ?? []));
}
async function output(download: boolean) {
  if (!canExport.value || !result.value) return;
  const snapshot = result.value,
    revision = runRevision,
    format = exportDelimiter.value;
  exporting.value = true;
  error.value = note.value = "";
  try {
    await new Promise((resolve) => setTimeout(resolve, 0));
    if (revision !== runRevision || stale.value || result.value !== snapshot) return;
    const data = exportCleanup(snapshot, format);
    if (download) {
      const path = await saveFile(`${t("exportName")}.${format === "," ? "csv" : "tsv"}`, "\uFEFF" + data.text);
      if (!path) return;
    } else await copyText(data.text);
    note.value = t(download ? "saved" : "copied") + (data.escaped ? " · " + t("formula", { n: data.escaped }) : "");
  } catch (reason) {
    error.value = describeError(reason);
  } finally {
    exporting.value = false;
  }
}
const channel = inject(outputChannel, shallowRef<(() => string) | null>(null));
const readOutput = () => {
  if (!result.value || stale.value) return "";
  try {
    return exportCleanup(result.value, exportDelimiter.value).text;
  } catch {
    return "";
  }
};
onMounted(() => {
  channel.value = readOutput;
});
const off = onFilesDropped(({ paths, target }) => {
  if (root.value && !root.value.closest("[inert]") && target === editorId("data-clean-drop")) void loadFiles(paths);
});
onBeforeUnmount(() => {
  loadRevision++;
  runRevision++;
  runOperation++;
  off();
  if (channel.value === readOutput) channel.value = null;
});
const incoming = receiveFiles("data.clean");
if (incoming.length) void loadFiles(incoming);
</script>
<template>
  <div
    ref="root"
    :id="editorId('data-clean-drop')"
    class="tool-page cleanup"
    data-file-drop-target
    @keydown="keydown"
    @dragover.prevent="dragging = true"
    @dragleave.self="dragging = false"
    @drop.prevent="drop"
  >
    <div class="source-toolbar">
      <button class="btn" :disabled="busy" @click="open"><Icon name="folder-open" :size="14" />{{ t("open") }}</button
      ><button class="btn" :disabled="busy" @click="sample">{{ t("sample") }}</button
      ><button
        class="source-toggle"
        :aria-expanded="showSource"
        :aria-controls="editorId('cleanup-source')"
        @click="toggleSource"
      >
        <Icon :name="showSource ? 'chevron-down' : 'chevron-right'" :size="13" /><span>{{
          source?.name || (text ? t("sourceEditing") : t("paste"))
        }}</span></button
      ><span class="spacer" /><span class="source-count" v-if="parsed.table"
        >{{ t("records", { n: fmt(parsed.table.rows.length) }) }} · {{ t("columns", { n: parsed.table.columns }) }}</span
      ><button class="icon-btn" :disabled="!text && !result" @click="clear">{{ t("clear") }}</button>
    </div>
    <input ref="fileInput" type="file" hidden accept=".csv,.tsv,.txt,.xlsx" @change="chooseFile" />
    <section v-if="showSource" :id="editorId('cleanup-source')" class="pane source">
      <textarea
        ref="sourceInput"
        v-model="text"
        @input="editSource"
        :aria-label="t('source')"
        :placeholder="t('placeholder')"
        spellcheck="false"
      />
      <div class="source-options">
        <label
          >{{ t("format") }}
          <select v-model="delimiter" :disabled="!!source?.sheet || busy">
            <option value="">{{ t("auto") }}</option>
            <option value=",">{{ t("comma") }}</option>
            <option value="&#9;">{{ t("tab") }}</option>
            <option value=";">{{ t("semicolon") }}</option>
          </select></label
        ><label class="check"><input v-model="hasHeader" type="checkbox" :disabled="busy" />{{ t("header") }}</label
        ><label v-if="source?.sheets?.length" class="sheet-picker"
          >{{ t("sheet") }}
          <select :value="source.sheet" :disabled="busy" @change="selectSheet">
            <option v-for="sheet in source.sheets" :key="sheet">{{ sheet }}</option>
          </select></label
        ><span class="spacer" /><small v-if="parsed.table?.paddedRows">{{
          t("padded", { n: parsed.table.paddedRows })
        }}</small>
      </div>
    </section>
    <p v-if="error || parsed.error" class="feedback danger" role="alert">{{ error || parsed.error }}</p>
    <p v-else-if="stale" class="feedback stale" role="status">{{ t("stale") }}</p>
    <p v-else-if="note" class="feedback muted" role="status">{{ note }}</p>
    <div v-if="result" class="metrics">
      <div>
        <span>{{ t("inputCount") }}</span><strong>{{ fmt(result.counts.input) }}</strong>
      </div>
      <div>
        <span>{{ t("outputCount") }}</span><strong class="accent">{{ fmt(result.counts.output) }}</strong>
      </div>
      <div>
        <span>{{ t("removedCount") }}</span><strong>{{ fmt(result.counts.blank + result.counts.duplicate) }}</strong
        ><small
          >{{ t("blankCount", { n: result.counts.blank }) }} ·
          {{ t("duplicateCount", { n: result.counts.duplicate }) }}</small
        >
      </div>
      <div>
        <span>{{ t("changedCount") }}</span><strong>{{ fmt(result.counts.cells) }}</strong
        ><small
          >{{ t("trimCount", { n: result.counts.trimmed }) }} · {{ t("maskCount", { n: result.counts.masked }) }}</small
        >
      </div>
    </div>
    <div class="workspace">
      <aside class="pane rules">
        <div class="rules-head" role="tablist" :aria-label="t('rules')">
          <button
            :id="editorId('cleanup-rules-tab')"
            role="tab"
            :aria-selected="rulesTab === 'clean'"
            :tabindex="rulesTab === 'clean' ? 0 : -1"
            @keydown="rulesKey"
            :aria-controls="editorId('cleanup-rules-panel')"
            :class="{ on: rulesTab === 'clean' }"
            @click="rulesTab = 'clean'"
          >
            {{ t("rules") }}
          </button>
          <button
            :id="editorId('cleanup-mask-tab')"
            role="tab"
            :aria-selected="rulesTab === 'mask'"
            :tabindex="rulesTab === 'mask' ? 0 : -1"
            @keydown="rulesKey"
            :aria-controls="editorId('cleanup-mask-panel')"
            :class="{ on: rulesTab === 'mask' }"
            @click="rulesTab = 'mask'"
          >
            {{ t("mask") }}<span v-if="mask.length">{{ mask.length }}</span>
          </button>
        </div>
        <div
          v-show="rulesTab === 'clean'"
          :id="editorId('cleanup-rules-panel')"
          class="rules-scroll clean-config"
          role="tabpanel"
          :aria-labelledby="editorId('cleanup-rules-tab')"
        >
          <div class="rule-options">
            <label><input v-model="trim" type="checkbox" />{{ t("trim") }}</label>
            <label><input v-model="removeBlank" type="checkbox" />{{ t("blank") }}</label>
            <label><input v-model="dedupe" type="checkbox" />{{ t("dedupe") }}</label>
          </div>
          <div v-if="dedupe" class="dedupe-options">
            <select v-model="keyMode" :aria-label="t('keys')">
              <option value="whole">{{ t("whole") }}</option>
              <option value="selected">{{ t("selected") }}</option>
            </select>
            <select v-model="keep" :aria-label="t('dedupe')">
              <option value="first">{{ t("first") }}</option>
              <option value="last">{{ t("last") }}</option>
            </select>
            <div v-if="keyMode === 'selected'" class="column-list" role="group" :aria-label="t('keys')">
              <label v-for="index in columns" :key="index"
                ><input v-model="keys" type="checkbox" :value="index" /><span class="column-number">{{ index + 1 }}</span
                ><span>{{ columnName(index) }}</span></label
              ><span v-if="!columns.length" class="empty-columns">{{ t("noColumns") }}</span>
            </div>
          </div>
        </div>
        <div
          v-show="rulesTab === 'mask'"
          :id="editorId('cleanup-mask-panel')"
          class="rules-scroll mask-config"
          role="tabpanel"
          :aria-labelledby="editorId('cleanup-mask-tab')"
        >
          <p class="mask-hint">{{ t("maskHint") }}</p>
          <div class="column-list masks" role="group" :aria-label="t('mask')">
            <label v-for="index in columns" :key="index"
              ><input v-model="mask" type="checkbox" :value="index" /><span class="column-number">{{ index + 1 }}</span
              ><span>{{ columnName(index) }}</span></label
            ><span v-if="!columns.length" class="empty-columns">{{ t("noColumns") }}</span>
          </div>
        </div>
        <div class="run-area">
          <button class="btn primary" :disabled="busy || !parsed.table" :title="t('order')" @click="run">
            <Icon name="check" :size="14" />{{ processing ? t("running") : t("run") }}
          </button>
        </div>
      </aside>
      <section class="pane results">
        <template v-if="result"
          ><div class="result-toolbar">
            <div class="view-tabs">
              <button :class="{ on: view === 'result' }" @click="view = 'result'">{{ t("result") }}</button><button
                :class="{ on: view === 'changes' }"
                @click="view = 'changes'"
              >
                {{ t("changes") }}<span>{{ result.changes.length }}</span>
              </button>
            </div>
            <span class="spacer" /><select v-model="exportDelimiter" :aria-label="t('format')">
              <option value=",">CSV</option>
              <option value="&#9;">TSV</option></select
            ><button class="btn" :disabled="!canExport" @click="output(false)">{{ t("copy") }}</button
            ><button class="btn" :disabled="!canExport" @click="output(true)">{{ t("download") }}</button>
          </div>
          <div v-if="result.maskedColumns.length" class="redaction-status">
            <Icon name="shield-check" :size="11" />{{ t("columnsMasked", { n: result.maskedColumns.length }) }}
          </div>
          <div ref="scroller" class="table-scroll" :class="{ outdated: stale }">
            <table v-if="visible.length">
              <thead>
                <tr>
                  <th class="record-number">{{ t("sourceRow") }}</th>
                  <th v-if="view === 'changes'" class="state-column">{{ t("state") }}</th>
                  <th v-for="column in result.table.columns" :key="column">
                    {{ result.table.headers[column - 1] || t("column", { n: column })
                    }}<Icon v-if="isMasked(column - 1)" name="shield-check" :size="10" :title="t('maskedColumn')" />
                  </th>
                </tr>
              </thead>
              <tbody>
                <tr
                  v-for="row in visible"
                  :key="row.sourceRow"
                  :class="{ removed: row.kind === 'blank' || row.kind === 'duplicate' }"
                >
                  <td class="record-number">
                    <button
                      v-if="row.kind !== 'same'"
                      class="inspect"
                      :aria-label="t('detail') + ' · ' + row.sourceRow"
                      :aria-expanded="expanded === row.sourceRow"
                      @click="inspect(row)"
                    >
                      <Icon :name="expanded === row.sourceRow ? 'chevron-down' : 'chevron-right'" :size="12" />{{
                        row.sourceRow
                      }}</button
                    ><span v-else>{{ row.sourceRow }}</span>
                  </td>
                  <td v-if="view === 'changes'" class="state-column">
                    <span class="state" :class="row.kind">{{ kindLabel(row.kind) }}</span>
                  </td>
                  <td
                    v-for="(value, column) in row.values"
                    :key="column"
                    class="selectable"
                    :class="{ adjusted: row.changed.includes(column), masked: isMasked(column) && value !== '' }"
                    :title="isMasked(column) && value !== '' ? t('maskedValue') : displayCell(value, column).slice(0, 1000)"
                  >
                    {{ cell(displayCell(value, column)) }}
                  </td>
                </tr>
              </tbody>
            </table>
            <div v-else class="no-records">
              <Icon name="check" :size="24" /><span>{{ view === "changes" ? t("noChanges") : t("noRows") }}</span>
            </div>
          </div>
          <div v-if="detail" class="detail">
            <div class="detail-head">
              <b>{{ t("detail") }} · {{ t("sourceRow") }} {{ detail.sourceRow }}</b
              ><button class="icon-btn" :aria-label="t('close')" @click="expanded = null">×</button>
            </div>
            <p v-if="!detail.after">{{ t("removed") }}</p>
            <div class="detail-table">
              <table>
                <thead>
                  <tr>
                    <th>{{ t("field") }}</th>
                    <th>{{ t("before") }}</th>
                    <th>{{ t("after") }}</th>
                  </tr>
                </thead>
                <tbody>
                  <tr v-for="column in detailColumns" :key="column">
                    <td>{{ resultColumnName(column) }}</td>
                    <td>
                      <pre class="selectable">{{
                        isMasked(column) && detail.before[column] !== ""
                          ? t("maskedOriginal")
                          : JSON.stringify(displayCell(detail.before[column], column).slice(0, 2000))
                      }}</pre>
                    </td>
                    <td>
                      <pre class="selectable">{{
                        detail.after ? JSON.stringify(displayCell(detail.after[column], column).slice(0, 2000)) : "—"
                      }}</pre>
                    </td>
                  </tr>
                </tbody>
              </table>
            </div>
          </div>
          <footer class="pagination">
            <span>{{ t("page", { page, pages }) }}</span><span class="spacer" /><button
              class="btn"
              :disabled="page <= 1"
              @click="changePage(page - 1)"
            >
              {{ t("previous") }}</button
            ><button class="btn" :disabled="page >= pages" @click="changePage(page + 1)">{{ t("next") }}</button>
          </footer></template
        >
        <div v-else class="empty-state">
          <span class="empty-glyph"><Icon name="sheet" :size="32" /></span>
          <template v-if="parsed.table">
            <h3>
              {{ t("records", { n: fmt(parsed.table.rows.length) }) }} · {{ t("columns", { n: parsed.table.columns }) }}
            </h3>
            <p>{{ t("order") }}</p>
            <button class="btn" :disabled="busy" @click="run">{{ processing ? t("running") : t("run") }}</button>
          </template>
          <template v-else>
            <h3>{{ t("empty") }}</h3>
            <p>{{ t("emptyHint") }}</p>
            <button class="btn" :disabled="busy || !!text" @click="sample">{{ t("sample") }}</button>
          </template>
        </div>
      </section>
    </div>

    <div v-if="dragging" class="drop-overlay"><Icon name="folder-open" :size="34" />{{ t("drop") }}</div>
  </div>
</template>
<style scoped>
.cleanup {
  position: relative;
  gap: 10px;
  min-height: 0;
}
.source-toolbar {
  display: flex;
  align-items: center;
  gap: 7px;
  flex-shrink: 0;
}
.source-toolbar .btn {
  display: flex;
  align-items: center;
  gap: 6px;
}
.source-toggle {
  display: flex;
  align-items: center;
  gap: 5px;
  border: 0;
  background: none;
  color: var(--muted);
  min-width: 0;
  font-size: 11px;
  padding: 4px;
}
.source-toggle span {
  max-width: 240px;
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}
.source-count {
  font-size: 10px;
  color: var(--muted);
  white-space: nowrap;
}
.source {
  flex-shrink: 0;
  overflow: hidden;
}
.source textarea {
  width: 100%;
  height: 112px;
  resize: vertical;
  min-height: 65px;
  max-height: 260px;
  border: 0;
  background: var(--panel);
  color: var(--text);
  padding: 10px 12px;
  font: 11px/1.65 var(--mono);
  outline-offset: -2px;
}
.source textarea::placeholder {
  color: var(--muted);
}
.source-options {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 7px 12px;
  padding: 7px 10px;
  border-top: 1px solid var(--line);
  font-size: 10px;
  color: var(--muted);
}
.source-options label {
  display: flex;
  align-items: center;
  gap: 5px;
}
.source-options select {
  font-size: 10px;
  padding: 2px 5px;
  max-width: 200px;
}
.source-options small {
  font-size: 10px;
}
.feedback {
  margin: 0;
  font-size: 11px;
  flex-shrink: 0;
}
.stale {
  color: var(--accent);
}
.metrics {
  display: grid;
  grid-template-columns: repeat(4, minmax(0, 1fr));
  border: 1px solid var(--line);
  border-radius: 8px;
  background: var(--panel);
  flex-shrink: 0;
}
.metrics > div {
  padding: 9px 13px;
  display: grid;
  grid-template-columns: auto 1fr;
  align-items: baseline;
  column-gap: 8px;
}
.metrics > div + div {
  border-left: 1px solid var(--line);
}
.metrics span {
  font-size: 10px;
  color: var(--muted);
  grid-column: 1/-1;
}
.metrics strong {
  font-size: 22px;
  font-weight: 550;
  line-height: 1.5;
  font-variant-numeric: tabular-nums;
}
.metrics small {
  font-size: 9px;
  color: var(--muted);
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}
.accent {
  color: var(--accent);
}
.workspace {
  display: grid;
  grid-template-columns: 235px minmax(0, 1fr);
  gap: 10px;
  flex: 1;
  min-height: 240px;
}
.rules {
  overflow: hidden;
}
.rules-head {
  display: flex;
  align-items: center;
  gap: 4px;
  padding: 6px;
  border-bottom: 1px solid var(--line);
  flex-shrink: 0;
}
.rules-head button {
  display: flex;
  align-items: center;
  justify-content: center;
  gap: 5px;
  min-width: 0;
  flex: 1;
  white-space: nowrap;
  background: none;
  border: 0;
  border-radius: 5px;
  padding: 5px 3px;
  font-size: 10.5px;
  color: var(--muted);
}
.rules-head button.on {
  background: var(--accent-soft);
  color: var(--accent);
  font-weight: 550;
}
.rules-head button span {
  font: 9px var(--mono);
  opacity: 0.7;
}
.redaction-status {
  display: flex;
  align-items: center;
  gap: 5px;
  padding: 5px 10px;
  border-bottom: 1px solid var(--line);
  font-size: 10px;
  color: var(--accent);
  background: var(--accent-soft);
  flex-shrink: 0;
}
.masked {
  color: var(--muted);
  font-family: var(--mono);
  letter-spacing: 0.05em;
}
th :deep(svg) {
  display: inline-block;
  margin-left: 5px;
  vertical-align: -1px;
  color: var(--accent);
}

h3 {
  font-size: 12px;
  font-weight: 550;
  margin: 0;
  color: var(--text);
}
.rules-scroll {
  flex: 1;
  min-height: 0;
  overflow: auto;
  padding: 10px;
}
.mask-config {
  display: flex;
  flex-direction: column;
  gap: 7px;
  overflow: hidden;
}
.mask-config .masks {
  flex: 1;
  max-height: none;
  min-height: 55px;
}
.rule-options {
  display: flex;
  flex-direction: column;
  gap: 8px;
}
.rule-options label {
  display: flex;
  align-items: center;
  gap: 6px;
  font-size: 11px;
}
.dedupe-options {
  display: grid;
  grid-template-columns: 1fr 1fr;
  gap: 7px;
  padding: 10px 0 0;
}
.dedupe-options select {
  min-width: 0;
  font-size: 10px;
  padding: 4px;
}
.dedupe-options .column-list {
  grid-column: 1/-1;
}
.mask-head > span {
  font: 10px var(--mono);
  color: var(--accent);
  background: var(--accent-soft);
  border-radius: 4px;
  padding: 1px 5px;
}
.mask-hint {
  font-size: 10px;
  color: var(--muted);
  line-height: 1.7;
  margin: 0;
}
.column-list {
  max-height: 160px;
  overflow: auto;
  border: 1px solid var(--line);
  border-radius: 6px;
  background: var(--soft);
  padding: 4px;
}
.column-list label {
  display: flex;
  align-items: center;
  gap: 6px;
  padding: 4px 3px;
  font-size: 10.5px;
  min-width: 0;
  cursor: pointer;
}
.column-list label > span:last-child {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.column-number {
  font: 9px var(--mono);
  color: var(--muted);
  min-width: 14px;
  text-align: right;
}
.empty-columns {
  display: block;
  padding: 12px 5px;
  color: var(--muted);
  font-size: 10px;
  text-align: center;
}
.run-area {
  display: flex;
  padding: 7px 9px;
  border-top: 1px solid var(--line);
  flex-shrink: 0;
}
.run-area .btn {
  display: flex;
  align-items: center;
  justify-content: center;
  gap: 6px;
  white-space: nowrap;
  width: 100%;
  min-height: 29px;
  padding: 5px 8px;
  font-size: 11px;
}

.results {
  overflow: hidden;
}
.result-toolbar {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 6px;
  border-bottom: 1px solid var(--line);
  padding: 7px 9px;
}
.result-toolbar .btn,
.result-toolbar select {
  font-size: 10px;
  padding: 3px 7px;
}
.view-tabs {
  display: flex;
  gap: 4px;
  align-items: center;
}
.view-tabs button {
  display: flex;
  gap: 5px;
  align-items: center;
  border: 0;
  background: transparent;
  color: var(--muted);
  font-size: 10.5px;
  padding: 5px 7px;
  border-radius: 5px;
}
.view-tabs button.on {
  background: var(--accent-soft);
  color: var(--accent);
}
.view-tabs button span {
  font: 9px var(--mono);
  opacity: 0.7;
}
.table-scroll {
  flex: 1;
  overflow: auto;
  min-height: 80px;
  overscroll-behavior: contain;
}
.outdated {
  opacity: 0.55;
}
table {
  width: 100%;
  border-collapse: separate;
  border-spacing: 0;
  font-size: 11px;
  text-align: left;
}
th {
  font-size: 10px;
  font-weight: 500;
  color: var(--muted);
  position: sticky;
  top: 0;
  background: var(--panel);
  z-index: 1;
}
th,
td {
  padding: 7px 10px;
  border-right: 1px solid var(--line);
  border-bottom: 1px solid var(--line);
  max-width: 240px;
  min-width: 80px;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.record-number {
  position: sticky;
  left: 0;
  background: var(--panel);
  z-index: 1;
  min-width: 62px;
  width: 62px;
  text-align: right;
  color: var(--muted);
  font: 10px var(--mono);
  padding-inline: 6px;
}
th.record-number {
  z-index: 2;
}
.inspect {
  display: flex;
  align-items: center;
  justify-content: end;
  width: 100%;
  gap: 4px;
  border: 0;
  background: none;
  color: var(--muted);
  font: 10px var(--mono);
  padding: 0;
  min-height: 17px;
}
.inspect:hover {
  color: var(--accent);
}
td.adjusted {
  background: var(--accent-soft);
  color: var(--text);
  box-shadow: inset 2px 0 0 color-mix(in srgb, var(--accent) 35%, transparent);
}
.removed td:not(.record-number):not(.state-column) {
  opacity: 0.5;
  text-decoration: line-through;
}
.state-column {
  min-width: 90px;
  width: 90px;
}
.state {
  font-size: 10px;
  color: var(--muted);
}
.state.changed {
  color: var(--accent);
}
.no-records {
  height: 100%;
  min-height: 140px;
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: 10px;
  color: var(--muted);
  font-size: 12px;
}
.detail {
  flex-shrink: 0;
  max-height: 220px;
  overflow: auto;
  border-top: 1px solid var(--line);
  background: var(--soft);
}
.detail-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  padding: 7px 10px;
  font-size: 10px;
}
.detail-head b {
  font-weight: 500;
}
.detail-head button {
  font-size: 18px;
  line-height: 1;
}
.detail > p {
  font-size: 10px;
  color: var(--muted);
  margin: 0;
  padding: 0 10px 7px;
}
.detail-table {
  overflow: auto;
}
.detail-table th {
  background: var(--soft);
}
.detail-table td {
  white-space: normal;
  min-width: 100px;
  max-width: 220px;
  vertical-align: top;
}
.detail pre {
  font: 10px/1.65 var(--mono);
  white-space: pre-wrap;
  overflow-wrap: anywhere;
  margin: 0;
}
.pagination {
  display: flex;
  align-items: center;
  gap: 7px;
  padding: 7px 10px;
  font-size: 10px;
  border-top: 1px solid var(--line);
}
.pagination .btn {
  font-size: 10px;
}
.empty-state {
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: 12px;
  padding: 25px;
  min-height: 240px;
  flex: 1;
  text-align: center;
}
.empty-state h3 {
  font-size: 16px;
  font-weight: 500;
}
.empty-state p {
  margin: 0;
  color: var(--muted);
  font-size: 11px;
  max-width: 300px;
}
.empty-glyph {
  display: grid;
  place-items: center;
  width: 58px;
  height: 58px;
  border-radius: 14px;
  color: var(--accent);
  background: var(--accent-soft);
}
.spacer {
  flex: 1;
}
.drop-overlay {
  position: absolute;
  inset: 0;
  z-index: 4;
  display: flex;
  align-items: center;
  justify-content: center;
  flex-direction: column;
  gap: 14px;
  color: var(--accent);
  background: var(--accent-soft);
  border: 2px dashed var(--accent);
  border-radius: var(--radius);
  pointer-events: none;
}
@media (max-width: 900px) {
  .workspace {
    grid-template-columns: 210px minmax(0, 1fr);
  }
  .metrics > div {
    padding: 7px 10px;
  }
  .metrics small {
    grid-column: 1/-1;
  }
  .source-count {
    display: none;
  }
}
@media (max-width: 650px) {
  .cleanup {
    overflow: auto;
  }
  .workspace {
    display: flex;
    flex-direction: column;
    min-height: 0;
    flex: none;
  }
  .rules {
    flex-shrink: 0;
    height: 235px;
    min-height: 235px;
  }
  .rules-scroll {
    min-height: 0;
  }
  .clean-config {
    overflow: auto;
  }
  .results {
    min-height: 350px;
    max-height: 600px;
    flex-shrink: 0;
  }
  .metrics {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }
  .metrics > div:nth-child(3) {
    border-left: 0;
    border-top: 1px solid var(--line);
  }
  .metrics > div:nth-child(4) {
    border-top: 1px solid var(--line);
  }
  .metrics strong {
    font-size: 19px;
  }
  .metrics small {
    grid-column: auto;
  }
  .source-toggle span {
    max-width: 120px;
  }
  .source-options {
    gap: 7px;
  }
  .sheet-picker {
    width: 100%;
  }
}
</style>
