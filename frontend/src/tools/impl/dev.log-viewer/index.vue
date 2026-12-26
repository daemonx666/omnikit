<script setup lang="ts">
import { useEditorId, useWorkingDocument } from "../../../workbench/tools/workingDocument";
import { receiveFiles } from "../../../workbench/tools/openFiles";
import { computed, onBeforeUnmount, ref, shallowRef, watch } from "vue";
import { useToolI18n } from "../../toolkit/i18n";
import CopyButton from "../../toolkit/CopyButton.vue";
import { saveFile } from "../../toolkit/file";
import { onFilesDropped, pickFiles, readFileBytes, statFile, baseName } from "../../toolkit/files";
import { isInApp } from "../../../stores/settings";
import { takePendingInput } from "../../../stores/handoff";
import messages from "./messages";
import {
  parseLogs,
  filterLogs,
  logStats,
  exportLogSelection,
  logDetails,
  LogError,
  LEVELS,
  MAX_LOG_BYTES,
  type LogEntry,
  type LogLevel,
  type LogMode,
} from "./log";
const { t, locale } = useToolI18n(messages);
const editorId = useEditorId();
const text = ref(""),
  mode = ref<LogMode>("auto"),
  loadedMode = ref<"text" | "jsonl">("text");
const entries = shallowRef<LogEntry[]>([]),
  selected = shallowRef<LogEntry | null>(null);
const source = ref(""),
  blank = ref(0),
  busy = ref(false),
  error = ref(""),
  feedback = ref(""),
  editor = ref(false),
  dragging = ref(false);
useWorkingDocument(
  () => !!(text.value || entries.value.length || busy.value),
  () => source.value.split(/[\\/]/).pop() || "",
);
const query = ref(""),
  debouncedQuery = ref(""),
  level = ref<LogLevel | "" | "errors">(""),
  caseSensitive = ref(false),
  invalidOnly = ref(false),
  page = ref(1),
  exportFormat = ref<"text" | "jsonl">("text");
const fileInput = ref<HTMLInputElement | null>(null),
  searchInput = ref<HTMLInputElement | null>(null);
let loadSequence = 0,
  searchTimer: ReturnType<typeof setTimeout> | undefined;
