<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref } from "vue";
import { useToolI18n } from "../../toolkit/i18n";
import { usePersisted } from "../../toolkit/persisted";
import { onFilesDropped, pickFiles, pickSavePath, reveal } from "../../toolkit/files";
import { isInApp } from "../../../stores/settings";
import * as OfficeService from "../../../../bindings/github.com/daemonx666/omnikit/internal/tools/officetools/service";
import type { SqlResult, SqlTable } from "../../../../bindings/github.com/daemonx666/omnikit/internal/tools/officetools/models";
import messages from "./messages";
import { cellText, defaultSelect, oneLine, pageInfo, pushHistory, textToRun } from "./sql";

const ID = "data.sql";
const { t, locale } = useToolI18n(messages);
const inApp = isInApp();

const sql = usePersisted(ID, "sql", "");
const history = usePersisted<string[]>(ID, "history", []);
const maxRows = usePersisted(ID, "maxRows", 50000);
const pageSize = usePersisted(ID, "pageSize", 100);

const tables = ref<SqlTable[]>([]);
const open = ref(new Set<string>());
const loading = ref(false);
const running = ref(false);
const result = ref<SqlResult | null>(null);
const rows = ref<unknown[][]>([]);
const page = ref(0);
const error = ref("");
const loadErrors = ref<string[]>([]);
const note = ref("");
const editor = ref<HTMLTextAreaElement | null>(null);
const dragging = ref(false);

const isRows = computed(() => !!result.value && !result.value.message);
const pg = computed(() => pageInfo(page.value, pageSize.value, result.value?.total ?? 0));

let off = () => {};
onMounted(() => {
  if (inApp) void OfficeService.SqlTables().then((x) => (tables.value = x ?? []));
  off = onFilesDropped((p) => {
    if (p.paths.length) void addFiles(p.paths);
  });
});
onBeforeUnmount(() => off());

async function chooseFiles() {
  const p = await pickFiles({ exts: ["csv", "tsv", "txt", "xlsx", "xlsm", "json", "jsonl", "ndjson"], filterName: "CSV / XLSX / JSON", multiple: true });
  if (p.length) await addFiles(p);
}
async function addFiles(paths: string[]) {
  if (!inApp || loading.value || running.value) return;
  loading.value = true;
  loadErrors.value = [];
  try {
    const added = (await OfficeService.SqlLoad(paths)) ?? [];
    loadErrors.value = added.filter((x) => x.error).map((x) => t("loadFail", { name: x.file.split(/[\\/]/).pop() ?? x.name, err: x.error }));
    tables.value = (await OfficeService.SqlTables()) ?? [];
    const first = added.find((x) => !x.error);
    if (first && !sql.value.trim()) sql.value = defaultSelect(first.name);
  } catch (e) {
    error.value = t("failed", { err: String((e as Error)?.message ?? e) });
  } finally {
    loading.value = false;
  }
}
async function dropTable(name: string) {
  try {
    await OfficeService.SqlDrop(name);
    tables.value = (await OfficeService.SqlTables()) ?? [];
  } catch (e) {
    error.value = t("failed", { err: String((e as Error)?.message ?? e) });
  }
}
async function resetAll() {
  await OfficeService.SqlReset();
  tables.value = [];
  result.value = null;
  rows.value = [];
  error.value = "";
  loadErrors.value = [];
}
function toggle(name: string) {
  const s = new Set(open.value);
  if (s.has(name)) s.delete(name);
  else s.add(name);
  open.value = s;
}
function insertSelect(name: string) {
  sql.value = defaultSelect(name);
}

function currentQuery(): string {
  const el = editor.value;
  return el ? textToRun(sql.value, el.selectionStart, el.selectionEnd) : sql.value.trim();
}
async function run() {
  if (!inApp || running.value) return;
  const q = currentQuery();
  if (!q) return;
  running.value = true;
  error.value = "";
  note.value = "";
  history.value = pushHistory(history.value, q);
  try {
    const r = await OfficeService.SqlQuery(q, maxRows.value);
    result.value = r;
    page.value = 0;
    await loadPage();
    // a statement may have created or changed tables
    tables.value = (await OfficeService.SqlTables()) ?? [];
  } catch (e) {
    result.value = null;
    rows.value = [];
    const m = String((e as Error)?.message ?? e);
    error.value = m === "cancelled" ? t("cancelled") : t("failed", { err: m });
  } finally {
    running.value = false;
  }
}
async function cancel() {
  await OfficeService.SqlCancel();
}
async function loadPage() {
  if (!result.value || result.value.message) {
    rows.value = [];
    return;
  }
  rows.value = ((await OfficeService.SqlRows(page.value * pageSize.value, pageSize.value)) ?? []) as unknown[][];
}
async function goPage(delta: number) {
  const p = Math.min(pg.value.pages - 1, Math.max(0, page.value + delta));
  if (p === page.value) return;
  page.value = p;
  await loadPage();
}
async function changePageSize() {
  page.value = 0;
  await loadPage();
}
function onKey(ev: KeyboardEvent) {
  if (ev.key === "Enter" && (ev.metaKey || ev.ctrlKey)) {
    ev.preventDefault();
    void run();
  }
}
function pickHistory(ev: Event) {
  const el = ev.target as HTMLSelectElement;
  const i = Number(el.value);
  if (!Number.isNaN(i) && history.value[i] !== undefined) sql.value = history.value[i];
  el.value = "";
}
async function exportResult(ext: "csv" | "xlsx") {
  if (!inApp || !isRows.value) return;
  const q = currentQuery();
  const path = await pickSavePath(`query-result.${ext}`);
  if (!path) return;
  running.value = true;
  error.value = "";
  note.value = "";
  try {
    const n = await OfficeService.SqlExport(q, path);
    note.value = t("exported", { n: n.toLocaleString(locale.value), path });
    reveal(path);
  } catch (e) {
    const m = String((e as Error)?.message ?? e);
    error.value = m === "cancelled" ? t("cancelled") : t("failed", { err: m });
  } finally {
    running.value = false;
  }
}
</script>

