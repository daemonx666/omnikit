<script setup lang="ts">
import { computed, ref, shallowRef, watch, onBeforeUnmount, nextTick } from "vue";
import Icon from "../../../workbench/Icon.vue";
import { useEditorId, useWorkingDocument } from "../../../workbench/tools/workingDocument";
import { useToolI18n } from "../../toolkit/i18n";
import { copyText } from "../../toolkit/clipboard";
import { pickTextFile, saveFile } from "../../toolkit/file";
import { readText, receiveFiles } from "../../../workbench/tools/openFiles";
import { Call } from "@wailsio/runtime";
import { isInApp } from "../../../stores/settings";
import { baseName, pickFiles, onFilesDropped } from "../../toolkit/files";
import { takePendingInput } from "../../../stores/handoff";
import messages from "./messages";
import {
  compareTables,
  exportComparison,
  parseTable,
  TableError,
  filterComparisonRows,
  paginateRows,
  fieldDetails,
  type CellValue,
  type StatusFilter,
  type SearchScope,
  type Table,
  type Comparison,
  type ComparedRow,
  type Delimiter,
  type DuplicatePolicy,
} from "./logic";
const { t } = useToolI18n(messages);
const editorId = useEditorId();
const left = ref(takePendingInput("data.table-diff") ?? ""),
  right = ref("");
const delimiter = ref<Delimiter>(""),
  keys = ref<string[]>([]),
  policy = ref<DuplicatePolicy>("block"),
  trim = ref(false);
const result = shallowRef<Comparison | null>(null),
  snapshot = shallowRef<{ left: Table; right: Table; keys: string[]; trim: boolean } | null>(null);
const note = ref(""),
  error = ref(""),
  stale = ref(false),
  search = ref("");
const statusFilter = ref<StatusFilter>("changes"),
  searchScope = ref<SearchScope>("any"),
  searchText = ref("");
const showSources = ref(true),
  differentColumns = ref(false),
  expanded = ref(""),
  detailLimit = ref(80);
const page = ref(1),
  pageSize = ref(50),
  filtering = ref(false),
  exporting = ref(false);
const resultScroller = ref<HTMLElement>(),
  reviewWidth = ref(700);
let searchTimer: ReturnType<typeof setTimeout> | undefined, sizeObserver: ResizeObserver | undefined;
const changesOnly = computed({
  get: () => statusFilter.value !== "all" && statusFilter.value !== "same",
  set: (value: boolean) => {
    statusFilter.value = value ? "changes" : "all";
  },
});
function describeError(e: unknown) {
  return e instanceof TableError ? t(e.code, { detail: e.detail }) : t("failure", { message: String(e) });
}
type Side = "left" | "right";
type Source = { name: string; path?: string; sheet?: string; sheets?: string[]; text: string };
const loaded = ref<Partial<Record<Side, Source>>>({});
const loading = ref(false),
  root = ref<HTMLElement>();
useWorkingDocument(() => !!(left.value || right.value || loaded.value.left || loaded.value.right || result.value));
function parse(value: string, side: Side) {
  try {
    return { table: parseTable(value, loaded.value[side]?.sheet ? "," : delimiter.value), error: "" };
  } catch (e) {
    return { table: null, error: describeError(e) };
  }
}
const parsedLeft = computed(() => parse(left.value, "left")),
  parsedRight = computed(() => parse(right.value, "right"));