watch(query, () => {
  clearTimeout(searchTimer);
  searchTimer = setTimeout(() => {
    debouncedQuery.value = query.value;
  }, 150);
});
const stats = computed(() => logStats(entries.value));
const selectedDetail = computed(() => (selected.value ? logDetails(selected.value) : null));
const filtered = computed(() =>
  filterLogs(entries.value, {
    query: debouncedQuery.value,
    level: level.value,
    caseSensitive: caseSensitive.value,
    invalidOnly: invalidOnly.value,
  }),
);
const pages = computed(() => Math.max(1, Math.ceil(filtered.value.length / 200)));
const rows = computed(() => filtered.value.slice((page.value - 1) * 200, page.value * 200));
watch([debouncedQuery, level, caseSensitive, invalidOnly], () => {
  page.value = 1;
});
const fmt = (n: number) => n.toLocaleString(locale.value);
function resetFilters() {
  query.value = "";
  debouncedQuery.value = "";
  level.value = "";
  caseSensitive.value = false;
  invalidOnly.value = false;
  page.value = 1;
}
async function load(value: string, name: string, sequence = ++loadSequence) {
  busy.value = true;
  error.value = "";
  feedback.value = "";
  await new Promise((resolve) => setTimeout(resolve, 0));
  if (sequence !== loadSequence) return;
  try {
    const parsed = parseLogs(value, mode.value);
    entries.value = parsed.entries;
    blank.value = parsed.blankLines;
    loadedMode.value = parsed.mode;
    text.value = value;
    source.value = name;
    selected.value = null;
    resetFilters();
    editor.value = false;
    feedback.value = t("loaded", { n: fmt(parsed.entries.length), mode: t(parsed.mode) });
  } catch (e) {
    error.value = t(e instanceof LogError ? e.code : "readError");
  } finally {
    if (sequence === loadSequence) busy.value = false;
  }
}
async function openBrowserFile(file: File) {
  const sequence = ++loadSequence;
  busy.value = true;
  error.value = "";
  try {
    if (file.size > MAX_LOG_BYTES) throw new LogError("size");
    const value = new TextDecoder("utf-8", { fatal: true }).decode(await file.arrayBuffer());
    if (sequence === loadSequence) await load(value, file.name, sequence);
  } catch (e) {
    if (sequence === loadSequence) error.value = t(e instanceof LogError ? e.code : "readError");
  } finally {
    if (sequence === loadSequence) busy.value = false;
  }
}
async function openNative(paths: string[]) {
  if (paths.length !== 1) {
    error.value = t("oneFile");
    return;
  }
  const sequence = ++loadSequence;
  busy.value = true;
  error.value = "";
  try {
    const info = await statFile(paths[0]!);
    if (info.size > MAX_LOG_BYTES) throw new LogError("size");
    const bytes = await readFileBytes(paths[0]!, MAX_LOG_BYTES);
    if (bytes.byteLength > MAX_LOG_BYTES) throw new LogError("size");
    const value = new TextDecoder("utf-8", { fatal: true }).decode(bytes);
    if (sequence === loadSequence) await load(value, baseName(paths[0]!), sequence);
  } catch (e) {
    if (sequence === loadSequence) error.value = t(e instanceof LogError ? e.code : "readError");
  } finally {
    if (sequence === loadSequence) busy.value = false;
  }
}
async function open() {
  try {
    if (isInApp()) {
      const paths = await pickFiles({ exts: ["log", "txt", "jsonl", "ndjson", "json", "out"], multiple: false });
      if (paths.length) await openNative(paths);
    } else fileInput.value?.click();
  } catch {
    error.value = t("readError");
  }
}
function chosen(event: Event) {
  const el = event.target as HTMLInputElement;
  const file = el.files?.[0];
  if (file) void openBrowserFile(file);
  el.value = "";
}
function dropped(event: DragEvent) {
  dragging.value = false;
  const files = event.dataTransfer?.files;
  if (!files?.length) return;
  if (files.length !== 1) {
    error.value = t("oneFile");
    return;
  }
  void openBrowserFile(files[0]!);
}
const logRoot = ref<HTMLElement>();
const stopDrop = onFilesDropped((payload) => {
  if (logRoot.value && !logRoot.value.closest("[inert]") && payload.target === "ops-log-drop")
    void openNative(payload.paths);
});
onBeforeUnmount(() => {
  stopDrop();
  clearTimeout(searchTimer);
  loadSequence++;
});
function clear() {
  loadSequence++;
  busy.value = false;
  text.value = "";
  entries.value = [];
  selected.value = null;
  source.value = "";
  blank.value = 0;
  error.value = "";
  feedback.value = "";
  resetFilters();
}
async function download() {
  error.value = "";
  clearTimeout(searchTimer);
  debouncedQuery.value = query.value;
  try {
    const format = exportFormat.value;
    const snapshot = exportLogSelection(
      entries.value,
      {
        query: query.value,
        level: level.value,
        caseSensitive: caseSensitive.value,
        invalidOnly: invalidOnly.value,
      },
      format,
    );
    if (!snapshot.count) {
      feedback.value = t("noMatches");
      return;
    }
    const path = await saveFile(format === "text" ? "filtered.log" : "filtered.jsonl", snapshot.text);
    if (path) feedback.value = t("saved");
  } catch {
    error.value = t("exportError");
  }
}
function sample() {
  mode.value = "auto";
  void load(
    [
      '{"timestamp":"2026-12-26T10:20:00.112Z","level":"info","service":"gateway","message":"Listening on :8080"}',
      '{"timestamp":"2026-12-26T10:20:01.031Z","level":"info","service":"gateway","message":"GET /health 200 · 4ms"}',
      '{"timestamp":"2026-12-26T10:20:02.480Z","level":"warn","service":"worker","message":"Queue latency above 250ms","queue":"events"}',
      '{"timestamp":"2026-12-26T10:20:03.620Z","level":"error","service":"worker","message":"Upstream request timed out","request_id":"req_demo_42","duration_ms":5000}',
      '{"timestamp":"2026-12-26T10:20:04.108Z","level":"debug","service":"worker","message":"Retry scheduled","attempt":2}',
      '{"timestamp":"2026-12-26T10:20:05.220Z","level":"info","service":"worker","message":"Connection restored"}',
    ].join("\n"),
    "example.jsonl",
  );
}
function focusSearch() {
  searchInput.value?.focus();
  searchInput.value?.select();
}
const pending = takePendingInput("dev.log-viewer");
const [file] = receiveFiles("dev.log-viewer");
if (file) void (typeof file === "string" ? openNative([file]) : openBrowserFile(file));
else if (pending) void load(pending, t("pasteSource"));
</script>
<template>
  <div
    ref="logRoot"
    :id="editorId('ops-log-drop')"
    class="tool-page log-viewer"
    data-file-drop-target
    @dragover.prevent="dragging = true"
    @dragleave.self="dragging = false"
    @drop.prevent="dropped"
    @keydown.meta.f.prevent="focusSearch"
    @keydown.ctrl.f.prevent="focusSearch"
    @keydown.meta.enter.prevent="load(text, t('pasteSource'))"
    @keydown.ctrl.enter.prevent="load(text, t('pasteSource'))"
  >
    <div class="toolbar">
      <button class="btn primary" :disabled="busy" @click="open">{{ busy ? t("loading") : t("open") }}</button><button
        class="btn"
        @click="editor = !editor"
      >
        {{ editor ? t("cancel") : t("paste") }}</button
      ><button class="btn" :disabled="busy" @click="sample">{{ t("example") }}</button><span class="spacer" /><button
        class="icon-btn"
        :disabled="!source && !text"
        @click="clear"
      >
        {{ t("clear") }}
      </button>
    </div>
    <input ref="fileInput" type="file" hidden accept=".log,.txt,.jsonl,.ndjson,.json,.out" @change="chosen" />
    <section v-if="editor" class="pane editor">
      <textarea
        v-model="text"
        :maxlength="MAX_LOG_BYTES"
        :aria-label="t('paste')"
        :placeholder="t('placeholder')"
        spellcheck="false"
      />
      <div class="editor-footer">
        <label
          >{{ t("format") }}
          <select v-model="mode">
            <option value="auto">{{ t("auto") }}</option>
            <option value="text">{{ t("text") }}</option>
            <option value="jsonl">JSONL</option>
          </select></label
        ><small>{{ t("editorHint") }}</small
        ><span class="spacer" /><button
          class="btn primary"
          :disabled="busy || !text.trim()"
          @click="load(text, t('pasteSource'))"
        >
          {{ t("load") }}
        </button>
      </div>
    </section>
    <p v-if="error" class="notice danger" role="alert">{{ error }}</p>
    <p v-else-if="feedback" class="notice muted" role="status">{{ feedback }}</p>
    <p v-if="stats.limited" class="notice muted" role="status">{{ t("structuredRecords", { n: fmt(stats.limited) }) }}</p>
    <template v-if="source"
      ><div class="metrics">
        <div>
          <span>{{ t("total") }}</span><strong>{{ fmt(stats.total) }}</strong>
        </div>
        <button :class="{ active: level === 'errors' }" @click="level = level === 'errors' ? '' : 'errors'">
          <span>{{ t("errors") }}</span><strong class="danger">{{
            fmt(stats.levels.error + stats.levels.fatal)
          }}</strong></button
        ><button :class="{ active: level === 'warn' }" @click="level = level === 'warn' ? '' : 'warn'">
          <span>{{ t("warnings") }}</span><strong class="warning">{{ fmt(stats.levels.warn) }}</strong></button
        ><button :class="{ active: invalidOnly }" :disabled="loadedMode !== 'jsonl'" @click="invalidOnly = !invalidOnly">
          <span>{{ t("invalid") }}</span><strong :class="{ danger: stats.invalid }">{{ fmt(stats.invalid) }}</strong>
        </button>
      </div>
      <section class="pane search-panel">
        <div class="search-row">
          <input
            ref="searchInput"
            v-model="query"
            type="text"
            :placeholder="t('search')"
            :aria-label="t('search')"
            @keydown.esc="query = ''"
          /><label><input v-model="caseSensitive" type="checkbox" />{{ t("case") }}</label
          ><label v-if="loadedMode === 'jsonl'"><input v-model="invalidOnly" type="checkbox" />{{ t("onlyInvalid") }}</label>
        </div>
        <div class="levels">
          <button :class="{ on: level === '' }" @click="level = ''">
            {{ t("all") }} <b>{{ fmt(stats.total) }}</b></button
          ><button v-for="l in LEVELS" :key="l" :class="{ on: level === l }" @click="level = level === l ? '' : l">
            {{ t(l) }} <b>{{ fmt(stats.levels[l]) }}</b>
          </button>
        </div>
      </section>
      <div class="workspace" :class="{ inspecting: selected }">
        <section class="pane results">
          <div class="results-head">
            <span class="filename" :title="source">{{ source }}</span><span class="format-badge">{{
              loadedMode.toUpperCase()
            }}</span
            ><span class="spacer" /><span>{{ t("matches", { n: fmt(filtered.length), total: fmt(stats.total) }) }}</span
            ><select v-model="exportFormat" :aria-label="t('export')">
              <option value="text">{{ t("exportText") }}</option>
              <option value="jsonl">{{ t("exportJson") }}</option></select
            ><button class="btn" :disabled="!entries.length" @click="download">{{ t("export") }}</button>
          </div>
          <div v-if="rows.length" class="table-scroll">
            <table>
              <thead>
                <tr>
                  <th class="line-col">{{ t("line") }}</th>
                  <th class="level-col">{{ t("level") }}</th>
                  <th class="time-col">{{ t("timestamp") }}</th>
                  <th>{{ t("message") }}</th>
                </tr>
              </thead>
              <tbody>
                <tr
                  v-for="entry in rows"
                  :key="entry.line"
                  tabindex="0"
                  :class="{ selected: selected?.line === entry.line, invalid: entry.invalidJson }"
                  :aria-label="t('select', { n: entry.line })"
                  @click="selected = entry"
                  @keydown.enter.prevent="selected = entry"
                  @keydown.space.prevent="selected = entry"
                >
                  <td class="line-col">{{ entry.line }}</td>
                  <td>
                    <span class="level" :class="entry.level">{{ entry.level.toUpperCase() }}</span>
                  </td>
                  <td class="time-cell" :title="entry.timestamp">{{ entry.timestamp || "—" }}</td>
                  <td class="message-cell" :title="entry.message.slice(0, 2000)">
                    <span v-if="entry.invalidJson" class="danger">! </span>{{ entry.message.slice(0, 1500) }}
                  </td>
                </tr>
              </tbody>
            </table>
          </div>
          <div v-else class="no-matches">
            <b>{{ t("noMatches") }}</b><button class="btn" @click="resetFilters">{{ t("reset") }}</button>
          </div>
          <footer class="pagination">
            <span>{{ t("page", { page: page, total: pages }) }}</span><span v-if="blank" class="muted">{{
              t("blank", { n: blank })
            }}</span
            ><span class="spacer" /><button class="btn" :disabled="page <= 1" @click="page--">{{ t("previous") }}</button
            ><button class="btn" :disabled="page >= pages" @click="page++">{{ t("next") }}</button>
          </footer>
        </section>
        <aside v-if="selected" class="pane detail">
          <div class="detail-head">
            <h3>
              {{ t("detail") }} <span class="muted">#{{ selected.line }}</span>
            </h3>
            <button class="icon-btn" :aria-label="t('close')" @click="selected = null">×</button>
          </div>
          <div class="detail-actions">
            <span class="level" :class="selected.level">{{ selected.level.toUpperCase() }}</span><CopyButton
              :text="selected.raw"
              :label="t('copy')"
            />
          </div>
          <div class="detail-scroll">
            <p v-if="selected.invalidJson" class="danger">{{ t("jsonWarning") }}</p>
            <h4>{{ t("raw") }}</h4>
            <pre class="selectable">{{ selected.raw }}</pre>
            <p v-if="selectedDetail?.limited" class="hint" role="status">{{ t("structuredLimit") }}</p>
            <template v-if="selectedDetail?.text !== null && selectedDetail?.text !== undefined"
              ><h4>{{ t("parsed") }}</h4>
              <pre class="selectable">{{ selectedDetail.text }}</pre>
            </template>
          </div>
        </aside>
      </div>
      <div class="footnote">
        <span>{{ t("pageLimit") }}</span><span>{{ t("timestampNote") }}</span>
      </div>
    </template>
    <section v-else class="pane empty-state">
      <span class="empty-icon">≋</span>
      <h3>{{ t("empty") }}</h3>
      <p>{{ t("emptyHint") }}</p>
      <div>
        <button class="btn primary" :disabled="busy" @click="open">{{ t("open") }}</button><button
          class="btn"
          @click="sample"
        >
          {{ t("example") }}
        </button>
      </div>
      <small>{{ t("limits") }}</small>
    </section>
    <div v-if="dragging" class="drop-overlay"><span>↓</span>{{ t("drop") }}</div>
  </div>
