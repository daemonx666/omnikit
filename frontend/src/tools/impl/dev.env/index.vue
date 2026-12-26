<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, reactive, ref, shallowRef, watch } from "vue";
import { useRoute } from "vue-router";
import Icon from "../../../workbench/Icon.vue";
import { useWorkingDocument } from "../../../workbench/tools/workingDocument";
import { readText, receiveFiles, type WorkspaceFile } from "../../../workbench/tools/openFiles";
import { takePendingInput } from "../../../stores/handoff";
import { isInApp } from "../../../stores/settings";
import { baseName, onFilesDropped, pickFiles } from "../../toolkit/files";
import { copyText } from "../../toolkit/clipboard";
import { saveFile } from "../../toolkit/file";
import { useToolI18n } from "../../toolkit/i18n";
import messages from "./messages";
import {
  compareEnv,
  EnvError,
  exportEnvReport,
  filterEnvRows,
  MAX_BYTES,
  parseEnv,
  type EnvComparison,
  type EnvDocument,
  type EnvRow,
  type EnvStatus,
  type Side,
  type StatusFilter,
} from "./logic";
const { t } = useToolI18n(messages),
  route = useRoute();
const root = ref<HTMLElement>(),
  left = ref(takePendingInput("dev.env") ?? ""),
  right = ref("");
const names = reactive<Record<Side, string>>({ left: "", right: "" });
const revealed = reactive<Record<Side, boolean>>({ left: false, right: false });
const editing = reactive<Record<Side, boolean>>({ left: false, right: false });
const touched = reactive<Record<Side, boolean>>({ left: false, right: false });
const loading = ref(false),
  exporting = ref(false),
  compactInputs = ref(false),
  stale = ref(false);
const issue = ref(""),
  notice = ref(""),
  query = ref(""),
  searchText = ref(""),
  searching = ref(false),
  status = ref<StatusFilter>("changes"),
  page = ref(1),
  issueLimit = ref(60);
