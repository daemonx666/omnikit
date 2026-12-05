<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from "vue";
import { useToolI18n } from "../../toolkit/i18n";
import { usePersisted } from "../../toolkit/persisted";
import { formatBytes, onFilesDropped, pickFiles, pickSavePath } from "../../toolkit/files";
import { isInApp } from "../../../stores/settings";
import * as OfficeService from "../../../../bindings/github.com/daemonx666/omnikit/internal/tools/officetools/service";
import type { CsvInfo, CsvRow } from "../../../../bindings/github.com/daemonx666/omnikit/internal/tools/officetools/models";
import messages from "./messages";
import { chunksFor, ensureRowVisible, virtualWindow } from "./vscroll";

const ID = "data.csv-editor";
const { t, locale } = useToolI18n(messages);
const inApp = isInApp();
const ROW_H = 26;
const HEAD_H = 30;
const GUTTER = 58;
const CHUNK = 200;

const info = ref<CsvInfo | null>(null);
const total = ref(0);
const dirty = ref(false);
const edits = ref(0);
const error = ref("");
const busy = ref(false);
const justSaved = ref(false);

const filter = ref("");
const filterCol = ref(-1);
const sortCol = ref(-1);
const sortDesc = ref(false);
const onlyVisible = ref(false);
const colW = usePersisted(ID, "colW", 160);

const scroller = ref<HTMLElement | null>(null);
const scrollTop = ref(0);
const scrollLeft = ref(0);
const viewH = ref(400);
const bodyH = computed(() => Math.max(ROW_H, viewH.value - HEAD_H));

const cache = ref(new Map<number, CsvRow[]>());
const pending = new Set<number>();
let gen = 0;

const selected = ref(new Set<number>());
const lastSelIndex = ref(-1);
const editing = ref<{ r: number; c: number; id: number } | null>(null);
const editHeader = ref<number | null>(null);
const editValue = ref("");
let editEl: HTMLTextAreaElement | null = null;
const setEdit = (el: unknown) => {
  if (el) editEl = el as HTMLTextAreaElement;
};
// A blur caused by our own Enter / Tab / Esc handling must not commit again.
let suppressBlur = false;
function quiet() {
  suppressBlur = true;
  setTimeout(() => (suppressBlur = false), 120);
}
function onBlur() {
  if (!suppressBlur) void commitEdit();
}
const confirmBar = ref<{ kind: "overwrite" | "discard"; run: () => void } | null>(null);
const dragging = ref(false);

const win = computed(() => virtualWindow(scrollTop.value, bodyH.value, total.value, ROW_H));
const cols = computed(() => info.value?.cols ?? 0);
const innerW = computed(() => GUTTER + cols.value * colW.value);
const rowsToDraw = computed(() => {
  const out: { r: number; row: CsvRow | undefined }[] = [];
  for (let r = win.value.first; r < win.value.end; r++) out.push({ r, row: cache.value.get(Math.floor(r / CHUNK))?.[r % CHUNK] });
  return out;
});
const filtered = computed(() => filter.value.trim() !== "");
const header = computed(() => info.value?.header ?? []);

function show(s: string): string {
  return s.length > 300 ? s.slice(0, 300) + "…" : s.replace(/\r?\n/g, "↵");
}
function fail(e: unknown) {
  error.value = t("failed", { err: String((e as Error)?.message ?? e) });
}

// ---- data loading -------------------------------------------------------
function invalidate() {
  gen++;
  cache.value = new Map();
  pending.clear();
  void ensure();
}
async function ensure() {
  if (!inApp || !info.value) return;
  const g = gen;
  for (const c of chunksFor(win.value.first, win.value.end, CHUNK)) {
    if (cache.value.has(c) || pending.has(c)) continue;
    pending.add(c);
    OfficeService.CsvRows(c * CHUNK, CHUNK)
      .then((rows) => {
        if (g !== gen) return;
        const m = new Map(cache.value);
        m.set(c, rows ?? []);
        cache.value = m;
      })
      .catch(fail)
      .finally(() => pending.delete(c));
  }
}
watch(() => [win.value.first, win.value.end], ensure);