const common = computed(() =>
  (parsedLeft.value.table?.headers ?? []).filter((k) => parsedRight.value.table?.headers.includes(k)),
);
watch(
  common,
  (fields) => {
    const valid = keys.value.filter((k) => fields.includes(k));
    keys.value = valid.length ? valid : fields.slice(0, 1);
  },
  { flush: "sync" },
);
watch(
  [left, right, delimiter, keys, policy, trim],
  () => {
    if (result.value) {
      stale.value = true;
      showSources.value = true;
    }
    error.value = "";
    note.value = "";
  },
  { deep: true, flush: "sync" },
);
watch(
  search,
  (value) => {
    clearTimeout(searchTimer);
    if ((result.value?.rows.length ?? 0) > 2000) {
      filtering.value = true;
      searchTimer = setTimeout(() => {
        searchText.value = value;
        filtering.value = false;
      }, 160);
    } else {
      searchText.value = value;
      filtering.value = false;
    }
  },
  { flush: "sync" },
);
watch([searchText, searchScope, statusFilter], () => {
  page.value = 1;
  expanded.value = "";
  if (resultScroller.value) resultScroller.value.scrollTop = 0;
});
watch(differentColumns, () => {
  const index = filtered.value.findIndex((row) => rowId(row) === expanded.value);
  page.value = index < 0 ? 1 : Math.floor(index / effectivePageSize.value) + 1;
  detailLimit.value = 80;
});
watch(
  resultScroller,
  (element) => {
    sizeObserver?.disconnect();
    if (!element) return;
    reviewWidth.value = element.clientWidth;
    sizeObserver = new ResizeObserver(() => {
      reviewWidth.value = element.clientWidth;
    });
    sizeObserver.observe(element);
  },
  { flush: "post" },
);
function run() {
  error.value = "";
  note.value = "";
  try {
    const a = parsedLeft.value.table,
      b = parsedRight.value.table;
    if (!a || !b) return;
    result.value = compareTables(a, b, keys.value, policy.value, trim.value);
    snapshot.value = { left: a, right: b, keys: [...keys.value], trim: trim.value };
    stale.value = false;
    page.value = 1;
    expanded.value = "";
    clearTimeout(searchTimer);
    searchText.value = search.value;
    filtering.value = false;
    showSources.value = result.value.blocked;
    if (!result.value.blocked) note.value = t("ready", { n: result.value.rows.length });
  } catch (e) {
    error.value = describeError(e);
  }
}
const filtered = computed(() =>
  filterComparisonRows(result.value?.rows ?? [], statusFilter.value, searchText.value, searchScope.value),
);
const changedFields = computed(() => {
  const names = new Set<string>();
  for (const row of filtered.value) for (const field of row.fields) names.add(field);
  return names;
});
const viewHeaders = computed(() =>
  (result.value?.headers ?? []).filter((name) => !differentColumns.value || changedFields.value.has(name)),
);
const effectivePageSize = computed(() =>
  Math.max(5, Math.min(pageSize.value, Math.floor(3600 / (viewHeaders.value.length + 2)))),
);
const paged = computed(() => paginateRows(filtered.value, page.value, effectivePageSize.value));
const visible = computed(() => paged.value.rows);
const rowId = (row: ComparedRow) => JSON.stringify(row.key);
const expandedRow = computed(() => visible.value.find((row) => rowId(row) === expanded.value));
const reviewFields = computed(() =>
  !expandedRow.value || !snapshot.value
    ? []
    : fieldDetails(expandedRow.value, snapshot.value.left, snapshot.value.right).filter(
        (field) => !differentColumns.value || field.changed,
      ),
);
const visibleReviewFields = computed(() => reviewFields.value.slice(0, detailLimit.value));
function resetFilters() {
  search.value = "";
  searchText.value = "";
  statusFilter.value = "all";
  differentColumns.value = false;
  clearTimeout(searchTimer);
  filtering.value = false;
  page.value = 1;
  expanded.value = "";
}
function toggleRow(row: ComparedRow) {
  expanded.value = expanded.value === rowId(row) ? "" : rowId(row);
  detailLimit.value = 80;
}
function changePage(next: number, focusRow = false) {
  page.value = Math.max(1, Math.min(paged.value.pages, next));
  expanded.value = "";
  void nextTick(() => {
    if (resultScroller.value) resultScroller.value.scrollTop = 0;
    if (focusRow) resultScroller.value?.querySelector<HTMLButtonElement>(".row-disclosure")?.focus({ preventScroll: true });
  });
}
function pageKeys(event: KeyboardEvent) {
  if (event.altKey && ["ArrowLeft", "ArrowRight"].includes(event.key)) {
    event.preventDefault();
    event.stopPropagation();
    changePage(paged.value.page + (event.key === "ArrowLeft" ? -1 : 1), true);
  }
}
function reviewKeys(event: KeyboardEvent, index: number, row: ComparedRow) {
  if (event.altKey || event.ctrlKey || event.metaKey || event.isComposing) return;
  if (event.key === "Escape" || event.key === "ArrowLeft") {
    event.preventDefault();
    expanded.value = "";
  } else if (event.key === "ArrowRight") {
    event.preventDefault();
    expanded.value = rowId(row);
    detailLimit.value = 80;
  } else if (event.key === "ArrowUp" || event.key === "ArrowDown") {
    event.preventDefault();
    const buttons = resultScroller.value?.querySelectorAll<HTMLButtonElement>(".row-disclosure");
    buttons?.[Math.max(0, Math.min(visible.value.length - 1, index + (event.key === "ArrowUp" ? -1 : 1)))]?.focus();
  }
}
function previewCell(value: string | null) {
  return value === null
    ? t("missingColumn")
    : value === ""
      ? '\"\"'
      : value.length > 160
        ? value.slice(0, 160) + "…"
        : value;
}
function reviewValue(value: CellValue) {
  return value.exists
    ? JSON.stringify(value.value.slice(0, 2000))
    : t(value.missing === "row" ? "missingRow" : "missingColumn");
}
async function copyValue(value: CellValue, field: string, side: "before" | "after") {
  if (!value.exists || stale.value) return;
  try {
    await copyText(value.value);
    note.value = value.value === "" ? t("copiedEmpty") : t("copiedValue", { field, side: t(side) });
  } catch (e) {
    error.value = describeError(e);
  }
}
const conflicts = computed(() =>
  result.value
    ? [
        { side: t("original"), groups: result.value.leftDuplicates },
        { side: t("updated"), groups: result.value.rightDuplicates },
      ].filter((s) => s.groups.length)
    : [],
);
const schema = computed(() =>
  !snapshot.value
    ? []
    : [
        ...snapshot.value.left.headers
          .filter((h) => !snapshot.value!.right.headers.includes(h))
          .map((h) => ({ name: h, kind: "removedColumn" as const })),
        ...snapshot.value.right.headers
          .filter((h) => !snapshot.value!.left.headers.includes(h))
          .map((h) => ({ name: h, kind: "addedColumn" as const })),
      ],
);
function cell(row: ComparedRow, field: string, side: "left" | "right") {
  const values = side === "left" ? row.before : row.after;
  const index = snapshot.value?.[side].headers.indexOf(field) ?? -1;
  return !values || index < 0 ? null : values[index];
}
async function loadSource(file: File | string, sheet = ""): Promise<Source> {
  const name = typeof file === "string" ? baseName(file) : file.name;
  if (name.toLowerCase().endsWith(".xlsx")) {
    if (typeof file !== "string" || !isInApp()) throw Error(t("desktop"));
    try {
      const data = await Call.ByName(
        "github.com/daemonx666/omnikit/internal/tools/officetools.Service.ComparisonSheet",
        file,
        sheet,
      );
      return { path: file, name, sheet: data.sheet, sheets: data.sheets, text: data.csv };
    } catch (e) {
      const message = String(e);
      throw Error(
        t(
          message.includes("sheet_header")
            ? "invalidHeaders"
            : message.includes("sheet_limit")
              ? "tooLarge"
              : "workbookError",
        ),
      );
    }
  }
  try {
    return { name, text: await readText(file, 5_000_000) };
  } catch {
    throw Error(t("textError"));
  }
}
async function applyFiles(files: (File | string)[], side: Side, sheet = "") {
  if (!files.length || loading.value) return;
  if (files.length > 2) {
    error.value = t("maxFiles");
    return;
  }
  loading.value = true;
  error.value = note.value = "";
  try {
    const batch = await Promise.all(files.map((file) => loadSource(file, sheet)));
    if (batch.length === 2) {
      loaded.value = { left: batch[0], right: batch[1] };
      left.value = batch[0].text;
      right.value = batch[1].text;
    } else {
      loaded.value[side] = batch[0];
      if (side === "left") left.value = batch[0].text;
      else right.value = batch[0].text;
    }
    note.value = t("fileLoaded", { name: batch.map((v) => v.name).join(" · ") });
  } catch (e) {
    error.value = e instanceof Error ? e.message : describeError(e);
  } finally {
    loading.value = false;
  }
}
async function load(side: Side) {
  try {
    if (isInApp()) return await applyFiles(await pickFiles({ exts: ["csv", "tsv", "txt", "xlsx"], multiple: true }), side);
    const file = await pickTextFile(".csv,.tsv,.txt", 5_000_000);
    if (file) {
      loaded.value[side] = file;
      if (side === "left") left.value = file.text;
      else right.value = file.text;
      note.value = t("fileLoaded", { name: file.name });
    }
  } catch (e) {
    error.value = describeError(e);
  }
}
async function selectSheet(side: Side, event: Event) {
  const source = loaded.value[side],
    input = event.target as HTMLSelectElement;
  if (!source?.path) return;
  const selected = input.value;
  input.value = source.sheet ?? "";
  await applyFiles([source.path], side, selected);
}
function swap() {
  const previous = loaded.value;
  loaded.value = { left: previous.right, right: previous.left };
  [left.value, right.value] = [right.value, left.value];
}
function reset() {
  loaded.value = {};
  left.value = "";
  right.value = "";
  result.value = null;
  stale.value = false;
  showSources.value = true;
  resetFilters();
  note.value = error.value = "";
}
async function output(copy = false) {
  if (
    !result.value ||
    !snapshot.value ||
    stale.value ||
    result.value.blocked ||
    !filtered.value.length ||
    filtering.value ||
    exporting.value
  )
    return;
  const comparison = result.value,
    source = snapshot.value,
    rows = filtered.value;
  exporting.value = true;
  error.value = "";
  try {
    await nextTick();
    const csv = exportComparison(comparison, source.left, source.right, false, rows);
    if (copy) {
      await copyText(csv.slice(1));
      note.value = t("copiedRows", { n: rows.length });
    } else {
      const path = await saveFile("table-reconciliation-filtered.csv", csv);
      if (path) note.value = t("exportedRows", { n: rows.length });
    }
  } catch (e) {
    error.value = describeError(e);
  } finally {
    exporting.value = false;
  }
}
function sample() {
  resetFilters();
  statusFilter.value = "changes";
  showSources.value = true;
  loaded.value = {};
  left.value = "service,region,replicas,image\napi,cn-north,3,v1.8.0\nworker,cn-north,2,v1.8.0\nlegacy,us-west,1,v1.2.0";
  right.value = "service,region,replicas,image\napi,cn-north,5,v1.9.0\nworker,cn-north,2,v1.8.0\nscheduler,us-west,2,v1.9.0";
  delimiter.value = "";
  keys.value = ["service", "region"];
  result.value = null;
  stale.value = false;
}
const statuses = ["added", "removed", "changed", "same"] as const;
const incoming = receiveFiles("data.table-diff");
if (incoming.length) void applyFiles(incoming, "left");
const off = onFilesDropped(({ paths, target }) => {
  if (!root.value || root.value.closest("[inert]")) return;
  if (target === "table-left" || target === "table-right")
    void applyFiles(paths, target === "table-left" ? "left" : "right");
});
onBeforeUnmount(() => {
  off();
  clearTimeout(searchTimer);
  sizeObserver?.disconnect();
});
</script>