<template>
  <div
    id="sql-page"
    class="sql"
    data-file-drop-target
    @dragenter.prevent="dragging = true"
    @dragleave.self="dragging = false"
    @drop="dragging = false"
  >
    <div class="pane side" :class="{ over: dragging }">
      <div class="pane-head">
        <span>{{ t("tables") }}</span>
        <span class="spacer" />
        <button class="icon-btn" :disabled="!inApp || loading" @click="chooseFiles">{{ t("addFiles") }}</button>
      </div>
      <div class="tables">
        <p v-if="!tables.length" class="hint pad">{{ t("noTables") }}<br />{{ t("drop") }}</p>
        <div v-for="tb in tables" :key="tb.name" class="tbl">
          <div class="tbl-head">
            <button class="icon-btn tw" @click="toggle(tb.name)">{{ open.has(tb.name) ? "▾" : "▸" }}</button>
            <button class="tname mono" :title="t('insert')" @click="insertSelect(tb.name)">{{ tb.name }}</button>
            <span class="muted cnt">{{ t("rows", { n: tb.rows.toLocaleString(locale) }) }}</span>
            <button class="icon-btn" :title="t('drop1')" @click="dropTable(tb.name)">×</button>
          </div>
          <ul v-if="open.has(tb.name)" class="cols">
            <li v-for="c in tb.columns" :key="c.name"><span class="mono">{{ c.name }}</span><small class="muted">{{ c.type }}</small></li>
          </ul>
        </div>
        <p v-for="e in loadErrors" :key="e" class="hint danger pad">{{ e }}</p>
      </div>
      <div class="side-foot">
        <p v-if="!inApp" class="hint danger">{{ t("needApp") }}</p>
        <p v-if="loading" class="hint">{{ t("loading") }}</p>
        <button class="btn" :disabled="!tables.length" @click="resetAll">{{ t("reset") }}</button>
        <p class="hint">{{ t("note") }}</p>
      </div>
    </div>

    <div class="main">
      <div class="pane editor">
        <textarea
          ref="editor"
          v-model="sql"
          class="sql-text mono"
          spellcheck="false"
          :placeholder="t('editorPh')"
          @keydown="onKey"
        />
        <div class="pane-head runbar">
          <button v-if="!running" class="btn primary" :disabled="!inApp || !sql.trim()" @click="run">{{ t("run") }}</button>
          <button v-else class="btn" @click="cancel">{{ t("cancel") }}</button>
          <small class="muted">{{ t("runHint") }}</small>
          <span class="spacer" />
          <select class="hist" :disabled="!history.length" @change="pickHistory">
            <option value="">{{ t("historyPh") }}</option>
            <option v-for="(h, i) in history" :key="i" :value="i">{{ oneLine(h) }}</option>
          </select>
          <label class="inline">{{ t("maxRows") }}
            <select v-model.number="maxRows">
              <option :value="1000">1,000</option>
              <option :value="10000">10,000</option>
              <option :value="50000">50,000</option>
              <option :value="200000">200,000</option>
            </select>
          </label>
          <button class="btn" :disabled="!isRows || running" @click="exportResult('csv')">{{ t("exportCsv") }}</button>
          <button class="btn" :disabled="!isRows || running" @click="exportResult('xlsx')">{{ t("exportXlsx") }}</button>
        </div>
      </div>

      <div class="pane results">
        <div class="grid-wrap">
          <table v-if="isRows && result && result.columns?.length" class="data">
            <thead>
              <tr>
                <th class="idx">#</th>
                <th v-for="c in result.columns" :key="c">{{ c }}</th>
              </tr>
            </thead>
            <tbody>
              <tr v-for="(r, i) in rows" :key="i">
                <td class="idx muted">{{ page * pageSize + i + 1 }}</td>
                <td v-for="(v, j) in r" :key="j" :class="{ num: typeof v === 'number', nul: v === null }" :title="cellText(v)">
                  <template v-if="v === null"><span class="muted">NULL</span></template>
                  <template v-else>{{ cellText(v) }}</template>
                </td>
              </tr>
            </tbody>
          </table>
          <p v-if="isRows && result && !result.total" class="hint pad">{{ t("emptyResult") }}</p>
          <p v-if="error" class="danger pad err">{{ error }}</p>
          <p v-else-if="result?.message" class="ok pad">{{ t("okMessage", { n: result.message.split("·")[1]?.trim() ?? "0", ms: result.elapsedMs }) }}</p>
        </div>
        <div class="pane-head foot">
          <template v-if="isRows && result">
            <span class="muted">{{ t("resultRows", { n: result.total.toLocaleString(locale), ms: result.elapsedMs }) }}</span>
            <span v-if="result.truncated" class="danger">· {{ t("truncated", { n: result.total.toLocaleString(locale) }) }}</span>
          </template>
          <span v-if="running" class="muted">{{ t("running") }}</span>
          <span v-if="note" class="ok">{{ note }}</span>
          <span class="spacer" />
          <template v-if="isRows && result && result.total > 0">
            <label class="inline">{{ t("perPage") }}
              <select v-model.number="pageSize" @change="changePageSize">
                <option :value="50">50</option>
                <option :value="100">100</option>
                <option :value="500">500</option>
              </select>
            </label>
            <button class="icon-btn" :title="t('prev')" :disabled="page === 0" @click="goPage(-1)">‹</button>
            <span class="muted pgtxt">{{ t("page", { from: pg.from.toLocaleString(locale), to: pg.to.toLocaleString(locale), total: result.total.toLocaleString(locale) }) }}</span>
            <button class="icon-btn" :title="t('next')" :disabled="page >= pg.pages - 1" @click="goPage(1)">›</button>
          </template>
        </div>
      </div>
    </div>
  </div>