function onScroll() {
  if (!scroller.value) return;
  scrollTop.value = scroller.value.scrollTop;
  scrollLeft.value = scroller.value.scrollLeft;
}
function measure() {
  if (scroller.value) viewH.value = scroller.value.clientHeight;
}
function scrollToRow(r: number) {
  if (!scroller.value) return;
  const st = ensureRowVisible(r, scrollTop.value, bodyH.value, total.value, ROW_H);
  scroller.value.scrollTop = st;
  scrollTop.value = st;
}

let ro: ResizeObserver | null = null;
let off = () => {};
onMounted(() => {
  measure();
  if (scroller.value) {
    ro = new ResizeObserver(measure);
    ro.observe(scroller.value);
  }
  off = onFilesDropped((p) => {
    const f = p.paths.find((x) => /\.(csv|tsv|txt)$/i.test(x));
    if (f) guard(() => void openFile(f));
  });
});
onBeforeUnmount(() => {
  ro?.disconnect();
  off();
  if (inApp) void OfficeService.CsvClose();
});

// ---- open / save ----------------------------------------------------------
function guard(run: () => void) {
  if (dirty.value) confirmBar.value = { kind: "discard", run };
  else run();
}
async function choose() {
  const [p] = await pickFiles({ exts: ["csv", "tsv", "txt"], filterName: "CSV / TSV", multiple: false });
  if (p) await openFile(p);
}
async function openFile(path: string, o?: { delimiter?: string; encoding?: string; header?: string }) {
  if (!inApp) return;
  error.value = "";
  busy.value = true;
  try {
    const i = await OfficeService.CsvOpen(path, { delimiter: o?.delimiter ?? "", encoding: o?.encoding ?? "", header: o?.header ?? "auto" });
    afterLoad(i);
  } catch (e) {
    fail(e);
  } finally {
    busy.value = false;
  }
}
function afterLoad(i: CsvInfo) {
  info.value = i;
  total.value = i.rows;
  dirty.value = false;
  edits.value = 0;
  filter.value = "";
  filterCol.value = -1;
  sortCol.value = -1;
  sortDesc.value = false;
  selected.value = new Set();
  editing.value = null;
  editHeader.value = null;
  onlyVisible.value = false;
  if (scroller.value) {
    scroller.value.scrollTop = 0;
    scroller.value.scrollLeft = 0;
  }
  scrollTop.value = 0;
  invalidate();
}
function reopen(o: { delimiter?: string; encoding?: string; header?: string }) {
  if (!info.value) return;
  const cur = info.value;
  guard(() =>
    void openFile(cur.path, {
      delimiter: o.delimiter ?? cur.delimiter,
      encoding: o.encoding ?? cur.encoding,
      header: o.header ?? (cur.hasHeader ? "yes" : "no"),
    }),
  );
}
async function doSave(path: string) {
  busy.value = true;
  error.value = "";
  try {
    const i = await OfficeService.CsvSave(path, onlyVisible.value && (filtered.value || sortCol.value >= 0));
    afterLoad(i);
    justSaved.value = true;
    setTimeout(() => (justSaved.value = false), 2500);
  } catch (e) {
    fail(e);
  } finally {
    busy.value = false;
  }
}
function save() {
  if (!info.value) return;
  const name = info.value.name;
  confirmBar.value = { kind: "overwrite", run: () => void doSave(info.value!.path) };
  void name;
}
async function saveAs() {
  if (!info.value) return;
  const p = await pickSavePath(info.value.name);
  if (p) await doSave(p);
}
async function discard() {
  try {
    afterLoad(await OfficeService.CsvDiscard());
  } catch (e) {
    fail(e);
  }
}
function confirmRun() {
  const c = confirmBar.value;
  confirmBar.value = null;
  c?.run();
}

