<script setup lang="ts">
import { Call } from "@wailsio/runtime";
import { useRouter } from "vue-router";
import { rowRange } from "./selection";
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
const selecting = ref(false);
let selectionSeq = 0;
let disposed = false;
let initializing = false;
let pendingEdit: Promise<boolean> | undefined;
const leaving = ref<HTMLDialogElement>();
let settleLeave: ((choice: boolean) => void) | undefined;
const router = useRouter();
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
const changed = computed(() => dirty.value || editing.value !== null || editHeader.value !== null);
function onBlur() {
  if (editing.value || editHeader.value !== null) void commitEdit();
}
const confirmBar = ref<{ kind: "overwrite" | "discard"; run: () => void } | null>(null);
const dragging = ref(false);

const win = computed(() => virtualWindow(scrollTop.value, bodyH.value, total.value, ROW_H));
const cols = computed(() => info.value?.cols ?? 0);
const innerW = computed(() => GUTTER + cols.value * colW.value);
const rowsToDraw = computed(() => {
  const out: { r: number; row: CsvRow | undefined }[] = [];
  for (let r = win.value.first; r < win.value.end; r++)
    out.push({ r, row: cache.value.get(Math.floor(r / CHUNK))?.[r % CHUNK] });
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
  cancelSelection();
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
      .finally(() => {
        if (g === gen) pending.delete(c);
      });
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
watch(
  scroller,
  (el) => {
    ro?.disconnect();
    if (!el) return;
    measure();
    ro = new ResizeObserver(measure);
    ro.observe(el);
  },
  { flush: "post" },
);
onMounted(() => {
  off = onFilesDropped((p) => {
    const f = p.paths.find((x) => /\.(csv|tsv|txt)$/i.test(x));
    if (f) guard(() => void openFile(f));
  });
});
onBeforeUnmount(() => {
  disposed = true;
  gen++;
  cancelSelection();
  clearTimeout(filterTimer);
  stopGuard();
  resolveLeave(false);
  ro?.disconnect();
  off();
  if (inApp) void OfficeService.CsvClose();
});

// ---- open / save ----------------------------------------------------------
function resolveLeave(choice: boolean) {
  const resolve = settleLeave;
  settleLeave = undefined;
  if (leaving.value?.open) leaving.value.close();
  resolve?.(choice);
}
const stopGuard = router.beforeEach(async (to, from) => {
  if (from.name !== "tool" || from.params.id !== ID || to.fullPath === from.fullPath || disposed) return;
  if (settleLeave || busy.value) return false;
  if (!(await commitEdit())) return false;
  if (!dirty.value) return;
  if (!leaving.value || settleLeave) return false;
  confirmBar.value = null;
  return new Promise<boolean>((resolve) => {
    settleLeave = resolve;
    leaving.value!.showModal();
  });
});
async function saveBeforeLeave() {
  if (busy.value || !info.value) return;
  if (await saveAs(true)) resolveLeave(true);
}
async function guard(run: () => void) {
  if (busy.value || settleLeave || !(await commitEdit())) return;
  if (dirty.value) confirmBar.value = { kind: "discard", run };
  else run();
}
async function choose() {
  try {
    const [p] = await pickFiles({ exts: ["csv", "tsv", "txt"], filterName: "CSV / TSV", multiple: false });
    if (p) await openFile(p);
  } catch (e) {
    fail(e);
  }
}
async function openFile(path: string, o?: { delimiter?: string; encoding?: string; header?: string }) {
  if (!inApp) return;
  error.value = "";
  busy.value = true;
  try {
    const i = await OfficeService.CsvOpen(path, {
      delimiter: o?.delimiter ?? "",
      encoding: o?.encoding ?? "",
      header: o?.header ?? "auto",
    });
    afterLoad(i);
  } catch (e) {
    fail(e);
  } finally {
    busy.value = false;
  }
}
function afterLoad(i: CsvInfo) {
  initializing = true;
  clearTimeout(filterTimer);
  confirmBar.value = null;
  lastSelIndex.value = -1;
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
  initializing = false;
  invalidate();
}
function reopen(o: { delimiter?: string; encoding?: string; header?: string }) {
  if (!info.value) return;
  const cur = info.value;
  guard(
    () =>
      void openFile(cur.path, {
        delimiter: o.delimiter ?? cur.delimiter,
        encoding: o.encoding ?? cur.encoding,
        header: o.header ?? (cur.hasHeader ? "yes" : "no"),
      }),
  );
}
async function doSave(path: string, fullDocument = false) {
  if (busy.value || !(await commitEdit())) return false;
  const view = !fullDocument && onlyVisible.value && (filtered.value || sortCol.value >= 0);
  if (view && !(await applyView())) return false;
  busy.value = true;
  error.value = "";
  try {
    const i = await OfficeService.CsvSave(path, view);
    afterLoad(i);
    justSaved.value = true;
    setTimeout(() => (justSaved.value = false), 2500);
    return true;
  } catch (e) {
    fail(e);
    return false;
  } finally {
    busy.value = false;
  }
}
async function save() {
  if (!info.value || busy.value || !(await commitEdit()) || !dirty.value) return;
  const path = info.value.path;
  confirmBar.value = { kind: "overwrite", run: () => void doSave(path) };
}
async function saveAs(fullDocument = false) {
  if (!info.value || busy.value || !(await commitEdit())) return false;
  const prev = info.value;
  let path = "";
  try {
    path = await pickSavePath(prev.name);
  } catch (e) {
    fail(e);
    return false;
  }
  if (!path || disposed || info.value !== prev) return false;
  return doSave(path, fullDocument);
}
async function discard() {
  if (busy.value) return;
  busy.value = true;
  try {
    afterLoad(await OfficeService.CsvDiscard());
  } catch (e) {
    fail(e);
  } finally {
    busy.value = false;
  }
}
function confirmRun() {
  const c = confirmBar.value;
  confirmBar.value = null;
  c?.run();
}

// ---- view: filter / sort -------------------------------------------------
let filterTimer = 0;
let viewGeneration = 0;
watch(
  [filter, filterCol],
  () => {
    if (initializing) return;
    cancelSelection();
    selected.value = new Set();
    lastSelIndex.value = -1;
    clearTimeout(filterTimer);
    filterTimer = window.setTimeout(() => void applyView(), 250);
  },
  { flush: "sync" },
);
async function applyView() {
  clearTimeout(filterTimer);
  if (disposed || !info.value || busy.value || !(await commitEdit())) return false;
  const seq = ++viewGeneration;
  cancelSelection();
  busy.value = true;
  error.value = "";
  try {
    const next = await OfficeService.CsvView({
      filter: filter.value.trim(),
      filterCol: filterCol.value,
      sortCol: sortCol.value,
      sortDesc: sortDesc.value,
    });
    if (disposed || seq !== viewGeneration) return false;
    total.value = next;
    selected.value = new Set();
    lastSelIndex.value = -1;
    if (scroller.value) scroller.value.scrollTop = 0;
    scrollTop.value = 0;
    invalidate();
    return true;
  } catch (e) {
    const m = String((e as Error)?.message ?? e);
    error.value = m.includes("too big") ? t("tooBig") : t("failed", { err: m });
    sortCol.value = -1;
    return false;
  } finally {
    if (!disposed && seq === viewGeneration) busy.value = false;
  }
}
function toggleSort(c: number) {
  if (busy.value || settleLeave) return;
  if (sortCol.value !== c) {
    sortCol.value = c;
    sortDesc.value = false;
  } else if (!sortDesc.value) sortDesc.value = true;
  else sortCol.value = -1;
  void applyView();
}

// ---- editing ---------------------------------------------------------------
function startEdit(r: number, c: number, row: CsvRow | undefined) {
  if (!row || busy.value || pendingEdit || settleLeave) return;
  editHeader.value = null;
  editing.value = { r, c, id: row.id };
  editValue.value = row.cells?.[c] ?? "";
  void nextTick(() => {
    editEl?.focus();
    editEl?.select();
  });
}
function startEditHeader(c: number) {
  if (!info.value?.hasHeader || busy.value || pendingEdit || settleLeave) return;
  editing.value = null;
  editHeader.value = c;
  editValue.value = header.value[c] ?? "";
  void nextTick(() => {
    editEl?.focus();
    editEl?.select();
  });
}
async function commitEdit(move: "none" | "down" | "right" = "none"): Promise<boolean> {
  if (pendingEdit) return pendingEdit;
  const cell = editing.value,
    col = editHeader.value,
    value = editValue.value;
  if (!cell && col === null) return true;
  editing.value = null;
  editHeader.value = null;
  const row = cell ? cache.value.get(Math.floor(cell.r / CHUNK))?.[cell.r % CHUNK] : undefined;
  pendingEdit = (async () => {
    try {
      if (cell) {
        if (!row || row.id !== cell.id) throw Error(t("viewChanged"));
        if ((row.cells?.[cell.c] ?? "") !== value) {
          await OfficeService.CsvSetCell(cell.id, cell.c, value);
          if (row.cells) row.cells[cell.c] = value;
          cache.value = new Map(cache.value);
          markDirty();
        }
      } else if (col !== null && info.value && (header.value[col] ?? "") !== value) {
        await OfficeService.CsvSetCell(-1, col, value);
        const nh = [...header.value];
        nh[col] = value;
        info.value = { ...info.value, header: nh };
        markDirty();
      }
      return true;
    } catch (err) {
      editing.value = cell;
      editHeader.value = col;
      editValue.value = value;
      fail(err);
      return false;
    }
  })();
  const success = await pendingEdit;
  pendingEdit = undefined;
  if (!success || disposed || !cell || busy.value || settleLeave) return success;
  if (move === "down" && cell.r + 1 < total.value) {
    const target = cell.r + 1;
    scrollToRow(target);
    await nextTick();
    try {
      await ensureLoaded(target);
      if (!disposed && !editing.value && editHeader.value === null)
        startEdit(target, cell.c, cache.value.get(Math.floor(target / CHUNK))?.[target % CHUNK]);
    } catch (err) {
      fail(err);
    }
  } else if (move === "right" && cell.c + 1 < cols.value) {
    startEdit(cell.r, cell.c + 1, row);
  }
  return success;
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
  editing.value = null;
  editHeader.value = null;
}
function onEditKey(ev: KeyboardEvent) {
  if (ev.isComposing) return;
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

function cancelSelection() {
  selectionSeq++;
  selecting.value = false;
}
async function selectRow(r: number, row: CsvRow | undefined, ev: MouseEvent) {
  if (!row || busy.value || settleLeave) return;
  cancelSelection();
  const token = selectionSeq,
    version = gen;
  const valid = () => !disposed && selectionSeq === token && version === gen;
  const next = new Set(ev.metaKey || ev.ctrlKey ? selected.value : []);
  if (ev.shiftKey && lastSelIndex.value >= 0) {
    selecting.value = true;
    try {
      const ids = await rowRange(
        lastSelIndex.value,
        r,
        (offset, count) =>
          Call.ByName("github.com/daemonx666/omnikit/internal/tools/officetools.Service.CsvRowIDs", offset, count),
        valid,
      );
      if (!ids || !valid()) return;
      for (const id of ids) next.add(id);
    } catch (e) {
      if (valid()) error.value = String(e).includes("csv_row_ids_changed") ? t("viewChanged") : t("selectionFailed");
      return;
    } finally {
      if (valid()) selecting.value = false;
    }
  } else if (next.has(row.id) && (ev.metaKey || ev.ctrlKey)) next.delete(row.id);
  else next.add(row.id);
  selected.value = next;
  lastSelIndex.value = r;
}
async function addRow() {
  if (!info.value || busy.value || selecting.value || !(await commitEdit())) return;
  busy.value = true;
  try {
    const [row, pos] = await OfficeService.CsvAddRow(
      lastSelIndex.value >= 0 && lastSelIndex.value < total.value ? lastSelIndex.value : -1,
    );
    total.value++;
    info.value.rows++;
    markDirty();
    invalidate();
    await nextTick();
    scrollToRow(pos);
    await ensureLoaded(pos);
    busy.value = false;
    startEdit(pos, 0, cache.value.get(Math.floor(pos / CHUNK))?.[pos % CHUNK] ?? row);
  } catch (e) {
    fail(e);
  } finally {
    busy.value = false;
  }
}
async function deleteRows() {
  if (!selected.value.size || busy.value || selecting.value || !(await commitEdit())) return;
  busy.value = true;
  try {
    total.value = await OfficeService.CsvDeleteRows([...selected.value]);
    if (info.value) info.value.rows -= selected.value.size;
    selected.value = new Set();
    lastSelIndex.value = -1;
    markDirty();
    invalidate();
  } catch (e) {
    fail(e);
  } finally {
    busy.value = false;
  }
}

const sortLabel = computed(() => (sortCol.value >= 0 ? (sortDesc.value ? "▼" : "▲") : ""));
</script>

<template>
  <div class="tool-page">
    <dialog
      ref="leaving"
      aria-labelledby="csv-dirty-heading"
      class="csv-leave"
      @cancel.prevent="!busy && resolveLeave(false)"
    >
      <h3 id="csv-dirty-heading">{{ t("leaveTitle") }}</h3>
      <p>{{ t("leaveBody", { name: info?.name ?? "" }) }}</p>
      <p v-if="error" class="danger" role="alert">{{ error }}</p>
      <div>
        <button type="button" class="btn abandon" :disabled="busy" @click="resolveLeave(true)">
          {{ t("leaveDiscard") }}
        </button>
        <button type="button" class="btn" autofocus :disabled="busy" @click="resolveLeave(false)">{{ t("stay") }}</button>
        <button type="button" class="btn primary" :disabled="busy" @click="saveBeforeLeave">{{ t("leaveSave") }}</button>
      </div>
    </dialog>
    <div class="opts-row">
      <button class="btn primary" :disabled="!inApp || busy" @click="guard(choose)">{{ t("open") }}</button>
      <template v-if="info">
        <button class="btn" :disabled="!changed || busy" @click="save">{{ t("save") }}</button>
        <button class="btn" :disabled="busy" @click="saveAs()">{{ t("saveAs") }}</button>
        <button class="btn" :disabled="!changed || busy" @click="guard(discard)">{{ t("discard") }}</button>
        <span class="spacer" />
        <label class="inline"
          >{{ t("delimiter") }}
          <select
            :disabled="busy"
            :value="info.delimiter"
            @change="reopen({ delimiter: ($event.target as HTMLSelectElement).value })"
          >
            <option value=",">{{ t("comma") }}</option>
            <option value=";">{{ t("semicolon") }}</option>
            <option value="&#9;">{{ t("tab") }}</option>
            <option value="|">{{ t("pipe") }}</option>
          </select>
        </label>
        <label class="inline"
          >{{ t("encoding") }}
          <select
            :disabled="busy"
            :value="info.encoding"
            @change="reopen({ encoding: ($event.target as HTMLSelectElement).value })"
          >
            <option value="utf-8">UTF-8</option>
            <option value="gb18030">GB18030 (GBK)</option>
          </select>
        </label>
        <label class="inline"
          >{{ t("header") }}
          <select
            :disabled="busy"
            :value="info.hasHeader ? 'yes' : 'no'"
            @change="reopen({ header: ($event.target as HTMLSelectElement).value })"
          >
            <option value="yes">{{ t("headerYes") }}</option>
            <option value="no">{{ t("headerNo") }}</option>
          </select>
        </label>
      </template>
    </div>

    <div v-if="info" class="opts-row" :inert="busy">
      <input v-model="filter" type="text" class="filter" :placeholder="t('filter')" />
      <select v-model="filterCol" class="colsel">
        <option :value="-1">{{ t("anyCol") }}</option>
        <option v-for="(h, i) in header" :key="i" :value="i">{{ h || i + 1 }}</option>
      </select>
      <button class="btn" :disabled="selecting || busy" @click="addRow">{{ t("addRow") }}</button>
      <button class="btn" :disabled="!selected.size || selecting || busy" @click="deleteRows">
        {{ t("delRows", { n: selected.size }) }}
      </button>
      <label v-if="dirty || filtered || sortCol >= 0" class="check small"
        ><input v-model="onlyVisible" type="checkbox" :disabled="!filtered && sortCol < 0" /> {{ t("onlyVisible") }}</label
      >
      <span class="spacer" />
      <div class="seg" :title="t('colWidth')">
        <button :class="{ on: colW === 100 }" @click="colW = 100">S</button>
        <button :class="{ on: colW === 160 }" @click="colW = 160">M</button>
        <button :class="{ on: colW === 260 }" @click="colW = 260">L</button>
      </div>
    </div>

    <div v-if="confirmBar" class="confirm">
      <span>{{
        confirmBar.kind === "overwrite"
          ? t(onlyVisible && filtered ? "confirmViewOverwrite" : "confirmOverwrite", { name: info?.name ?? "" })
          : t("confirmDiscard")
      }}</span>
      <button class="btn primary" @click="confirmRun">
        {{ confirmBar.kind === "overwrite" ? t("overwrite") : t("proceed") }}
      </button>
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
            <div
              v-for="(h, c) in header"
              :key="c"
              class="hcell"
              :style="{ width: colW + 'px' }"
              :title="h"
              @click="toggleSort(c)"
              @dblclick.stop="startEditHeader(c)"
            >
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
              <div
                v-for="x in rowsToDraw"
                :key="x.r"
                class="row"
                :class="{ sel: x.row && selected.has(x.row.id), odd: x.r % 2 }"
                :style="{ height: ROW_H + 'px', width: innerW + 'px' }"
              >
                <div class="gutter" :style="{ width: GUTTER + 'px' }" @click="selectRow(x.r, x.row, $event)">
                  {{ (x.r + 1).toLocaleString(locale) }}
                </div>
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
        <span class="muted"
          >{{ info.name }} · {{ formatBytes(info.size, locale) }} ·
          {{ t("rows", { n: info.rows.toLocaleString(locale) }) }} · {{ t("cols", { n: info.cols }) }}</span
        >
        <span v-if="total !== info.rows || filtered" class="muted"
          >· {{ t("shown", { n: total.toLocaleString(locale) }) }}</span
        >
        <span v-if="selecting" class="muted">{{ t("selecting") }}</span>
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
.csv-leave {
  width: min(455px, 92vw);
  border: 1px solid var(--line);
  border-radius: 16px;
  background: var(--panel);
  color: var(--text);
  box-shadow: var(--shadow-float);
  padding: 22px;
}
.csv-leave::backdrop {
  background: rgb(15 16 20 / 0.28);
}
.csv-leave h3 {
  font-size: 16px;
  line-height: 1.4;
  margin: 0;
}
.csv-leave p {
  color: var(--muted);
  margin: 10px 0;
  line-height: 1.65;
  overflow-wrap: anywhere;
}
.csv-leave p.danger,
.csv-leave button.abandon {
  color: var(--danger);
}
.csv-leave > div {
  display: flex;
  gap: 9px;
  margin-top: 22px;
  flex-wrap: wrap;
  justify-content: end;
}
.csv-leave button.abandon {
  margin-inline-end: auto;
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