</template>

<style scoped>
.sql {
  flex: 1;
  min-height: 0;
  display: grid;
  grid-template-columns: 250px minmax(0, 1fr);
  gap: 12px;
}
.side {
  display: flex;
  flex-direction: column;
  min-height: 0;
}
.side.over {
  outline: 2px dashed var(--accent);
  outline-offset: -4px;
}
.tables {
  flex: 1;
  overflow: auto;
  min-height: 0;
}
.pad {
  padding: 8px 10px;
}
.tbl-head {
  display: flex;
  align-items: center;
  gap: 2px;
  padding: 2px 4px;
  border-bottom: 1px solid var(--line);
}
.tw {
  padding: 0 4px;
  font-size: 11px;
}
.tname {
  flex: 1;
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  text-align: left;
  border: 0;
  background: none;
  padding: 4px;
  color: var(--accent);
  cursor: pointer;
}
.tname:hover {
  text-decoration: underline;
}
.cnt {
  font-size: 11px;
  white-space: nowrap;
}
.cols {
  list-style: none;
  margin: 0;
  padding: 2px 8px 6px 28px;
  border-bottom: 1px solid var(--line);
  font-size: 12px;
}
.cols li {
  display: flex;
  justify-content: space-between;
  gap: 8px;
  padding: 1px 0;
}
.cols li .mono {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.side-foot {
  padding: 8px 10px;
  border-top: 1px solid var(--line);
  display: flex;
  flex-direction: column;
  gap: 6px;
}
.side-foot .hint {
  font-size: 11px;
  line-height: 1.35;
  margin: 0;
}
.main {
  display: flex;
  flex-direction: column;
  gap: 12px;
  min-width: 0;
  min-height: 0;
}
.editor {
  flex: none;
  display: flex;
  flex-direction: column;
}
.sql-text {
  height: 132px;
  resize: vertical;
  min-height: 60px;
  border: 0;
  outline: none;
  background: transparent;
  color: var(--text);
  padding: 10px 12px;
  font-size: 13px;
  line-height: 1.5;
}
.runbar {
  border-top: 1px solid var(--line);
  border-bottom: 0;
  flex-wrap: wrap;
}
.hist {
  max-width: 190px;
  font-size: 12px;
}
.inline {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  font-size: 12px;
  color: var(--muted);
}
.inline select {
  font-size: 12px;
}
.results {
  flex: 1;
  min-height: 0;
  display: flex;
  flex-direction: column;
}
.grid-wrap {
  flex: 1;
  overflow: auto;
  min-height: 0;
}
.grid-wrap table {
  min-width: 100%;
}
.grid-wrap th,
.grid-wrap td {
  max-width: 320px;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.grid-wrap thead th {
  position: sticky;
  top: 0;
  background: var(--panel);
  z-index: 1;
}
.idx {
  width: 44px;
  text-align: right;
  font-variant-numeric: tabular-nums;
  font-size: 11px;
}
.err {
  white-space: pre-wrap;
  font-family: var(--mono);
  font-size: 12px;
}
.foot {
  border-top: 1px solid var(--line);
  border-bottom: 0;
  min-height: 34px;
}
.pgtxt {
  min-width: 90px;
  text-align: center;
  font-variant-numeric: tabular-nums;
}
</style>