// ---- view: filter / sort -------------------------------------------------
let filterTimer = 0;
watch([filter, filterCol], () => {
  clearTimeout(filterTimer);
  filterTimer = window.setTimeout(applyView, 250);
});
async function applyView() {
  if (!info.value) return;
  busy.value = true;
  error.value = "";
  try {
    total.value = await OfficeService.CsvView({ filter: filter.value.trim(), filterCol: filterCol.value, sortCol: sortCol.value, sortDesc: sortDesc.value });
    selected.value = new Set();
    if (scroller.value) scroller.value.scrollTop = 0;
    scrollTop.value = 0;
    invalidate();
  } catch (e) {
    const m = String((e as Error)?.message ?? e);
    error.value = m.includes("too big") ? t("tooBig") : t("failed", { err: m });
    // keep UI and backend in step after a refused sort
    sortCol.value = -1;
  } finally {
    busy.value = false;
  }
}
function toggleSort(c: number) {
  if (sortCol.value !== c) {
    sortCol.value = c;
    sortDesc.value = false;
  } else if (!sortDesc.value) sortDesc.value = true;
  else sortCol.value = -1;
  void applyView();
}

// ---- editing ---------------------------------------------------------------
function startEdit(r: number, c: number, row: CsvRow | undefined) {
  if (!row) return;
  editHeader.value = null;
  editing.value = { r, c, id: row.id };
  editValue.value = row.cells?.[c] ?? "";
  void nextTick(() => {
    editEl?.focus();
    editEl?.select();
  });
}
function startEditHeader(c: number) {
  if (!info.value?.hasHeader) return;
  editing.value = null;
  editHeader.value = c;
  editValue.value = header.value[c] ?? "";
  void nextTick(() => {
    editEl?.focus();
    editEl?.select();
  });
}
async function commitEdit(move: "none" | "down" | "right" = "none") {
  const e = editing.value;
  const h = editHeader.value;
  quiet();
  editing.value = null;
  editHeader.value = null;
  try {
    if (e) {
      const row = cache.value.get(Math.floor(e.r / CHUNK))?.[e.r % CHUNK];
      if (row && (row.cells?.[e.c] ?? "") !== editValue.value) {
        await OfficeService.CsvSetCell(e.id, e.c, editValue.value);
        if (row.cells) row.cells[e.c] = editValue.value;
        cache.value = new Map(cache.value);
        markDirty();
      }
      if (move === "down" && e.r + 1 < total.value) {
        scrollToRow(e.r + 1);
        await nextTick();
        await ensureLoaded(e.r + 1);
        startEdit(e.r + 1, e.c, cache.value.get(Math.floor((e.r + 1) / CHUNK))?.[(e.r + 1) % CHUNK]);
      } else if (move === "right" && e.c + 1 < cols.value) {
        startEdit(e.r, e.c + 1, row);
      }
    } else if (h !== null && info.value) {
      const cur = header.value[h] ?? "";
      if (cur !== editValue.value) {
        await OfficeService.CsvSetCell(-1, h, editValue.value);
        const nh = [...header.value];
        nh[h] = editValue.value;
        info.value = { ...info.value, header: nh };
        markDirty();
      }
    }
  } catch (err) {
    fail(err);
  }
}
async function ensureLoaded(r: number) {
  const c = Math.floor(r / CHUNK);
  if (cache.value.has(c)) return;
  const rows = await OfficeService.CsvRows(c * CHUNK, CHUNK);
  const m = new Map(cache.value);
  m.set(c, rows ?? []);
  cache.value = m;
}
function cancelEdit() {
  quiet();
  editing.value = null;
  editHeader.value = null;
}
function onEditKey(ev: KeyboardEvent) {
  if (ev.key === "Enter" && !ev.shiftKey) {
    ev.preventDefault();
    void commitEdit("down");
  } else if (ev.key === "Escape") {
    ev.preventDefault();
    cancelEdit();
  } else if (ev.key === "Tab") {
    ev.preventDefault();
    void commitEdit("right");
  }
}
function markDirty() {
  dirty.value = true;
  edits.value++;
}