<template>
  <div class="reconcile tool-page" ref="root" :aria-busy="loading">
    <div class="toolbar">
      <button class="btn input-toggle" :aria-expanded="showSources" @click="showSources = !showSources">
        <Icon :name="showSources ? 'chevron-right' : 'pencil'" :size="13" />{{
          t(showSources ? "hideInputs" : "showInputs")
        }}
      </button>
      <label v-show="showSources"
        >{{ t("delimiter") }}
        <select v-model="delimiter" :disabled="loading || !!(loaded.left?.sheet && loaded.right?.sheet)">
          <option value="">{{ t("auto") }}</option>
          <option value=",">{{ t("comma") }}</option>
          <option :value="'\t'">{{ t("tab") }}</option>
          <option value=";">{{ t("semicolon") }}</option>
        </select></label
      >
      <small v-if="loading" role="status">{{ t("reading") }}</small><span class="spacer" /><button
        class="btn"
        :disabled="loading"
        @click="sample"
      >
        {{ t("sample") }}</button
      ><button class="btn" :disabled="loading || (!left && !right)" @click="swap">{{ t("swap") }}</button>
      <button class="btn" :disabled="loading || (!left && !right && !loaded.left && !loaded.right)" @click="reset">
        {{ t("clear") }}
      </button>
    </div>
    <div v-show="showSources" class="sources">
      <section
        v-for="side in ['left', 'right'] as const"
        :key="side"
        class="pane source"
        :id="editorId('table-' + side)"
        data-file-drop-target
        @dragover.prevent
        @drop.prevent="!isInApp() && applyFiles(Array.from($event.dataTransfer?.files ?? []), side)"
      >
        <header class="pane-head">
          <strong>{{ t(side === "left" ? "original" : "updated") }}</strong><small
            v-if="loaded[side]"
            class="wb-clip file-label"
            :title="loaded[side]?.name"
            >{{ loaded[side]?.name }}</small
          >
          <select
            v-if="loaded[side]?.sheet"
            class="sheet-choice"
            :aria-label="t('sheet') + ' · ' + t(side === 'left' ? 'original' : 'updated')"
            :disabled="loading"
            :value="loaded[side]?.sheet"
            @change="selectSheet(side, $event)"
          >
            <option v-for="name in loaded[side]?.sheets" :key="name">{{ name }}</option>
          </select>
          <span class="spacer" /><span
            v-if="(side === 'left' ? parsedLeft : parsedRight).table?.headers.length"
            class="source-meta"
            >{{
              t("rows", {
                n: (side === "left" ? parsedLeft : parsedRight).table!.rows.length,
                c: (side === "left" ? parsedLeft : parsedRight).table!.headers.length,
              })
            }}</span
          ><button class="btn" :disabled="loading" @click="load(side)">{{ t("load") }}</button>
        </header>
        <textarea
          v-if="side === 'left'"
          v-model="left"
          :readonly="loading || !!loaded.left?.sheet"
          :aria-label="t('original')"
          :placeholder="t('sourcePlaceholder')"
          spellcheck="false"
        />
        <textarea
          v-else
          v-model="right"
          :readonly="loading || !!loaded.right?.sheet"
          :aria-label="t('updated')"
          :placeholder="t('sourcePlaceholder')"
          spellcheck="false"
        />
        <p v-if="(side === 'left' ? parsedLeft : parsedRight).error" class="source-error" role="alert">
          {{ (side === "left" ? parsedLeft : parsedRight).error }}
        </p>
      </section>
    </div>
    <section class="matchbar pane">
      <div v-show="showSources" class="key-section">
        <strong>{{ t("keys") }}</strong>
        <div v-if="common.length" class="key-options">
          <label v-for="key in common" :key="key" class="key-option" :class="{ selected: keys.includes(key) }"
            ><input v-model="keys" type="checkbox" :value="key" />{{ key }}</label
          >
        </div>
        <span v-else class="muted">{{ left && right ? t("noCommon") : t("selectKeys") }}</span>
      </div>
      <div class="toolbar">
        <span v-if="!showSources && snapshot" class="key-summary">{{
          t("keySummary", { keys: snapshot.keys.join(" + ") })
        }}</span>
        <label v-show="showSources"
          >{{ t("duplicatePolicy") }}
          <select v-model="policy">
            <option value="block">{{ t("block") }}</option>
            <option value="first">{{ t("first") }}</option>
            <option value="last">{{ t("last") }}</option>
          </select></label
        ><label v-show="showSources" class="check"><input v-model="trim" type="checkbox" />{{ t("trim") }}</label
        ><span class="spacer" /><button
          class="btn primary"
          :disabled="loading || !keys.length || !parsedLeft.table || !parsedRight.table"
          @click="run"
        >
          {{ t(result ? "rerun" : "compare") }}
        </button>
      </div>
    </section>
    <div v-if="error" class="notice danger" role="alert">{{ error }}</div>
    <div v-if="stale" class="notice stale" role="status">{{ t("stale") }}</div>
    <section class="pane results" :class="{ outdated: stale }" :aria-busy="filtering || exporting">
      <template v-if="result">
        <div class="stats" role="group" :aria-label="t('filterStatus')">
          <button
            v-for="status in statuses"
            :key="status"
            class="stat"
            :class="status"
            :aria-pressed="statusFilter === status"
            :disabled="result.blocked"
            @click="statusFilter = status"
          >
            <span>{{ t(status) }}</span><strong>{{ result.counts[status].toLocaleString() }}</strong>
          </button>
        </div>
        <div v-if="schema.length" class="schema">
          <span>{{ t("schema") }}</span><span
            v-for="column in schema"
            :key="column.name + column.kind"
            :class="column.kind === 'addedColumn' ? 'ok' : 'danger'"
            >{{ t(column.kind) }}: {{ column.name }}</span
          >
        </div>
        <div v-if="conflicts.length" class="conflicts">
          <p :class="result.blocked ? 'danger' : 'muted'">{{ result.blocked ? t("blocked") : t("resolved") }}</p>
          <details v-for="conflict in conflicts" :key="conflict.side" :open="result.blocked">
            <summary>{{ t("duplicates", { side: conflict.side, n: conflict.groups.length }) }}</summary>
            <div v-for="group in conflict.groups.slice(0, 10)" :key="JSON.stringify(group.key)" class="conflict">
              <code>{{ JSON.stringify(group.key) }}</code><span>{{
                t("conflictRows", { rows: group.rows.slice(0, 30).join(", ") + (group.rows.length > 30 ? "…" : "") })
              }}</span>
            </div>
            <p v-if="conflict.groups.length > 10" class="muted">
              {{ t("duplicateMore", { n: conflict.groups.length - 10 }) }}
            </p>
          </details>
        </div>
        <template v-if="!result.blocked">
          <div class="pane-head filters">
            <select v-model="statusFilter" :aria-label="t('filterStatus')">
              <option value="all">{{ t("allStatuses") }}</option>
              <option value="changes">{{ t("allChanges") }}</option>
              <option v-for="status in statuses" :key="status" :value="status">{{ t(status) }}</option>
            </select>
            <div class="result-search">
              <Icon name="search" :size="14" /><select v-model="searchScope" :aria-label="t('searchScope')">
                <option value="any">{{ t("searchAny") }}</option>
                <option value="key">{{ t("searchKey") }}</option>
                <option value="value">{{ t("searchValue") }}</option></select
              ><input
                v-model="search"
                type="search"
                maxlength="256"
                :aria-label="t('search')"
                :placeholder="
                  t(searchScope === 'key' ? 'searchKeyHint' : searchScope === 'value' ? 'searchValueHint' : 'search')
                "
                @keydown.esc="search = ''"
              /><button v-if="search" class="clear-search" :aria-label="t('clear')" @click="search = ''">
                <Icon name="x" :size="12" />
              </button>
            </div>
            <span class="spacer" /><button
              class="btn export-copy"
              :disabled="stale || !filtered.length || filtering || exporting"
              :title="t('exportScope', { n: filtered.length })"
              @click="output(true)"
            >
              <Icon name="clipboard-copy" :size="13" />{{ t("copy") }}</button
            ><button
              class="btn"
              :disabled="stale || !filtered.length || filtering || exporting"
              :title="t('exportScope', { n: filtered.length })"
              @click="output()"
            >
              <Icon name="download" :size="13" />{{ t("export") }}
            </button>
          </div>
          <div class="review-options">
            <label class="check"><input v-model="changesOnly" type="checkbox" />{{ t("changesOnly") }}</label
            ><label class="check"><input v-model="differentColumns" type="checkbox" />{{ t("differentColumns") }}</label
            ><span class="column-count">{{
              t("columnsCount", { shown: viewHeaders.length, total: result.headers.length })
            }}</span
            ><span class="spacer" /><span v-if="filtering" role="status">{{ t("searching") }}</span
            ><button v-if="search || statusFilter !== 'all' || differentColumns" class="reset-filter" @click="resetFilters">
              {{ t("clearFilters") }}
            </button>
          </div>
          <div
            ref="resultScroller"
            class="table-scroll selectable"
            tabindex="0"
            role="region"
            :aria-label="t('resultsRegion')"
            :title="t('pageKeyboard')"
            @keydown="pageKeys"
          >
            <table
              v-if="visible.length"
              class="summary-table"
              :style="{ width: Math.max(reviewWidth, 260 + viewHeaders.length * 180) + 'px' }"
            >
              <colgroup>
                <col style="width: 88px" />
                <col style="width: 172px" />
                <col v-for="field in viewHeaders" :key="field" style="width: 180px" />
              </colgroup>
              <thead>
                <tr>
                  <th class="status-head" scope="col">{{ t("status") }}</th>
                  <th class="key-head" scope="col">{{ t("key") }}</th>
                  <th v-for="field in viewHeaders" :key="field" scope="col">
                    <span class="column-title"
                      ><i v-if="changedFields.has(field)" class="modified-dot" :title="t('changedColumn')" />{{
                        field
                      }}</span
                    >
                  </th>
                </tr>
              </thead>
              <tbody>
                <template v-for="(row, rowIndex) in visible" :key="rowId(row)"
                  ><tr class="summary-row" :class="{ selected: expanded === rowId(row) }" @click="toggleRow(row)">
                    <td class="status-cell">
                      <span class="status" :class="row.status">{{ t(row.status) }}</span><small
                        v-if="row.status === 'changed'"
                        class="change-count"
                        >{{ row.fields.length }}</small
                      >
                    </td>
                    <td class="key-cell">
                      <button
                        class="row-disclosure"
                        :aria-label="t(expanded === rowId(row) ? 'closeReview' : 'review') + ': ' + rowId(row)"
                        :aria-expanded="expanded === rowId(row)"
                        :aria-controls="expanded === rowId(row) ? editorId('table-row-review') : undefined"
                        @click.stop="toggleRow(row)"
                        @keydown="reviewKeys($event, rowIndex, row)"
                      >
                        <Icon name="chevron-right" :size="12" :class="{ unfolded: expanded === rowId(row) }" /><span>{{
                          rowId(row)
                        }}</span>
                      </button>
                    </td>
                    <td v-for="field in viewHeaders" :key="field" :class="{ difference: row.fields.includes(field) }">
                      <template v-if="row.fields.includes(field)"
                        ><del v-if="row.before" :title="t('before')">{{ previewCell(cell(row, field, "left")) }}</del
                        ><ins v-if="row.after" :title="t('after')">{{
                          previewCell(cell(row, field, "right"))
                        }}</ins></template
                      ><span v-else class="cell-value">{{
                        previewCell(cell(row, field, row.after ? "right" : "left"))
                      }}</span>
                    </td>
                  </tr>
                  <tr v-if="expanded === rowId(row)" class="review-row">
                    <td :colspan="viewHeaders.length + 2" class="review-cell">
                      <section
                        :id="editorId('table-row-review')"
                        class="row-review"
                        :style="{ width: Math.max(280, reviewWidth - 2) + 'px' }"
                      >
                        <header class="row-review-heading">
                          <div>
                            <strong>{{ t("review") }}</strong><code>{{ rowId(row) }}</code
                            ><span class="review-count">{{ t("fieldsChanged", { n: row.fields.length }) }}</span>
                          </div>
                          <label class="check"
                            ><input v-model="differentColumns" type="checkbox" />{{ t("differentColumns") }}</label
                          ><button class="icon-btn" :aria-label="t('closeReview')" @click="expanded = ''">
                            <Icon name="x" :size="14" />
                          </button>
                        </header>
                        <p class="raw-note">
                          {{ t("rawStrings") }}<span v-if="snapshot?.trim"> {{ t("ignoredWhitespace") }}</span>
                        </p>
                        <div v-if="!reviewFields.length" class="field-empty">
                          <span>{{ t("noChangedFields") }}</span><button class="btn" @click="differentColumns = false">
                            {{ t("showAllFields") }}
                          </button>
                        </div>
                        <table v-else class="field-table">
                          <colgroup>
                            <col style="width: 23%" />
                            <col style="width: 38.5%" />
                            <col style="width: 38.5%" />
                          </colgroup>
                          <thead>
                            <tr>
                              <th scope="col">{{ t("field") }}</th>
                              <th scope="col">{{ t("before") }}</th>
                              <th scope="col">{{ t("after") }}</th>
                            </tr>
                          </thead>
                          <tbody>
                            <tr
                              v-for="field in visibleReviewFields"
                              :key="field.name"
                              :class="{ 'modified-field': field.changed }"
                            >
                              <th scope="row">
                                <span class="field-name">{{ field.name }}</span><span
                                  v-if="snapshot?.keys.includes(field.name)"
                                  class="key-badge"
                                  >{{ t("keyField") }}</span
                                ><span v-if="field.changed" class="field-kind" :class="field.kind">{{ t(field.kind) }}</span>
                              </th>
                              <td
                                v-for="side in ['before', 'after'] as const"
                                :key="side"
                                :class="{
                                  'value-absent': !field[side].exists,
                                  'value-before': side === 'before' && field.changed,
                                  'value-after': side === 'after' && field.changed,
                                }"
                              >
                                <div class="value-top">
                                  <span v-if="!field[side].exists" class="value-state">{{
                                    reviewValue(field[side])
                                  }}</span><span v-else-if="field[side].value === ''" class="value-state">{{
                                    t("emptyValue")
                                  }}</span
                                  ><span v-else class="value-type">string</span
                                  ><button
                                    class="value-copy"
                                    :disabled="!field[side].exists || stale"
                                    :title="t('copyValue')"
                                    :aria-label="t('copyValue') + ': ' + field.name + ' · ' + t(side)"
                                    @click="copyValue(field[side], field.name, side)"
                                  >
                                    <Icon name="clipboard-copy" :size="13" />
                                  </button>
                                </div>
                                <pre v-if="field[side].exists">{{ reviewValue(field[side]) }}</pre>
                                <small v-if="field[side].value.length > 2000" class="truncated">{{
                                  t("previewTruncated", { n: 2000 })
                                }}</small>
                              </td>
                            </tr>
                          </tbody>
                        </table>
                        <button
                          v-if="visibleReviewFields.length < reviewFields.length"
                          class="btn more-fields"
                          @click="detailLimit += 80"
                        >
                          {{ t("moreFields", { n: Math.min(80, reviewFields.length - visibleReviewFields.length) }) }}
                        </button>
                      </section>
                    </td>
                  </tr></template
                >
              </tbody>
            </table>
            <div v-else class="no-results">
              <Icon name="list-filter" :size="24" /><strong>{{
                !result.rows.length
                  ? t("noRecords")
                  : !search && statusFilter === "changes" && result.counts.same === result.rows.length
                    ? t("allSame")
                    : t("noResults")
              }}</strong>
              <p>{{ t("noResultsHelp") }}</p>
              <button v-if="result.rows.length" class="btn" @click="resetFilters">
                {{ t(statusFilter === "changes" && !search ? "showAll" : "clearFilters") }}
              </button>
            </div>
          </div>
          <footer class="result-foot">
            <div class="page-range" aria-live="polite">
              {{ t("pageRange", { start: paged.start, end: paged.end, total: filtered.length })
              }}<small v-if="effectivePageSize < pageSize">{{ t("pageBudget", { n: effectivePageSize }) }}</small>
            </div>
            <div class="pagination">
              <label
                >{{ t("perPage")
                }}<select v-model.number="pageSize" @change="changePage(1)">
                  <option :value="25">25</option>
                  <option :value="50">50</option>
                  <option :value="100">100</option>
                </select></label
              ><button
                class="page-edge"
                :disabled="paged.page === 1"
                :aria-label="t('firstPage')"
                :title="t('firstPage')"
                @click="changePage(1)"
              >
                «</button
              ><button
                :disabled="paged.page === 1"
                :aria-label="t('previousPage')"
                :title="t('previousPage')"
                @click="changePage(paged.page - 1)"
              >
                <Icon name="chevron-left" :size="14" /></button
              ><span>{{ t("page", { page: paged.page, pages: paged.pages }) }}</span
              ><button
                :disabled="paged.page === paged.pages"
                :aria-label="t('nextPage')"
                :title="t('nextPage')"
                @click="changePage(paged.page + 1)"
              >
                <Icon name="chevron-right" :size="14" /></button
              ><button
                class="page-edge"
                :disabled="paged.page === paged.pages"
                :aria-label="t('lastPage')"
                :title="t('lastPage')"
                @click="changePage(paged.pages)"
              >
                »
              </button>
            </div>
          </footer>
          <div class="export-scope" :title="t('exportSafety')">{{ t("exportScope", { n: filtered.length }) }}</div>
        </template>
      </template>
      <div v-else class="empty">
        <div class="empty-symbol">⇄</div>
        <h3>{{ t("empty") }}</h3>
        <p>{{ t("emptyDetail") }}</p>
        <button class="btn" :disabled="loading" @click="sample">{{ t("sample") }}</button><small>{{
          t("exampleHint")
        }}</small>
      </div>
    </section>
    <footer class="page-foot">
      <span>{{ t("limits") }}</span><span role="status" class="ok">{{ note }}</span>
    </footer>
  </div>