</template>
<style scoped>
.log-viewer {
  position: relative;
  gap: 10px;
}
.hero {
  display: flex;
  justify-content: space-between;
  align-items: center;
  gap: 12px;
}
.eyebrow {
  font-size: 10px;
  letter-spacing: 0.12em;
  font-weight: 700;
  color: var(--accent);
}
h2 {
  font-size: 22px;
  letter-spacing: -0.5px;
  margin: 3px 0;
}
h3 {
  font-size: 13px;
  margin: 0;
}
.hero p {
  margin: 0;
  font-size: 12px;
  color: var(--muted);
}
.privacy {
  color: var(--ok);
  font-size: 11px;
  white-space: nowrap;
}
.toolbar {
  display: flex;
  align-items: center;
  gap: 8px;
}
.editor {
  flex-shrink: 0;
}
.editor textarea {
  height: 140px;
  resize: vertical;
  min-height: 80px;
  border: 0;
  background: var(--panel);
  color: var(--text);
  font: 12px/1.6 var(--mono);
  padding: 12px;
  border-radius: var(--radius);
}
.editor-footer {
  display: flex;
  align-items: center;
  gap: 10px;
  padding: 7px 10px;
  border-top: 1px solid var(--line);
  font-size: 11px;
}
.editor-footer small {
  font-size: 10px;
  color: var(--muted);
}
.notice {
  margin: 0;
  font-size: 12px;
  flex-shrink: 0;
}
.metrics {
  display: grid;
  grid-template-columns: repeat(4, minmax(0, 1fr));
  gap: 10px;
}
.metrics > div,
.metrics > button {
  display: flex;
  flex-direction: column;
  align-items: flex-start;
  gap: 5px;
  background: var(--panel);
  border: 1px solid var(--line);
  border-radius: var(--radius);
  padding: 10px 13px;
  text-align: left;
  color: var(--text);
}
.metrics button:disabled {
  opacity: 0.5;
  cursor: default;
}
.metrics .active {
  border-color: var(--accent);
  background: var(--accent-soft);
}
.metrics span {
  font-size: 11px;
  color: var(--muted);
}
.metrics strong {
  font-size: 23px;
  line-height: 1.2;
  font-weight: 600;
  font-variant-numeric: tabular-nums;
}
.warning {
  color: var(--muted);
}
.search-panel {
  padding: 10px 12px;
  gap: 8px;
  flex-shrink: 0;
}
.search-row {
  display: flex;
  gap: 12px;
  align-items: center;
}
.search-row > input {
  flex: 1;
  min-width: 100px;
  background: var(--soft);
  padding: 7px 10px;
}
.search-row label {
  display: flex;
  align-items: center;
  gap: 4px;
  font-size: 11px;
  white-space: nowrap;
}
.levels {
  display: flex;
  align-items: center;
  gap: 5px;
  flex-wrap: wrap;
}
.levels button {
  border: 1px solid transparent;
  background: none;
  color: var(--muted);
  border-radius: 5px;
  padding: 2px 7px;
  font-size: 10px;
}
.levels b {
  font-size: 9px;
  font-weight: 500;
  opacity: 0.7;
  margin-left: 3px;
}
.levels button.on {
  background: var(--accent-soft);
  color: var(--accent);
  border-color: var(--accent);
}
.workspace {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  gap: 10px;
  flex: 1;
  min-height: 180px;
}
.workspace.inspecting {
  grid-template-columns: minmax(0, 1fr) minmax(260px, 35%);
}
.results-head {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 7px;
  padding: 8px 10px;
  border-bottom: 1px solid var(--line);
  font-size: 10px;
  color: var(--muted);
}
.results-head .btn,
.results-head select {
  font-size: 10px;
}
.filename {
  max-width: 180px;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  color: var(--text);
  font-size: 11px;
}
.format-badge {
  background: var(--soft);
  border: 1px solid var(--line);
  padding: 1px 4px;
  border-radius: 4px;
  font-size: 9px;
  letter-spacing: 0.04em;
}
.table-scroll {
  flex: 1;
  overflow: auto;
  min-height: 0;
}
table {
  width: 100%;
  table-layout: fixed;
  border-collapse: collapse;
  font: 11px/1.6 var(--mono);
}
th {
  background: var(--panel);
  color: var(--muted);
  text-align: left;
  font:
    10px/1.6 -apple-system,
    BlinkMacSystemFont,
    "Segoe UI",
    sans-serif;
  position: sticky;
  top: 0;
  z-index: 1;
}
th,
td {
  padding: 7px 8px;
  border-bottom: 1px solid var(--line);
  white-space: nowrap;
}
tr {
  cursor: pointer;
}
tr:hover td {
  background: var(--soft);
}
tr.selected td {
  background: var(--accent-soft);
}
.line-col {
  width: 48px;
  text-align: right;
  color: var(--muted);
  font-size: 10px;
}
.level-col {
  width: 74px;
}
.time-col {
  width: 178px;
}
.time-cell {
  overflow: hidden;
  text-overflow: ellipsis;
  color: var(--muted);
  font-size: 10px;
}
.message-cell {
  overflow: hidden;
  text-overflow: ellipsis;
}
.level {
  font: 9px/1.6 var(--mono);
  color: var(--muted);
  padding: 2px 5px;
  background: var(--soft);
  border-radius: 3px;
  white-space: nowrap;
}
.level.error,
.level.fatal {
  color: var(--danger);
}
.level.warn {
  color: var(--text);
  border-bottom: 1px solid var(--muted);
}
.level.info {
  color: var(--accent);
}
.level.debug,
.level.trace {
  opacity: 0.75;
}
.pagination {
  display: flex;
  gap: 8px;
  align-items: center;
  padding: 8px 10px;
  font-size: 10px;
  border-top: 1px solid var(--line);
}
.pagination .btn {
  font-size: 10px;
}
.no-matches {
  flex: 1;
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: 12px;
  min-height: 140px;
  color: var(--muted);
  font-size: 12px;
}
.detail {
  overflow: hidden;
}
.detail-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  padding: 8px 12px;
  border-bottom: 1px solid var(--line);
}
.detail-head .icon-btn {
  font-size: 20px;
  line-height: 1;
}
.detail-actions {
  padding: 8px 12px;
  display: flex;
  justify-content: space-between;
  align-items: center;
  gap: 6px;
}
.detail-actions .btn {
  font-size: 10px;
}
.detail-scroll {
  padding: 0 12px 12px;
  overflow: auto;
}
.detail-scroll h4 {
  font-size: 11px;
  color: var(--muted);
  margin: 12px 0 6px;
  font-weight: 500;
}
.detail-scroll pre {
  margin: 0;
  background: var(--soft);
  border: 1px solid var(--line);
  padding: 10px;
  border-radius: 6px;
  font: 11px/1.7 var(--mono);
  white-space: pre-wrap;
  overflow-wrap: anywhere;
}
.detail-scroll p {
  font-size: 11px;
}
.footnote {
  display: flex;
  justify-content: space-between;
  gap: 12px;
  flex-wrap: wrap;
  color: var(--muted);
  font-size: 10px;
}
.empty-state {
  flex: 1;
  min-height: 300px;
  align-items: center;
  justify-content: center;
  gap: 14px;
  text-align: center;
  padding: 24px;
}
.empty-icon {
  display: flex;
  align-items: center;
  justify-content: center;
  width: 64px;
  height: 64px;
  background: var(--accent-soft);
  color: var(--accent);
  border: 1px solid var(--line);
  border-radius: 18px;
  font: 48px/1 var(--mono);
}
.empty-state h3 {
  font-size: 18px;
}
.empty-state p {
  color: var(--muted);
  font-size: 12px;
  max-width: 380px;
  margin: 0;
}
.empty-state > div {
  display: flex;
  gap: 8px;
}
.empty-state small {
  color: var(--muted);
  font-size: 10px;
  max-width: 420px;
}
.drop-overlay {
  position: absolute;
  inset: 0;
  z-index: 10;
  display: flex;
  flex-direction: column;
  justify-content: center;
  align-items: center;
  gap: 16px;
  background: var(--accent-soft);
  border: 2px dashed var(--accent);
  border-radius: var(--radius);
  color: var(--accent);
  font-size: 17px;
  pointer-events: none;
}
.drop-overlay span {
  font-size: 50px;
}
@media (max-width: 1000px) {
  .workspace.inspecting {
    grid-template-columns: minmax(0, 1fr) minmax(250px, 40%);
  }
  .inspecting .time-col,
  .inspecting .time-cell {
    display: none;
  }
  .privacy {
    display: none;
  }
  .editor-footer small {
    display: none;
  }
}
@media (max-width: 750px) {
  .log-viewer {
    overflow: auto;
  }
  .workspace {
    min-height: 400px;
    flex-shrink: 0;
  }
  .workspace.inspecting {
    grid-template-columns: 1fr;
  }
  .detail {
    max-height: 350px;
  }
  .metrics {
    gap: 6px;
  }
  .metrics > button,
  .metrics > div {
    padding: 8px;
  }
  .metrics strong {
    font-size: 20px;
  }
  .time-col,
  .time-cell {
    display: none;
  }
  .search-row {
    flex-wrap: wrap;
    gap: 8px;
  }
  .search-row > input {
    flex-basis: 100%;
  }
  .hero h2 {
    font-size: 19px;
  }
}
</style>