const result = shallowRef<EnvComparison | null>(null);
let searchTimer: ReturnType<typeof setTimeout> | undefined, observer: MutationObserver | undefined;
useWorkingDocument(() => !!(left.value || right.value || names.left || names.right || result.value));
function parse(text: string): { data: EnvDocument | null; error: string } {
  try {
    return { data: parseEnv(text), error: "" };
  } catch (error) {
    return { data: null, error: error instanceof EnvError ? t(error.code) : t("failure") };
  }
}
const parsed = computed(() => ({ left: parse(left.value), right: parse(right.value) }));
const provided = computed(() => ({
  left: !!(left.value || names.left || touched.left),
  right: !!(right.value || names.right || touched.right),
}));
const canCompare = computed(
  () => provided.value.left && provided.value.right && !!parsed.value.left.data && !!parsed.value.right.data,
);
const anyRevealed = computed(() => revealed.left || revealed.right);
const statuses: EnvStatus[] = ["added", "removed", "changed", "same", "duplicate", "invalid"];
const filtered = computed(() => filterEnvRows(result.value?.rows ?? [], status.value, searchText.value));
const pages = computed(() => Math.max(1, Math.ceil(filtered.value.length / 50)));
const currentPage = computed(() => Math.min(page.value, pages.value));
const visible = computed(() => filtered.value.slice((currentPage.value - 1) * 50, currentPage.value * 50));
const reportRows = computed(() => filtered.value.filter((row) => row.status !== "same"));
const omittedWarnings = computed(
  () => (parsed.value.left.data?.warningsOmitted ?? 0) + (parsed.value.right.data?.warningsOmitted ?? 0),
);
const incomplete = computed(() => parsed.value.left.data?.incomplete || parsed.value.right.data?.incomplete);
const diagnostics = computed(() =>
  (["left", "right"] as const).flatMap((side) => (parsed.value[side].data?.issues ?? []).map((item) => ({ ...item, side }))),
);
function activeTool() {
  return !!root.value && !root.value.closest("[inert]") && !document.hidden;
}
function mask() {
  revealed.left = revealed.right = false;
  editing.left = editing.right = false;
  const selection = window.getSelection();
  if (selection?.anchorNode && root.value?.contains(selection.anchorNode)) selection.removeAllRanges();
}
function hideAll() {
  mask();
  notice.value = t("remasked");
}
function reveal(side: Side) {
  if (!activeTool()) return;
  revealed[side] = !revealed[side];
  if (!revealed[side]) editing[side] = false;
}
function edit(side: Side) {
  if (!activeTool()) return;
  if (revealed[side] && editing[side]) {
    editing[side] = false;
    return;
  }
  revealed[side] = true;
  editing[side] = true;
  touched[side] = true;
  compactInputs.value = false;
  void nextTick(() => root.value?.querySelector<HTMLTextAreaElement>(`textarea[data-env-side="${side}"]`)?.focus());
}
watch(
  [left, right],
  () => {
    if (result.value) stale.value = true;
    issue.value = notice.value = "";
  },
  { flush: "sync" },
);
watch(
  query,
  (value) => {
    clearTimeout(searchTimer);
    if ((result.value?.rows.length ?? 0) > 2000) {
      searching.value = true;
      searchTimer = setTimeout(() => {
        searchText.value = value;
        searching.value = false;
      }, 150);
    } else {
      searchText.value = value;
      searching.value = false;
    }
  },
  { flush: "sync" },
);
watch([searchText, status], () => {
  page.value = 1;
});
watch(() => route.fullPath, mask, { flush: "sync" });
function compare() {
  if (!canCompare.value || loading.value) return;
  mask();
  issue.value = notice.value = "";
  result.value = compareEnv(parsed.value.left.data!, parsed.value.right.data!);
  stale.value = false;
  compactInputs.value = true;
  page.value = 1;
  clearTimeout(searchTimer);
  searchText.value = query.value;
  searching.value = false;
}
function resetFilters() {
  query.value = searchText.value = "";
  status.value = "all";
  page.value = 1;
  clearTimeout(searchTimer);
  searching.value = false;
}
function clear() {
  mask();
  left.value = right.value = "";
  names.left = names.right = "";
  touched.left = touched.right = false;
  result.value = null;
  stale.value = false;
  compactInputs.value = false;
  resetFilters();
  status.value = "changes";
  issue.value = notice.value = "";
}
function swap() {
  mask();
  [left.value, right.value] = [right.value, left.value];
  [names.left, names.right] = [names.right, names.left];
  [touched.left, touched.right] = [touched.right, touched.left];
}
async function applyFiles(files: WorkspaceFile[], side: Side, allowBackground = false) {
  if (!files.length || loading.value || (!allowBackground && !activeTool())) return;
  if (files.length > 2) {
    issue.value = t("maxFiles");
    return;
  }
  mask();
  loading.value = true;
  issue.value = notice.value = "";
  try {
    const batch = await Promise.all(
      files.map(async (file) => ({
        name: baseName(typeof file === "string" ? file : file.name),
        text: await readText(file, MAX_BYTES),
      })),
    );
    if (batch.length === 2) {
      names.left = batch[0].name;
      names.right = batch[1].name;
      left.value = batch[0].text;
      right.value = batch[1].text;
      touched.left = touched.right = true;
    } else {
      names[side] = batch[0].name;
      if (side === "left") left.value = batch[0].text;
      else right.value = batch[0].text;
      touched[side] = true;
    }
    compactInputs.value = false;
    // Selecting a pair is an explicit request to compare. Keep hand-edited
    // input manual so a half-typed value never replaces the last result.
    if (canCompare.value) {
      loading.value = false;
      resetFilters();
      status.value = "changes";
      compare();
    }
    notice.value = t("loaded", { n: batch.length });
  } catch {
    issue.value = t("readError");
  } finally {
    loading.value = false;
    mask();
  }
}
async function load(side: Side) {
  if (loading.value) return;
  try {
    if (isInApp()) {
      const files = await pickFiles({ multiple: true, title: t("load") });
      await applyFiles(files, side);
    } else {
      const input = document.createElement("input");
      input.type = "file";
      input.multiple = true;
      input.onchange = () => void applyFiles(Array.from(input.files ?? []), side);
      input.click();
    }
  } catch {
    issue.value = t("readError");
  }
}
function lineText(lines: number[]) {
  return lines.length ? lines.slice(0, 8).join(", ") + (lines.length > 8 ? "…" : "") : "—";
}
function valueText(row: EnvRow, side: Side) {
  if (row.status === "invalid") return t("invalidValue");
  if (row[side].length > 1) return t("ambiguous");
  if (!row[side].length) return t("absent");
  if (!revealed[side]) return t("masked");
  return JSON.stringify(row[side][0].value.slice(0, 240)) + (row[side][0].value.length > 240 ? "…" : "");
}
async function report(copy = false) {
  if (stale.value || searching.value || loading.value || exporting.value || !reportRows.value.length) return;
  exporting.value = true;
  issue.value = "";
  const rows = reportRows.value;
  try {
    const csv = exportEnvReport(rows);
    if (copy) {
      await copyText(csv.slice(1));
      notice.value = t("copied", { n: rows.length });
    } else if (await saveFile("environment-changes.csv", csv)) notice.value = t("exported", { n: rows.length });
  } catch {
    issue.value = t("failure");
  } finally {
    exporting.value = false;
  }
}
function sample() {
  clear();
  names.left = ".env.staging";
  names.right = ".env.production";
  left.value =
    '# Local demonstration only\nexport APP_ENV=staging\nPORT=8080\nDATABASE_URL="postgres://demo:local-only@localhost/app"\nEMPTY=\nFEATURE_LEGACY=true\nREPEATED=first\nREPEATED=second\nBROKEN="demo';
  right.value =
    '# Local demonstration only\nPORT=8080\nAPP_ENV=production\nDATABASE_URL="postgres://demo:local-only@localhost/app_v2"\nEMPTY=\nFEATURE_NEW=true\nREPEATED=second\nBROKEN="demo-fixed"';
  compare();
}
const incomingFiles = receiveFiles("dev.env");
const offDrop = onFilesDropped(({ paths, target }) => {
  if (activeTool() && ["env-diff", "env-left", "env-right"].includes(target))
    void applyFiles(paths, target === "env-right" ? "right" : "left");
});
function onVisibility() {
  if (document.hidden) mask();
}
onMounted(() => {
  window.addEventListener("blur", mask);
  document.addEventListener("visibilitychange", onVisibility);
  const sheet = root.value?.closest(".sheet");
  if (sheet) {
    observer = new MutationObserver(() => {
      if (!activeTool()) mask();
    });
    observer.observe(sheet, { attributes: true, attributeFilter: ["inert", "style", "aria-hidden"] });
  }
  if (incomingFiles.length) void applyFiles(incomingFiles, "left", true);
});
onBeforeUnmount(() => {
  mask();
  offDrop();
  clearTimeout(searchTimer);
  observer?.disconnect();
  window.removeEventListener("blur", mask);
  document.removeEventListener("visibilitychange", onVisibility);
});
</script>