</template>

<style scoped>
.reconcile {
  gap: 9px;
  overflow: auto;
  min-height: 0;
}
.reconcile .btn {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  gap: 5px;
  font-size: 11px;
  min-height: 27px;
}
.toolbar {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 9px;
}
.toolbar label {
  display: flex;
  align-items: center;
  gap: 7px;
  font-size: 12px;
}
.toolbar small {
  font-size: 11px;
  color: var(--muted);
}
.input-toggle {
  color: var(--muted);
}
.input-toggle:has([name="chevron-right"]) {
  color: var(--text);
}
.sources {
  display: grid;
  grid-template-columns: 1fr 1fr;
  gap: 10px;
  flex: 0 0 150px;
  min-height: 125px;
}
.source textarea {
  width: 100%;
  flex: 1;
  min-height: 85px;
  border: 0;
  background: transparent;
  padding: 9px 12px;
  resize: vertical;
  font: 11px/1.65 var(--mono);
  white-space: pre;
}
.source textarea[readonly] {
  resize: none;
  color: var(--wb-ink, var(--text));
}
.file-label {
  min-width: 0;
  flex: 0 1 auto;
  color: var(--muted);
  max-width: 32%;
  font-size: 10px;
}
.sheet-choice {
  max-width: 32%;
  padding: 3px 4px;
  min-width: 68px;
  font-size: 11px;
}
.source .pane-head {
  white-space: nowrap;
  min-height: 34px;
}
.source .pane-head:has(.sheet-choice) .source-meta {
  display: none;
}
.source .pane-head .spacer {
  flex-shrink: 1;
}
.source-meta {
  font-size: 10px;
}
.source-error {
  font-size: 11px;
  margin: 0;
  padding: 6px 12px;
  color: var(--danger);
  border-top: 1px solid var(--line);
}
.matchbar {
  padding: 8px 12px;
  gap: 9px;
  flex-shrink: 0;
}
.key-section {
  display: flex;
  gap: 12px;
  align-items: center;
  flex-wrap: wrap;
}
.key-section > strong {
  font-size: 11px;
  flex-shrink: 0;
}
.key-options {
  display: flex;
  flex-wrap: wrap;
  gap: 5px;
  max-height: 72px;
  overflow: auto;
}
.key-option {
  display: flex;
  align-items: center;
  gap: 4px;
  border: 1px solid var(--line);
  padding: 2px 7px;
  border-radius: 5px;
  font: 11px var(--mono);
}
.key-option.selected {
  background: var(--accent-soft);
  border-color: color-mix(in srgb, var(--accent) 55%, var(--line));
  color: var(--accent);
}
.key-summary {
  font: 11px var(--mono);
  color: var(--muted);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  max-width: 65%;
}
input[type="checkbox"] {
  accent-color: var(--accent);
  margin: 0;
}
.check {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  font-size: 11px;
  white-space: nowrap;
}
.results {
  flex: 1;
  min-height: 270px;
  overflow: hidden;
  display: flex;
  flex-direction: column;
}
.outdated {
  opacity: 0.72;
}
.stats {
  display: grid;
  grid-template-columns: repeat(4, 1fr);
  padding: 7px 8px;
  border-bottom: 1px solid var(--line);
  gap: 4px;
  flex-shrink: 0;
}
.stat {
  position: relative;
  display: flex;
  align-items: baseline;
  justify-content: space-between;
  gap: 9px;
  padding: 4px 12px;
  border: 1px solid transparent;
  border-radius: 6px;
  background: transparent;
  text-align: left;
}
.stat:hover {
  background: var(--soft);
}
.stat[aria-pressed="true"] {
  background: var(--accent-soft);
  border-color: color-mix(in srgb, var(--accent) 25%, transparent);
}
.stat:disabled {
  cursor: default;
}
.stat span {
  font-size: 11px;
}
.stat strong {
  font-size: 21px;
  line-height: 1.35;
  font-weight: 600;
  font-variant-numeric: tabular-nums;
}
.added {
  color: var(--ok);
}
.removed {
  color: var(--danger);
}
.changed {
  color: var(--accent);
}
.same {
  color: var(--muted);
}
.schema {
  display: flex;
  flex-wrap: wrap;
  gap: 10px;
  padding: 6px 12px;
  font-size: 10px;
  border-bottom: 1px solid var(--line);
  flex-shrink: 0;
}
.conflicts {
  padding: 6px 12px;
  background: var(--soft);
  font-size: 11px;
  max-height: 160px;
  overflow: auto;
  flex-shrink: 0;
}
.conflicts p {
  margin: 5px 0;
}
.conflicts summary {
  cursor: pointer;
}
.conflict {
  display: flex;
  gap: 14px;
  padding: 4px 0;
}
.conflict code {
  overflow-wrap: anywhere;
  max-width: 60%;
}
.filters {
  flex-wrap: wrap;
  gap: 7px;
  color: var(--text);
  padding: 8px 12px;
  flex-shrink: 0;
}
.filters > select {
  font-size: 11px;
  max-width: 125px;
  padding: 5px 7px;
}
.result-search {
  display: flex;
  align-items: center;
  gap: 6px;
  border: 1px solid var(--line);
  border-radius: 6px;
  padding: 0 7px;
  flex: 1;
  min-width: 200px;
  max-width: 490px;
  color: var(--muted);
  background: var(--panel);
}
.result-search:focus-within {
  border-color: var(--accent);
  box-shadow: 0 0 0 2px var(--accent-soft);
}
.result-search select {
  border: 0;
  border-right: 1px solid var(--line);
  border-radius: 0;
  background: transparent;
  padding: 0 6px 0 0;
  color: var(--muted);
  font-size: 10px;
  max-width: 105px;
}
.result-search input[type="search"] {
  flex: 1;
  width: 0;
  min-width: 65px;
  max-width: 100%;
  border: 0;
  border-radius: 0;
  background: transparent;
  padding: 5px 0;
  font-size: 11px;
  outline: 0;
  box-shadow: none;
}
.result-search input::-webkit-search-cancel-button {
  display: none;
}
.clear-search {
  display: grid;
  place-items: center;
  border: 0;
  background: none;
  padding: 1px;
  color: var(--muted);
}
.review-options {
  display: flex;
  align-items: center;
  gap: 15px;
  padding: 6px 12px;
  border-bottom: 1px solid var(--line);
  font-size: 10px;
  color: var(--muted);
  flex-shrink: 0;
}
.review-options .check {
  font-size: 10px;
}
.column-count {
  font: 10px var(--mono);
  white-space: nowrap;
}
.reset-filter {
  border: 0;
  background: none;
  padding: 2px 0;
  font-size: 10px;
  color: var(--accent);
  white-space: nowrap;
}
.table-scroll {
  flex: 1;
  overflow: auto;
  min-height: 140px;
  position: relative;
  scroll-padding-top: 35px;
  scrollbar-width: thin;
}
.table-scroll:focus-visible {
  outline: 2px solid var(--accent);
  outline-offset: -2px;
}
.summary-table {
  border-collapse: separate;
  border-spacing: 0;
  table-layout: fixed;
  font: 11px/1.55 var(--mono);
  min-width: 100%;
}
.summary-table > thead > tr > th {
  position: sticky;
  top: 0;
  z-index: 3;
  background: var(--soft);
  text-align: left;
  color: var(--muted);
  font-weight: 500;
  white-space: nowrap;
  padding: 8px 10px;
  border-bottom: 1px solid var(--line);
  border-right: 1px solid var(--line);
  height: 34px;
  overflow: hidden;
  text-overflow: ellipsis;
}
.summary-table > thead > tr > .status-head {
  left: 0;
  z-index: 5;
}
.summary-table > thead > tr > .key-head {
  left: 88px;
  z-index: 5;
  box-shadow: 2px 0 3px color-mix(in srgb, var(--text) 3%, transparent);
}
.summary-row > td {
  padding: 7px 10px;
  border-bottom: 1px solid var(--line);
  border-right: 1px solid var(--line);
  vertical-align: top;
  overflow-wrap: anywhere;
  background: var(--panel);
}
.summary-row {
  cursor: pointer;
}
.summary-row:hover > td {
  background: color-mix(in srgb, var(--soft) 60%, var(--panel));
}
.summary-row.selected > td {
  background: var(--accent-soft);
}
.summary-row > .status-cell {
  position: sticky;
  left: 0;
  z-index: 2;
  vertical-align: middle;
  padding-inline: 9px;
}
.summary-row > .key-cell {
  position: sticky;
  left: 88px;
  z-index: 2;
  vertical-align: middle;
  padding: 4px 6px;
  box-shadow: 2px 0 3px color-mix(in srgb, var(--text) 3%, transparent);
}
.status {
  font: 10px/1.5 var(--mono);
  white-space: nowrap;
}
.change-count {
  font: 9px var(--mono);
  padding: 1px 3px;
  margin-left: 5px;
  background: var(--accent-soft);
  color: var(--accent);
  border-radius: 3px;
}
.row-disclosure {
  display: flex;
  align-items: center;
  gap: 5px;
  border: 0;
  background: transparent;
  color: var(--text);
  font: 10px/1.5 var(--mono);
  text-align: left;
  padding: 4px 1px;
  width: 100%;
  min-height: 28px;
}
.row-disclosure > .wb-icon {
  flex-shrink: 0;
  color: var(--muted);
}
.row-disclosure > .unfolded {
  transform: rotate(90deg);
}
.row-disclosure > span:last-child {
  overflow-wrap: anywhere;
  white-space: pre-wrap;
  min-width: 0;
}
.column-title {
  display: flex;
  align-items: center;
  gap: 6px;
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
}
.modified-dot {
  height: 4px;
  width: 4px;
  flex-shrink: 0;
  background: var(--accent);
  border-radius: 50%;
}
.difference {
  background: color-mix(in srgb, var(--accent) 3%, var(--panel)) !important;
}
.summary-row.selected > .difference {
  background: color-mix(in srgb, var(--accent) 10%, var(--panel)) !important;
}
.summary-table del,
.summary-table ins {
  display: block;
  text-decoration: none;
  padding: 2px 5px;
  border-radius: 3px;
  white-space: pre-wrap;
  max-height: 100px;
  overflow: hidden;
}
.summary-table del {
  color: var(--danger);
  background: color-mix(in srgb, var(--danger) 8%, transparent);
}
.summary-table ins {
  color: var(--ok);
  background: color-mix(in srgb, var(--ok) 8%, transparent);
}
.summary-table del + ins {
  margin-top: 3px;
}
.cell-value {
  display: -webkit-box;
  -webkit-line-clamp: 3;
  -webkit-box-orient: vertical;
  overflow: hidden;
  white-space: pre-wrap;
}
.review-row > .review-cell {
  padding: 0 !important;
  border: 0 !important;
  max-width: none;
  vertical-align: top;
  background: var(--panel);
}
.row-review {
  position: sticky;
  left: 0;
  max-width: 100%;
  padding: 13px 15px 15px;
  border-top: 1px solid color-mix(in srgb, var(--accent) 30%, var(--line));
  border-bottom: 1px solid color-mix(in srgb, var(--accent) 30%, var(--line));
  background: var(--panel);
  box-shadow: inset 3px 0 var(--accent);
  font-family: inherit;
}
.row-review-heading {
  display: flex;
  align-items: center;
  gap: 10px;
  flex-wrap: wrap;
  font:
    11px/1.5 -apple-system,
    BlinkMacSystemFont,
    "Segoe UI",
    sans-serif;
}
.row-review-heading > div {
  display: flex;
  align-items: center;
  gap: 10px;
  flex-wrap: wrap;
  flex: 1;
  min-width: 0;
}
.row-review-heading strong {
  font-size: 12px;
  font-weight: 600;
  white-space: nowrap;
}
.row-review-heading code {
  font: 10px var(--mono);
  color: var(--muted);
  overflow-wrap: anywhere;
}
.review-count {
  font-size: 10px;
  color: var(--accent);
  white-space: nowrap;
}
.row-review-heading > .icon-btn {
  display: grid;
  place-items: center;
  padding: 3px;
  color: var(--muted);
}
.raw-note {
  margin: 8px 0 11px;
  font:
    10px/1.7 -apple-system,
    BlinkMacSystemFont,
    "Segoe UI",
    sans-serif;
  color: var(--muted);
}
.field-table {
  width: 100%;
  table-layout: fixed;
  border-collapse: collapse;
  font: 11px/1.5 var(--mono);
  border: 1px solid var(--line);
}
.field-table th,
.field-table td {
  position: static;
  border: 1px solid var(--line);
  padding: 7px 9px;
  text-align: left;
  vertical-align: top;
  overflow-wrap: anywhere;
  min-width: 0;
  max-width: none;
  background: var(--panel);
}
.field-table thead th {
  font:
    10px/1.4 -apple-system,
    BlinkMacSystemFont,
    "Segoe UI",
    sans-serif;
  color: var(--muted);
  font-weight: 500;
  background: var(--soft);
  padding: 7px 9px;
}
.field-table tbody th {
  font-weight: 400;
  line-height: 1.7;
}
.field-name {
  display: block;
  font-size: 10px;
  overflow-wrap: anywhere;
}
.key-badge,
.field-kind {
  display: inline-block;
  border: 1px solid var(--line);
  border-radius: 3px;
  padding: 0 4px;
  font:
    9px/1.55 -apple-system,
    BlinkMacSystemFont,
    "Segoe UI",
    sans-serif;
  margin-right: 4px;
  margin-top: 4px;
}
.key-badge {
  color: var(--muted);
}
.field-kind.changed {
  color: var(--accent);
  background: var(--accent-soft);
  border-color: transparent;
}
.field-kind.added {
  color: var(--ok);
  background: color-mix(in srgb, var(--ok) 9%, transparent);
  border-color: transparent;
}
.field-kind.removed {
  color: var(--danger);
  background: color-mix(in srgb, var(--danger) 9%, transparent);
  border-color: transparent;
}
.field-table .modified-field > th {
  box-shadow: inset 2px 0 var(--accent);
}
.field-table td.value-before {
  background: color-mix(in srgb, var(--danger) 4%, var(--panel));
}
.field-table td.value-after {
  background: color-mix(in srgb, var(--ok) 4%, var(--panel));
}
.field-table td.value-absent {
  background: var(--soft);
}
.value-top {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 6px;
  min-height: 17px;
  margin-bottom: 3px;
}
.value-state {
  font:
    9px/1.5 -apple-system,
    BlinkMacSystemFont,
    "Segoe UI",
    sans-serif;
  color: var(--muted);
}
.value-type {
  font: 9px/1.3 var(--mono);
  color: var(--muted);
  opacity: 0.7;
}
.value-copy {
  display: grid;
  place-items: center;
  border: 0;
  background: none;
  border-radius: 4px;
  padding: 2px 3px;
  color: var(--muted);
  margin-left: auto;
}
.value-copy:hover:not(:disabled) {
  color: var(--accent);
  background: var(--accent-soft);
}
.value-copy:disabled {
  opacity: 0.25;
  cursor: default;
}
.field-table pre {
  margin: 0;
  font: 11px/1.7 var(--mono);
  white-space: pre-wrap;
  overflow-wrap: anywhere;
  word-break: break-word;
  max-height: 150px;
  overflow: auto;
  user-select: text;
}
.truncated {
  display: block;
  font-size: 9px;
  line-height: 1.6;
  color: var(--muted);
  margin-top: 5px;
}
.field-empty {
  display: flex;
  align-items: center;
  justify-content: center;
  gap: 12px;
  padding: 20px;
  font-size: 11px;
  color: var(--muted);
  border: 1px solid var(--line);
  border-radius: 6px;
}
.more-fields {
  margin-top: 10px;
}
.result-foot {
  display: flex;
  justify-content: space-between;
  gap: 10px;
  align-items: center;
  font-size: 10px;
  color: var(--muted);
  padding: 7px 12px;
  border-top: 1px solid var(--line);
  flex-shrink: 0;
  flex-wrap: wrap;
}
.page-range {
  display: flex;
  flex-direction: column;
  gap: 2px;
  font-variant-numeric: tabular-nums;
}
.page-range small {
  font-size: 9px;
  color: var(--muted);
}
.pagination {
  display: flex;
  align-items: center;
  gap: 5px;
  white-space: nowrap;
}
.pagination label {
  display: flex;
  gap: 5px;
  align-items: center;
  margin-right: 5px;
  font-size: 10px;
}
.pagination select {
  font-size: 10px;
  min-height: 25px;
  padding: 3px 4px;
  background: var(--panel);
}
.pagination > button {
  display: grid;
  place-items: center;
  width: 25px;
  height: 25px;
  padding: 3px;
  border: 1px solid var(--line);
  background: var(--panel);
  border-radius: 5px;
  color: var(--text);
}
.pagination > button:disabled {
  opacity: 0.35;
  cursor: default;
}
.pagination > span {
  font-size: 10px;
  margin: 0 3px;
  min-width: 76px;
  text-align: center;
}
.export-scope {
  padding: 0 12px 7px;
  color: var(--muted);
  font-size: 9px;
  flex-shrink: 0;
}
.page-foot {
  display: flex;
  justify-content: space-between;
  gap: 10px;
  align-items: center;
  font-size: 10px;
  color: var(--muted);
  padding: 0 2px;
  flex-wrap: wrap;
  flex-shrink: 0;
}
.notice {
  padding: 7px 12px;
  background: var(--soft);
  border-radius: 6px;
  font-size: 11px;
  flex-shrink: 0;
}
.stale {
  color: var(--accent);
  background: var(--accent-soft);
}
.empty {
  display: flex;
  flex: 1;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: 10px;
  min-height: 230px;
  padding: 24px;
  text-align: center;
}
.empty-symbol {
  display: grid;
  place-items: center;
  width: 40px;
  height: 40px;
  background: var(--accent-soft);
  border-radius: 10px;
  font-size: 23px;
  color: var(--accent);
}
.empty h3 {
  font-size: 14px;
  margin: 0;
  font-weight: 600;
}
.empty p {
  font-size: 11px;
  line-height: 1.7;
  color: var(--muted);
  max-width: 470px;
  margin: 0;
}
.empty small {
  font-size: 10px;
  color: var(--muted);
}
.no-results {
  display: flex;
  flex-direction: column;
  justify-content: center;
  align-items: center;
  gap: 10px;
  text-align: center;
  padding: 25px 20px;
  min-height: 140px;
  height: 100%;
  color: var(--muted);
  font:
    11px/1.65 -apple-system,
    BlinkMacSystemFont,
    "Segoe UI",
    sans-serif;
}
.no-results > .wb-icon {
  opacity: 0.65;
}
.no-results strong {
  font-weight: 500;
  color: var(--text);
  font-size: 12px;
  max-width: 420px;
}
.no-results p {
  margin: 0;
  font-size: 11px;
}
.no-results .btn {
  margin-top: 1px;
}
@media (max-width: 1000px) {
  .filters {
    gap: 6px;
  }
  .filters > .spacer {
    display: none;
  }
  .result-search {
    max-width: none;
    min-width: 180px;
  }
  .export-copy {
    font-size: 0 !important;
    width: 28px;
    padding: 3px;
  }
  .export-copy > .wb-icon {
    width: 13px;
    height: 13px;
  }
  .stat {
    padding-inline: 8px;
  }
  .result-foot {
    gap: 7px;
  }
  .page-edge {
    display: none !important;
  }
}
@media (max-width: 760px) {
  .source .pane-head {
    gap: 5px;
  }
  .source-meta {
    display: none;
  }
  .source .pane-head > strong {
    font-size: 11px;
  }
  .file-label {
    max-width: 28%;
    font-size: 9px;
  }
  .sheet-choice {
    min-width: 60px;
    font-size: 10px;
  }
  .source .btn {
    padding-inline: 6px;
  }
  .stat {
    padding: 4px 6px;
    gap: 4px;
  }
  .stat strong {
    font-size: 19px;
  }
  .filters {
    padding: 7px 9px;
  }
  .filters > .result-search {
    flex: 1;
    min-width: 180px;
  }
  .result-search select {
    max-width: 80px;
  }
  .result-search input[type="search"] {
    font-size: 10px;
  }
  .review-options {
    gap: 10px;
    padding-inline: 9px;
  }
  .review-options .check {
    font-size: 9px;
  }
  .column-count {
    font-size: 9px;
  }
  .row-review {
    padding: 10px;
  }
  .row-review-heading > div {
    gap: 7px;
  }
  .row-review-heading .check {
    font-size: 10px;
  }
  .result-foot {
    padding-inline: 9px;
  }
  .pagination {
    gap: 4px;
  }
  .pagination label {
    font-size: 9px;
  }
  .pagination > span {
    min-width: 70px;
    font-size: 9px;
  }
  .pagination > button {
    width: 23px;
    height: 23px;
  }
  .page-range {
    font-size: 9px;
  }
  .export-scope {
    font-size: 9px;
    padding-inline: 9px;
  }
}
@media (max-width: 560px) {
  .sources {
    grid-template-columns: 1fr;
    flex-basis: auto;
  }
  .source {
    min-height: 145px;
  }
  .source textarea {
    min-height: 95px;
  }
  .stat {
    flex-direction: column;
    gap: 0;
    align-items: flex-start;
  }
  .stat strong {
    font-size: 18px;
  }
  .toolbar {
    gap: 7px;
  }
  .toolbar label {
    font-size: 11px;
  }
  .key-summary {
    font-size: 10px;
    max-width: 58%;
  }
  .results {
    min-height: 350px;
    flex-shrink: 0;
  }
  .filters > .result-search {
    order: 3;
    flex-basis: 100%;
  }
  .filters > .btn:not(.export-copy) {
    margin-left: auto;
  }
  .review-options .column-count {
    display: none;
  }
  .review-options {
    gap: 10px;
    flex-wrap: wrap;
  }
  .result-foot {
    align-items: flex-start;
  }
  .pagination {
    margin-left: auto;
  }
  .row-review-heading > div {
    flex-basis: 100%;
  }
  .field-table th,
  .field-table td {
    padding: 6px;
  }
  .field-table pre {
    font-size: 10px;
  }
  .value-state {
    font-size: 8px;
  }
  .raw-note {
    font-size: 9px;
  }
  .page-foot {
    font-size: 9px;
  }
  .input-toggle {
    font-size: 10px !important;
  }
}
@media (prefers-reduced-motion: reduce) {
  .reconcile * {
    scroll-behavior: auto !important;
    transition: none !important;
    animation: none !important;
  }
}
</style>