function selectRow(r: number, row: CsvRow | undefined, ev: MouseEvent) {
  if (!row) return;
  const s = new Set(ev.metaKey || ev.ctrlKey ? selected.value : []);
  if (ev.shiftKey && lastSelIndex.value >= 0) {
    const [a, b] = [Math.min(lastSelIndex.value, r), Math.max(lastSelIndex.value, r)];
    for (let i = a; i <= b; i++) {
      const rr = cache.value.get(Math.floor(i / CHUNK))?.[i % CHUNK];
      if (rr) s.add(rr.id);
    }
  } else if (s.has(row.id) && (ev.metaKey || ev.ctrlKey)) s.delete(row.id);
  else s.add(row.id);
  selected.value = s;
  lastSelIndex.value = r;
}
async function addRow() {
  if (!info.value) return;
  try {
    const [row, pos] = await OfficeService.CsvAddRow(lastSelIndex.value >= 0 && lastSelIndex.value < total.value ? lastSelIndex.value : -1);
    total.value++;
    markDirty();
    invalidate();
    await nextTick();
    scrollToRow(pos);
    await ensureLoaded(pos);
    startEdit(pos, 0, cache.value.get(Math.floor(pos / CHUNK))?.[pos % CHUNK] ?? row);
  } catch (e) {
    fail(e);
  }
}
async function deleteRows() {
  if (!selected.value.size) return;
  try {
    total.value = await OfficeService.CsvDeleteRows([...selected.value]);
    selected.value = new Set();
    lastSelIndex.value = -1;
    markDirty();
    invalidate();
  } catch (e) {
    fail(e);
  }
}

const sortLabel = computed(() => (sortCol.value >= 0 ? (sortDesc.value ? "▼" : "▲") : ""));
</script>