<template>
  <div
    id="env-diff"
    ref="root"
    class="env-diff tool-page"
    data-file-drop-target
    :aria-busy="loading || exporting"
    @dragover.prevent
    @drop.prevent="!isInApp() && applyFiles(Array.from($event.dataTransfer?.files ?? []), 'left')"
  >
    <div class="toolbar">
      <span class="privacy-label" :title="t('privacyDetail')"><Icon name="shield-check" :size="14" />{{ t("privacy") }}</span
      ><button v-if="anyRevealed" class="btn mask-all" @click="hideAll">
        <Icon name="eye" :size="13" />{{ t("hideAll") }}</button
      ><span class="spacer" /><button class="btn" :disabled="loading" @click="sample">{{ t("sample") }}</button
      ><button class="btn" :disabled="loading || (!provided.left && !provided.right)" @click="swap">{{ t("swap") }}</button
      ><button class="btn" :disabled="loading || (!provided.left && !provided.right)" @click="clear">
        {{ t("clear") }}
      </button>
    </div>
    <div class="sources" :class="{ compact: compactInputs }">
      <section
        v-for="side in ['left', 'right'] as const"
        :id="'env-' + side"
        :key="side"
        class="pane source"
        :class="{ revealed: revealed[side] }"
        data-file-drop-target
        @dragover.prevent
        @drop.stop.prevent="!isInApp() && applyFiles(Array.from($event.dataTransfer?.files ?? []), side)"
      >
        <header class="pane-head">
          <strong>{{ t(side === "left" ? "baseline" : "incoming") }}</strong><span v-if="names[side]" class="file-name">{{
            names[side]
          }}</span
          ><span class="spacer" /><button class="btn" :disabled="loading" @click="load(side)">
            <Icon name="folder-open" :size="13" />{{ t("load") }}
          </button>
        </header>
        <div class="source-summary">
          <span v-if="parsed[side].data && provided[side]" class="source-count">{{
            t("sourceStats", { keys: parsed[side].data!.entries.size, lines: parsed[side].data!.lines })
          }}</span><span v-else class="muted">{{ t("hidden") }}</span>
          <div class="source-actions">
            <button class="source-action" :disabled="loading" :aria-pressed="revealed[side]" @click="reveal(side)">
              <Icon name="eye" :size="12" />{{ t(revealed[side] ? "hideValues" : "showValues") }}</button
            ><button
              class="source-action"
              :disabled="loading"
              :aria-expanded="revealed[side] && editing[side]"
              @click="edit(side)"
            >
              {{ t(revealed[side] ? (editing[side] ? "closeEditor" : "editSource") : "showAndEdit") }}
            </button>
          </div>
        </div>
        <template v-if="revealed[side] && editing[side]"
          ><div class="source-revealed-note"><Icon name="eye" :size="12" />{{ t("sourceRevealNote") }}</div>
          <textarea
            v-if="side === 'left'"
            v-model="left"
            data-env-side="left"
            :aria-label="t('baseline')"
            :placeholder="t('placeholder')"
            :readonly="loading"
            maxlength="2000000"
            spellcheck="false"
            autocomplete="off"
            autocapitalize="off"
          /><textarea
            v-else
            v-model="right"
            data-env-side="right"
            :aria-label="t('incoming')"
            :placeholder="t('placeholder')"
            :readonly="loading"
            maxlength="2000000"
            spellcheck="false"
            autocomplete="off"
            autocapitalize="off"
          />
        </template>
        <div v-else-if="!compactInputs" class="key-preview">
          <template v-if="parsed[side].data?.entries.size"
            ><span v-for="key in [...parsed[side].data!.entries.keys()].slice(0, 8)" :key="key">{{ key }}</span
            ><small v-if="parsed[side].data!.entries.size > 8">+{{ parsed[side].data!.entries.size - 8 }}</small></template
          >
          <p v-else>{{ t("emptySource") }}</p>
        </div>
        <p v-if="parsed[side].error" class="source-error" role="alert">{{ parsed[side].error }}</p>
      </section>
    </div>
    <div class="compare-row">
      <details v-if="diagnostics.length" class="diagnostics" :title="t('diagnosticsHelp')">
        <summary>
          <Icon name="circle-alert" :size="13" />{{ t("diagnostics") }}<span>{{ diagnostics.length }}</span>
        </summary>
        <div class="diagnostic-list">
          <p v-if="incomplete" class="partial-warning">{{ t("partialWarning") }}</p>
          <p v-if="omittedWarnings" class="partial-warning">{{ t("warningsOmitted", { n: omittedWarnings }) }}</p>
          <div
            v-for="item in diagnostics.slice(0, issueLimit)"
            :key="item.side + ':' + item.line + ':' + item.code"
            class="diagnostic"
            :class="{ warning: item.severity === 'warning' }"
          >
            <span class="diagnostic-location"
              >{{ t(item.side === "left" ? "baseline" : "incoming") }} · {{ t("lineAt", { n: item.line }) }}</span
            ><code v-if="item.key">{{ item.key }}</code
            ><span>{{ t(item.code) }}</span>
          </div>
          <button v-if="issueLimit < diagnostics.length" class="btn" @click="issueLimit += 60">
            {{ t("moreIssues", { n: Math.min(60, diagnostics.length - issueLimit) }) }}
          </button>
        </div>
      </details>
      <span class="spacer" /><span v-if="loading" class="muted" role="status">{{ t("reading") }}</span
      ><button class="btn primary" :disabled="loading || !canCompare" @click="compare">
        {{ t(result ? "compareAgain" : "compare") }}
      </button>
    </div>
    <p v-if="issue" class="notice danger" role="alert">{{ issue }}</p>
    <p v-if="stale" class="notice stale" role="status">{{ t("stale") }}</p>
    <section class="pane results" :class="{ stale: stale }">
      <template v-if="result"
        ><div class="stats" role="group" :aria-label="t('filter')">
          <button v-for="kind in statuses" :key="kind" :class="kind" :aria-pressed="status === kind" @click="status = kind">
            <span>{{ t(kind) }}</span><strong>{{ result.counts[kind].toLocaleString() }}</strong>
          </button>
        </div>
        <div class="filters">
          <select v-model="status" :aria-label="t('filter')">
            <option value="all">{{ t("all") }}</option>
            <option value="changes">{{ t("changes") }}</option>
            <option value="issues">{{ t("issues") }}</option>
            <option v-for="kind in statuses" :key="kind" :value="kind">{{ t(kind) }}</option>
          </select>
          <div class="search">
            <Icon name="search" :size="13" /><input
              v-model="query"
              type="search"
              maxlength="256"
              :aria-label="t('search')"
              :placeholder="t('search')"
              @keydown.esc="query = ''"
            />
          </div>
          <span class="spacer" /><button
            class="btn copy-report"
            :disabled="stale || !reportRows.length || searching || exporting"
            :title="t('reportScope', { n: reportRows.length })"
            aria-describedby="env-report-scope"
            @click="report(true)"
          >
            <Icon name="clipboard-copy" :size="13" />{{ t("copyReport") }}</button
          ><button
            class="btn"
            :disabled="stale || !reportRows.length || searching || exporting"
            :title="t('reportScope', { n: reportRows.length })"
            aria-describedby="env-report-scope"
            @click="report()"
          >
            <Icon name="download" :size="13" />{{ t("report") }}
          </button>
        </div>
        <div
          class="table-scroll selectable"
          tabindex="0"
          role="region"
          :aria-label="t('resultsRegion')"
          :title="anyRevealed ? t('valuePreview', { n: 240 }) : undefined"
        >
          <table v-if="visible.length">
            <colgroup>
              <col style="width: 78px" />
              <col style="width: 150px" />
              <col style="width: 58px" />
              <col />
              <col style="width: 58px" />
              <col />
            </colgroup>
            <thead>
              <tr>
                <th>{{ t("status") }}</th>
                <th>{{ t("variable") }}</th>
                <th>{{ t("lines") }}</th>
                <th>
                  <span>{{ t("baseline") }}</span><button
                    :aria-pressed="revealed.left"
                    :aria-label="t(revealed.left ? 'hideValues' : 'showValues') + ' · ' + t('baseline')"
                    @click="reveal('left')"
                  >
                    <Icon name="eye" :size="12" />
                  </button>
                </th>
                <th>{{ t("lines") }}</th>
                <th>
                  <span>{{ t("incoming") }}</span><button
                    :aria-pressed="revealed.right"
                    :aria-label="t(revealed.right ? 'hideValues' : 'showValues') + ' · ' + t('incoming')"
                    @click="reveal('right')"
                  >
                    <Icon name="eye" :size="12" />
                  </button>
                </th>
              </tr>
            </thead>
            <tbody>
              <tr v-for="row in visible" :key="row.id">
                <td>
                  <span class="status" :class="row.status">{{ t(row.status) }}</span>
                </td>
                <th scope="row" class="variable-name">{{ row.name || t("unknownKey") }}</th>
                <td class="line-numbers">{{ lineText(row.leftLines) }}</td>
                <td class="value" :class="{ masked: !revealed.left && row.left.length === 1, absent: !row.left.length }">
                  {{ valueText(row, "left") }}
                </td>
                <td class="line-numbers">{{ lineText(row.rightLines) }}</td>
                <td class="value" :class="{ masked: !revealed.right && row.right.length === 1, absent: !row.right.length }">
                  {{ valueText(row, "right") }}
                </td>
              </tr>
            </tbody>
          </table>
          <div v-else class="empty-result">
            <Icon name="list-filter" :size="23" /><strong>{{
              result.rows.length && result.counts.same === result.rows.length && status === "changes" && !query
                ? t("noChanges")
                : t("noResults")
            }}</strong>
            <p>{{ t("noResultsDetail") }}</p>
            <button class="btn" @click="resetFilters">
              {{ t(status === "changes" && !query ? "showAll" : "resetFilters") }}
            </button>
          </div>
        </div>
        <footer class="result-footer">
          <div class="record-range" aria-live="polite">
            {{
              t("range", {
                start: filtered.length ? (currentPage - 1) * 50 + 1 : 0,
                end: Math.min(currentPage * 50, filtered.length),
                total: filtered.length,
              })
            }}<button v-if="query || status !== 'all'" @click="resetFilters">{{ t("resetFilters") }}</button>
          </div>
          <span class="report-meta" :title="t('reportScope', { n: reportRows.length })"
            ><Icon name="shield-check" :size="11" /><span>{{ t("reportMetadata") }}</span></span
          >
          <div class="pagination">
            <button class="btn" :disabled="currentPage === 1" :aria-label="t('previous')" @click="page = currentPage - 1">
              <Icon name="chevron-left" :size="13" /></button
            ><span>{{ t("page", { page: currentPage, pages }) }}</span
            ><button class="btn" :disabled="currentPage === pages" :aria-label="t('next')" @click="page = currentPage + 1">
              <Icon name="chevron-right" :size="13" />
            </button>
          </div>
        </footer>
        <span id="env-report-scope" class="sr-only">{{ t("reportScope", { n: reportRows.length }) }}</span></template
      >
      <div v-else class="empty">
        <span class="empty-symbol"><Icon name="columns-2" :size="23" /></span>
        <h3>{{ t("empty") }}</h3>
        <p>{{ t("emptyDetail") }}</p>
        <button class="btn" :disabled="loading" @click="sample">{{ t("sample") }}</button>
      </div>
    </section>
    <details class="syntax-help">
      <summary>{{ t("syntaxTitle") }}</summary>
      <p>{{ t("syntaxScope") }}</p>
      <p>{{ t("syntaxLimit") }}</p>
      <p>{{ t("privacyDetail") }}</p>
      <p v-if="anyRevealed">{{ t("valuePreview", { n: 240 }) }}</p>
    </details>
    <footer class="page-footer">
      <span>{{ t("local") }}</span><span class="ok" role="status">{{ notice }}</span>
    </footer>
  </div>