<template>
  <div class="tool-page">
    <div class="opts-row">
      <button class="btn primary" :disabled="!inApp || busy" @click="guard(choose)">{{ t("open") }}</button>
      <template v-if="info">
        <button class="btn" :disabled="!dirty || busy" @click="save">{{ t("save") }}</button>
        <button class="btn" :disabled="busy" @click="saveAs">{{ t("saveAs") }}</button>
        <button class="btn" :disabled="!dirty || busy" @click="discard">{{ t("discard") }}</button>
        <span class="spacer" />
        <label class="inline">{{ t("delimiter") }}
          <select :value="info.delimiter" @change="reopen({ delimiter: ($event.target as HTMLSelectElement).value })">
            <option value=",">{{ t("comma") }}</option>
            <option value=";">{{ t("semicolon") }}</option>
            <option value="&#9;">{{ t("tab") }}</option>
            <option value="|">{{ t("pipe") }}</option>
          </select>
        </label>
        <label class="inline">{{ t("encoding") }}
          <select :value="info.encoding" @change="reopen({ encoding: ($event.target as HTMLSelectElement).value })">
            <option value="utf-8">UTF-8</option>
            <option value="gb18030">GB18030 (GBK)</option>
          </select>
        </label>
        <label class="inline">{{ t("header") }}
          <select :value="info.hasHeader ? 'yes' : 'no'" @change="reopen({ header: ($event.target as HTMLSelectElement).value })">
            <option value="yes">{{ t("headerYes") }}</option>
            <option value="no">{{ t("headerNo") }}</option>
          </select>
        </label>
      </template>
    </div>

    <div v-if="info" class="opts-row">
      <input v-model="filter" type="text" class="filter" :placeholder="t('filter')" />
      <select v-model="filterCol" class="colsel">
        <option :value="-1">{{ t("anyCol") }}</option>
        <option v-for="(h, i) in header" :key="i" :value="i">{{ h || i + 1 }}</option>
      </select>
      <button class="btn" @click="addRow">{{ t("addRow") }}</button>
      <button class="btn" :disabled="!selected.size" @click="deleteRows">{{ t("delRows", { n: selected.size }) }}</button>
      <label v-if="dirty || filtered || sortCol >= 0" class="check small"><input v-model="onlyVisible" type="checkbox" :disabled="!filtered && sortCol < 0" /> {{ t("onlyVisible") }}</label>
      <span class="spacer" />
      <div class="seg" :title="t('colWidth')">
        <button :class="{ on: colW === 100 }" @click="colW = 100">S</button>
        <button :class="{ on: colW === 160 }" @click="colW = 160">M</button>
        <button :class="{ on: colW === 260 }" @click="colW = 260">L</button>
      </div>
    </div>

    <div v-if="confirmBar" class="confirm">
      <span>{{ confirmBar.kind === "overwrite" ? t("confirmOverwrite", { name: info?.name ?? "" }) : t("confirmDiscard") }}</span>
      <button class="btn primary" @click="confirmRun">{{ confirmBar.kind === "overwrite" ? t("overwrite") : t("proceed") }}</button>
      <button class="btn" @click="confirmBar = null">{{ t("cancel") }}</button>
    </div>

    <div
      id="csv-stage"
      class="pane stage"
      :class="{ over: dragging }"
      data-file-drop-target
      @dragenter.prevent="dragging = true"
      @dragleave="dragging = false"
      @drop="dragging = false"
    >
      <div v-if="!info" class="empty muted">
        <p>{{ t("drop") }}</p>
        <p class="hint">{{ t("big") }}</p>
        <p v-if="!inApp" class="hint">{{ t("needApp") }}</p>
      </div>
      <div v-else ref="scroller" class="scroller" @scroll.passive="onScroll">
        <div class="vp" :style="{ height: viewH + 'px', width: innerW + 'px' }">
          <div class="thead" :style="{ height: HEAD_H + 'px', width: innerW + 'px' }">
            <div class="gutter hcell" :style="{ width: GUTTER + 'px' }">#</div>
            <div v-for="(h, c) in header" :key="c" class="hcell" :style="{ width: colW + 'px' }" :title="h" @click="toggleSort(c)" @dblclick.stop="startEditHeader(c)">
              <textarea
                v-if="editHeader === c"
                :ref="setEdit"
                v-model="editValue"
                class="cell-edit"
                rows="1"
                @click.stop
                @keydown="onEditKey"
                @blur="onBlur"
              />
              <template v-else>
                <span class="htext">{{ h || c + 1 }}</span>
                <span v-if="sortCol === c" class="sortmark">{{ sortLabel }}</span>
              </template>
            </div>
          </div>
          <div class="body" :style="{ height: bodyH + 'px', width: innerW + 'px' }">
            <div class="rows" :style="{ transform: `translateY(${win.offsetPx}px)` }">
              <div v-for="x in rowsToDraw" :key="x.r" class="row" :class="{ sel: x.row && selected.has(x.row.id), odd: x.r % 2 }" :style="{ height: ROW_H + 'px', width: innerW + 'px' }">
                <div class="gutter" :style="{ width: GUTTER + 'px' }" @click="selectRow(x.r, x.row, $event)">{{ (x.r + 1).toLocaleString(locale) }}</div>
                <template v-if="x.row">
                  <div
                    v-for="c in cols"
                    :key="c"
                    class="cell"
                    :style="{ width: colW + 'px' }"
                    :title="x.row.cells?.[c - 1] ?? ''"
                    @dblclick="startEdit(x.r, c - 1, x.row)"
                  >
                    <textarea
                      v-if="editing && editing.r === x.r && editing.c === c - 1"
                      :ref="setEdit"
                      v-model="editValue"
                      class="cell-edit"
                      rows="1"
                      @keydown="onEditKey"
                      @blur="onBlur"
                    />
                    <template v-else>{{ show(x.row.cells?.[c - 1] ?? "") }}</template>
                  </div>
                </template>
              </div>
            </div>
          </div>
        </div>
        <div :style="{ height: Math.max(0, win.contentHeight - viewH + HEAD_H) + 'px', width: '1px' }" />
      </div>
    </div>

    <div class="status">
      <template v-if="info">
        <span class="muted">{{ info.name }} · {{ formatBytes(info.size, locale) }} · {{ t("rows", { n: info.rows.toLocaleString(locale) }) }} · {{ t("cols", { n: info.cols }) }}</span>
        <span v-if="total !== info.rows || filtered" class="muted">· {{ t("shown", { n: total.toLocaleString(locale) }) }}</span>
        <span v-if="busy" class="muted">· {{ t("sorting") }}</span>
        <span v-if="dirty" class="danger">· {{ t("unsaved", { n: edits }) }}</span>
        <span v-else-if="justSaved" class="ok">· ✓ {{ t("saved") }}</span>
      </template>
      <span v-if="error" class="danger">{{ error }}</span>
      <span class="spacer" />
      <span v-if="info" class="hint note">{{ t("editHint") }}</span>
    </div>
  </div>
</template>

<style scoped>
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
.filter {
  width: 220px;
}
.colsel {
  max-width: 150px;
}
.small {
  font-size: 12px;
}
.confirm {
  display: flex;
  align-items: center;
  gap: 10px;
  padding: 6px 10px;
  border: 1px solid var(--danger);
  border-radius: 8px;
  background: color-mix(in srgb, var(--danger) 10%, var(--panel));
}
.stage {
  flex: 1;
  min-height: 0;
  position: relative;
  display: flex;
  overflow: hidden;
}
.stage.over {
  outline: 2px dashed var(--accent);
  outline-offset: -4px;
}
.empty {
  margin: auto;
  text-align: center;
  max-width: 420px;
}
.scroller {
  flex: 1;
  min-width: 0;
  overflow: auto;
  position: relative;
}
.vp {
  position: sticky;
  top: 0;
  overflow: hidden;
}
.thead {
  display: flex;
  background: var(--soft);
  border-bottom: 1px solid var(--line);
  position: relative;
  z-index: 2;
}
.hcell {
  flex: none;
  box-sizing: border-box;
  padding: 0 8px;
  display: flex;
  align-items: center;
  gap: 4px;
  font-weight: 600;
  border-right: 1px solid var(--line);
  cursor: pointer;
  user-select: none;
  position: relative;
}
.htext {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.sortmark {
  font-size: 10px;
  color: var(--accent);
}
.body {
  overflow: hidden;
  position: relative;
}
.rows {
  position: absolute;
  top: 0;
  left: 0;
  will-change: transform;
}
.row {
  display: flex;
  border-bottom: 1px solid var(--line);
  box-sizing: border-box;
}
.row.odd {
  background: color-mix(in srgb, var(--soft) 45%, transparent);
}
.row.sel {
  background: var(--accent-soft);
}
.gutter {
  flex: none;
  box-sizing: border-box;
  text-align: right;
  padding: 0 8px;
  color: var(--muted);
  font-size: 11px;
  line-height: 25px;
  border-right: 1px solid var(--line);
  cursor: pointer;
  user-select: none;
  background: var(--soft);
  font-variant-numeric: tabular-nums;
}
.hcell.gutter {
  cursor: default;
  justify-content: flex-end;
}
.cell {
  flex: none;
  box-sizing: border-box;
  padding: 0 8px;
  line-height: 25px;
  white-space: pre;
  overflow: hidden;
  text-overflow: ellipsis;
  border-right: 1px solid var(--line);
  position: relative;
}
.cell-edit {
  position: absolute;
  inset: 0;
  width: 100%;
  height: 100%;
  box-sizing: border-box;
  resize: none;
  border: 2px solid var(--accent);
  border-radius: 0;
  background: var(--panel);
  color: var(--text);
  padding: 0 6px;
  line-height: 22px;
  font: inherit;
  overflow: hidden;
  z-index: 3;
}
.status {
  display: flex;
  align-items: center;
  gap: 8px;
  min-height: 22px;
  font-size: 12px;
}
.note {
  max-width: 520px;
  text-align: right;
  font-size: 11px;
  line-height: 1.3;
}
</style>