</template>

<style scoped>
.env-diff {
  gap: 9px;
  overflow: auto;
  min-height: 0;
}
.env-diff .btn {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  gap: 5px;
  font-size: 11px;
  min-height: 27px;
}
.toolbar {
  flex-shrink: 0;
  display: flex;
  align-items: center;
  gap: 8px;
  flex-wrap: wrap;
}
.privacy-label {
  display: flex;
  align-items: center;
  gap: 6px;
  color: var(--muted);
  font-size: 10px;
}
.privacy-label > .wb-icon {
  color: var(--ok);
}
.mask-all {
  color: var(--accent);
  font-size: 10px !important;
}
.sources {
  display: grid;
  grid-template-columns: 1fr 1fr;
  gap: 10px;
  flex-shrink: 0;
}
.source {
  overflow: hidden;
  min-width: 0;
}
.source.revealed {
  border-color: color-mix(in srgb, var(--accent) 40%, var(--line));
}
.source .pane-head {
  gap: 8px;
  min-height: 34px;
  padding: 5px 10px;
}
.source .pane-head strong {
  font-size: 11px;
  white-space: nowrap;
  color: var(--text);
}
.file-name {
  font: 10px var(--mono);
  color: var(--muted);
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
  max-width: 38%;
}
.source-summary {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  flex-wrap: wrap;
  padding: 8px 10px;
  font-size: 10px;
  min-height: 42px;
}
.source-count {
  font-size: 10px;
  color: var(--muted);
  font-variant-numeric: tabular-nums;
  white-space: nowrap;
}
.source-actions {
  display: flex;
  align-items: center;
  gap: 10px;
  flex-shrink: 0;
  margin-left: auto;
}
.source-action {
  display: flex;
  align-items: center;
  gap: 4px;
  border: 0;
  background: none;
  padding: 2px 0;
  color: var(--muted);
  font-size: 10px;
  white-space: nowrap;
}
.source-action:hover,
.source-action[aria-pressed="true"] {
  color: var(--accent);
}
.key-preview {
  display: flex;
  align-items: flex-start;
  align-content: flex-start;
  gap: 5px;
  flex-wrap: wrap;
  padding: 0 10px 10px;
  min-height: 50px;
  max-height: 80px;
  overflow: auto;
}
.key-preview > span {
  font: 9px/1.5 var(--mono);
  color: var(--muted);
  background: var(--soft);
  border: 1px solid var(--line);
  padding: 1px 5px;
  border-radius: 3px;
  max-width: 100%;
  overflow-wrap: anywhere;
}
.key-preview > small {
  font: 9px var(--mono);
  color: var(--muted);
  padding: 3px;
}
.key-preview > p {
  font-size: 11px;
  line-height: 1.7;
  color: var(--muted);
  margin: 3px 0 0;
  max-width: 350px;
}
.source textarea {
  padding: 10px;
  border: 0;
  border-top: 1px solid var(--line);
  min-height: 160px;
  height: 190px;
  max-height: 300px;
  resize: vertical;
  background: var(--panel);
  color: var(--text);
  font: 11px/1.65 var(--mono);
  white-space: pre;
  outline-offset: -2px;
}
.source-revealed-note {
  display: flex;
  gap: 5px;
  align-items: center;
  padding: 6px 10px;
  color: var(--accent);
  background: var(--accent-soft);
  font-size: 9px;
  line-height: 1.6;
}
.source-error {
  margin: 0;
  padding: 7px 10px;
  color: var(--danger);
  background: var(--soft);
  font-size: 11px;
  line-height: 1.6;
}
.compare-row {
  display: flex;
  align-items: flex-start;
  gap: 10px;
  min-height: 28px;
  flex-shrink: 0;
}
.scope-note {
  display: flex;
  align-items: center;
  gap: 6px;
  color: var(--muted);
  font-size: 10px;
}
.compare-row > .muted {
  font-size: 11px;
}
.notice {
  margin: 0;
  padding: 7px 11px;
  border-radius: 6px;
  background: var(--soft);
  font-size: 11px;
  flex-shrink: 0;
}
.notice.stale {
  background: var(--accent-soft);
  color: var(--accent);
}
.diagnostics {
  flex: 1;
  min-width: 0;
  border: 1px solid var(--line);
  border-radius: 7px;
  background: var(--panel);
  font-size: 11px;
  flex-shrink: 0;
  overflow: hidden;
}
.diagnostics > summary {
  min-height: 27px;
  padding-block: 4px;
  display: flex;
  align-items: center;
  gap: 7px;
  cursor: pointer;
  padding: 4px 10px;
  color: var(--muted);
  list-style: none;
}
.diagnostics > summary::-webkit-details-marker {
  display: none;
}
.diagnostics > summary > .wb-icon {
  color: var(--accent);
}
.diagnostics > summary > span {
  font: 9px var(--mono);
  color: var(--accent);
}
.diagnostics > summary > small {
  margin-left: auto;
  font-size: 9px;
  color: var(--muted);
}
.diagnostic-list {
  padding: 3px 10px 9px;
  border-top: 1px solid var(--line);
  max-height: 155px;
  overflow: auto;
}
.diagnostic {
  display: flex;
  align-items: baseline;
  gap: 8px;
  flex-wrap: wrap;
  font-size: 10px;
  padding: 5px 0;
  line-height: 1.6;
  border-bottom: 1px solid color-mix(in srgb, var(--line) 60%, transparent);
  color: var(--danger);
}
.diagnostic-location {
  font-size: 9px;
  color: var(--muted);
  flex-shrink: 0;
}
.diagnostic code {
  font-size: 10px;
  overflow-wrap: anywhere;
  max-width: 180px;
  color: var(--text);
}
.partial-warning {
  font-size: 10px;
  line-height: 1.7;
  color: var(--muted);
  margin: 5px 0 8px;
}
.diagnostic.warning {
  color: var(--muted);
}
.diagnostic-list > .btn {
  margin-top: 7px;
}
.results {
  flex: 1;
  min-height: 250px;
  overflow: hidden;
  isolation: isolate;
  display: flex;
  flex-direction: column;
}
.results.stale {
  opacity: 0.7;
}
.stats {
  display: grid;
  grid-template-columns: repeat(6, minmax(0, 1fr));
  gap: 3px;
  padding: 6px 7px;
  border-bottom: 1px solid var(--line);
  flex-shrink: 0;
}
.stats > button {
  display: flex;
  align-items: baseline;
  justify-content: space-between;
  gap: 6px;
  border: 1px solid transparent;
  background: transparent;
  text-align: left;
  padding: 5px 8px;
  border-radius: 5px;
  min-width: 0;
}
.stats > button:hover {
  background: var(--soft);
}
.stats > button[aria-pressed="true"] {
  background: var(--accent-soft);
  border-color: color-mix(in srgb, var(--accent) 20%, transparent);
}
.stats span {
  font-size: 10px;
  white-space: nowrap;
}
.stats strong {
  font-size: 20px;
  font-weight: 600;
  line-height: 1.3;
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
.duplicate,
.invalid {
  color: var(--danger);
}
.filters {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 7px;
  padding: 8px 10px;
  border-bottom: 1px solid var(--line);
  flex-shrink: 0;
}
.filters > select {
  font-size: 11px;
  padding: 4px 6px;
  max-width: 140px;
}
.search {
  display: flex;
  align-items: center;
  gap: 6px;
  border: 1px solid var(--line);
  border-radius: 6px;
  padding: 0 7px;
  min-width: 130px;
  flex: 1;
  max-width: 330px;
  color: var(--muted);
  background: var(--panel);
}
.search:focus-within {
  border-color: var(--accent);
  box-shadow: 0 0 0 2px var(--accent-soft);
}
.search input {
  font-size: 11px;
  flex: 1;
  min-width: 0;
  width: 0;
  border: 0;
  background: transparent;
  padding: 5px 0;
  outline: 0;
  color: var(--text);
  box-shadow: none;
}
.table-scroll {
  flex: 1 1 0;
  min-height: 0;
  overflow: auto;
  overscroll-behavior: contain;
  scroll-padding-block-start: 32px;
  scrollbar-width: thin;
}
.table-scroll:focus-visible {
  outline: 2px solid var(--accent);
  outline-offset: -2px;
}
.table-scroll > table {
  width: 100%;
  min-width: 640px;
  table-layout: fixed;
  border-collapse: separate;
  border-spacing: 0;
  font: 11px/1.6 var(--mono);
}
thead th {
  position: sticky;
  top: 0;
  z-index: 2;
  background: var(--soft);
  color: var(--muted);
  padding: 7px 9px;
  text-align: left;
  font:
    10px/1.5 -apple-system,
    BlinkMacSystemFont,
    "Segoe UI",
    sans-serif;
  border-bottom: 1px solid var(--line);
  white-space: nowrap;
}
thead th > span {
  vertical-align: middle;
}
thead th > button {
  display: inline-grid;
  vertical-align: middle;
  place-items: center;
  border: 0;
  background: none;
  color: var(--muted);
  padding: 2px;
  margin-left: 5px;
  border-radius: 3px;
}
thead th > button[aria-pressed="true"] {
  color: var(--accent);
}
tbody td,
tbody th {
  padding: 9px;
  border-bottom: 1px solid var(--line);
  vertical-align: top;
  text-align: left;
  overflow-wrap: anywhere;
  border-right: 1px solid color-mix(in srgb, var(--line) 55%, transparent);
}
tbody tr:hover {
  background: var(--soft);
}
.status {
  font:
    9px/1.5 -apple-system,
    BlinkMacSystemFont,
    "Segoe UI",
    sans-serif;
  white-space: nowrap;
}
.variable-name {
  font-size: 11px;
  font-weight: 500;
  white-space: pre-wrap;
  color: var(--text);
}
.line-numbers {
  font-size: 9px;
  color: var(--muted);
  font-variant-numeric: tabular-nums;
}
.value {
  font: 10px/1.7 var(--mono);
  white-space: pre-wrap;
  color: var(--text);
}
.value.masked {
  letter-spacing: 1px;
  user-select: none;
  color: var(--muted);
}
.value.absent {
  font-size: 10px;
  color: var(--muted);
}
.result-footer {
  position: relative;
  z-index: 3;
  flex: 0 0 auto;
  min-height: 40px;
  background: var(--panel);
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
  flex-wrap: wrap;
  padding: 7px 10px;
  border-top: 1px solid var(--line);
  flex-shrink: 0;
  font-size: 10px;
  color: var(--muted);
}
.record-range {
  min-width: 0;
  flex-wrap: wrap;
  display: flex;
  align-items: center;
  gap: 10px;
  font-variant-numeric: tabular-nums;
}
.record-range > button {
  border: 0;
  background: none;
  padding: 0;
  color: var(--accent);
  font-size: 9px;
}
.pagination {
  display: flex;
  align-items: center;
  gap: 8px;
}
.pagination .btn {
  width: 25px;
  min-height: 25px;
  padding: 4px;
}
.pagination > span {
  font-size: 10px;
  min-width: 70px;
  text-align: center;
}
.report-meta {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  color: var(--muted);
  font-size: 9px;
  margin-left: auto;
  white-space: nowrap;
}
.report-meta > .wb-icon {
  color: var(--ok);
}
.sr-only {
  position: absolute;
  width: 1px;
  height: 1px;
  overflow: hidden;
  clip-path: inset(50%);
  white-space: nowrap;
}
.empty {
  display: flex;
  flex: 1;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: 10px;
  padding: 24px;
  min-height: 220px;
  text-align: center;
}
.empty-symbol {
  display: grid;
  place-items: center;
  width: 42px;
  height: 42px;
  border-radius: 11px;
  background: var(--accent-soft);
  color: var(--accent);
}
.empty h3 {
  font-size: 14px;
  font-weight: 600;
  margin: 0;
}
.empty p {
  font-size: 11px;
  line-height: 1.8;
  color: var(--muted);
  margin: 0;
  max-width: 420px;
}
.empty-result {
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: 10px;
  min-height: 145px;
  height: 100%;
  padding: 20px;
  text-align: center;
  color: var(--muted);
}
.empty-result strong {
  font-size: 12px;
  font-weight: 500;
  color: var(--text);
}
.empty-result p {
  margin: 0;
  font-size: 11px;
  line-height: 1.7;
}
.syntax-help {
  font-size: 10px;
  color: var(--muted);
  flex-shrink: 0;
}
.syntax-help > summary {
  cursor: pointer;
  font-size: 10px;
  padding: 0 2px;
}
.syntax-help > p {
  font-size: 10px;
  line-height: 1.8;
  margin: 6px 2px 0;
  max-width: 920px;
}
.page-footer {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
  font-size: 9px;
  color: var(--muted);
  flex-shrink: 0;
  padding: 0 2px;
}
.compact .source-summary {
  min-height: 36px;
  padding-block: 6px;
}
@media (max-width: 1000px) {
  .stats > button {
    padding: 3px 6px;
    flex-direction: column;
    gap: 1px;
  }
  .stats strong {
    font-size: 19px;
  }
  .filters > .spacer {
    display: none;
  }
  .filters .copy-report {
    font-size: 0;
    width: 29px;
    padding: 4px;
  }
  .file-name {
    max-width: 30%;
    font-size: 9px;
  }
  .source .pane-head {
    gap: 6px;
  }
  .source-actions {
    gap: 8px;
  }
  .source-action {
    font-size: 9px;
  }
  .privacy-label {
    font-size: 9px;
  }
  .diagnostics > summary > small {
    display: none;
  }
  .source-summary {
    gap: 5px;
  }
  .source-count {
    font-size: 9px;
  }
}
@media (max-width: 700px) {
  .toolbar {
    gap: 6px;
  }
  .privacy-label {
    width: 100%;
    font-size: 9px;
  }
  .source .pane-head {
    flex-wrap: wrap;
    gap: 5px;
  }
  .source .pane-head .spacer {
    display: none;
  }
  .source .pane-head strong {
    font-size: 10px;
  }
  .source .pane-head > .btn {
    margin-left: auto;
    font-size: 10px;
    padding-inline: 6px;
  }
  .file-name {
    max-width: 100%;
    order: 2;
    flex-basis: 100%;
  }
  .source-summary {
    align-items: flex-start;
    min-height: 57px;
    gap: 5px;
  }
  .source-actions {
    width: 100%;
    justify-content: space-between;
    margin-left: 0;
  }
  .key-preview {
    min-height: 35px;
    max-height: 65px;
  }
  .source-revealed-note {
    font-size: 8px;
  }
  .filters .search {
    max-width: none;
    min-width: 120px;
  }
  .filters > .btn:not(.copy-report) {
    font-size: 10px;
  }
  .stats span {
    font-size: 9px;
  }
  .stats > button {
    padding-inline: 4px;
  }
  .result-footer {
    font-size: 9px;
  }
  .pagination > span {
    font-size: 9px;
  }
  .result-footer {
    padding-inline: 8px;
  }
  .report-meta > span {
    display: none;
  }
  .report-meta {
    margin-left: auto;
  }
  .result-footer {
    gap: 8px;
  }
  .compact .source-summary {
    min-height: 53px;
  }
  .page-footer {
    flex-wrap: wrap;
  }
}
@media (max-width: 500px) {
  .sources {
    grid-template-columns: 1fr;
  }
  .source-summary {
    min-height: 38px;
    align-items: center;
  }
  .source-actions {
    width: auto;
    margin-left: auto;
  }
  .source .pane-head {
    flex-wrap: nowrap;
  }
  .source .pane-head .spacer {
    display: block;
  }
  .file-name {
    order: 0;
    flex-basis: auto;
    max-width: 32%;
  }
  .stats {
    grid-template-columns: repeat(3, minmax(0, 1fr));
  }
  .stats > button {
    flex-direction: row;
    align-items: baseline;
    padding: 3px 6px;
  }
  .filters > .search {
    order: 3;
    flex-basis: 100%;
  }
  .filters > .btn:not(.copy-report) {
    margin-left: auto;
  }
  .results {
    min-height: 290px;
    flex-shrink: 0;
  }
  .scope-note {
    font-size: 9px;
  }
  .privacy-label {
    line-height: 1.6;
  }
  .source textarea {
    height: 170px;
  }
  .source-revealed-note {
    font-size: 9px;
  }
  .source-summary .source-count {
    font-size: 9px;
  }
  .compact .source-summary {
    min-height: 35px;
  }
}
@media (prefers-reduced-motion: reduce) {
  .env-diff * {
    transition: none !important;
    animation: none !important;
    scroll-behavior: auto !important;
  }
}
</style>
