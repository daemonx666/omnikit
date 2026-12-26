<script setup lang="ts">
// Archetype B (file-batch): drop zone → file list → options panel → Start.
// Usage: see docs/dev/tool-guide.md ("File tools").
import { computed, onUnmounted, reactive, ref, watch } from "vue";
import { useRoute } from "vue-router";
import { entry, persist, records, item } from "../../workbench/store";
import { pendingFiles, resumeId, validResumeFiles } from "./batchResume";
import { isInApp } from "../../stores/settings";
import { settings } from "../../stores/settings";
import { defineMessages, useToolI18n } from "./i18n";
import {
  baseName,
  expandPaths,
  formatBytes,
  onFilesDropped,
  pickFiles,
  pickFolder,
  reveal,
  thumbnail,
  type FileInfo,
} from "./files";
import { cancelJob, forgetJob, retryJob, startJob, type JobResult, type JobStatus, type JobUpdate } from "./jobs";

export interface BatchItem {
  path: string;
  name: string;
  ext: string;
  size: number;
  isDir: boolean;
  thumb: string;
  status: JobStatus | "idle";
  progress: number;
  result?: JobResult;
  error?: string;
}

const props = withDefaults(
  defineProps<{
    toolId: string;
    /** Accepted extensions without dots. Empty = any file. */
    exts?: string[];
    /** "each": one task per file. "combine": all files → one result (merge). */
    mode?: "each" | "combine";
    /** Options object sent to the Go processor as JSON. */
    options?: unknown;
    /** Allow folders as items instead of walking them (archive, duplicates). */
    folders?: boolean;
    /** Walk dropped folders recursively. */
    recursive?: boolean;
    /** Show image thumbnails. */
    thumbs?: boolean;
    /** Show size before → after and total saved (compressors). */
    showSaving?: boolean;
    /** Let the user reorder files (merge tools). */
    reorder?: boolean;
    /** Minimum number of files to start (merge needs 2). */
    minFiles?: number;
    /** Maximum number of files (1 for single-file tools). */
    maxFiles?: number;
    /** False disables Start (the tool's options are invalid). */
    canStart?: boolean;
    startLabel?: string;
    /** Drop zone text; default "Drop files here or click to choose". */
    dropHint?: string;
    /** Hide the output folder selector (tools that ask for a save path themselves). */
    noOutput?: boolean;
  }>(),
  {
    exts: () => [],
    mode: "each",
    options: undefined,
    folders: false,
    recursive: true,
    thumbs: false,
    showSaving: false,
    reorder: false,
    minFiles: 1,
    maxFiles: 0,
    canStart: true,
    startLabel: "",
    dropHint: "",
    noOutput: false,
  },
);

const emit = defineEmits<{
  /** The file list changed (paths in order). */
  (e: "files", items: BatchItem[]): void;
  /** One task finished (done / failed / cancelled). */
  (e: "update", u: JobUpdate, item: BatchItem | undefined): void;
  /** Every task of the run is finished. */
  (e: "finished", items: BatchItem[]): void;
}>();

const { t, locale } = useToolI18n(
  defineMessages({
    "zh-CN": {
      drop: "把文件拖到这里，或点击选择",
      dropFolders: "把文件或文件夹拖到这里，或点击选择",
      addFiles: "添加文件",
      addFolder: "添加文件夹",
      accepts: "支持 {exts}",
      clear: "清空",
      start: "开始处理",
      cancel: "取消",
      retry: "重试",
      remove: "移除",
      reveal: "在访达中显示",
      revealWin: "在资源管理器中显示",
      up: "上移",
      down: "下移",
      queued: "排队中",
      running: "处理中",
      done: "完成",
      failed: "失败",
      cancelled: "已取消",
      count: "{n} 个文件 · {size}",
      progress: "{done} / {total}",
      saved: "共节省 {size}（{pct}%）",
      grew: "总大小增加 {size}",
      output: "输出位置",
      beside: "原文件旁",
      settingsFolder: "设置中的文件夹",
      chooseFolder: "选择文件夹…",
      needApp: "文件处理需要在 OmniKit 桌面应用中运行。浏览器预览只能查看界面。",
      needMore: "至少需要 {n} 个文件",
      tooMany: "最多 {n} 个文件，已忽略多出的文件",
      skipped: "已跳过 {n} 个不支持的文件",
      result: "结果",
      empty: "还没有文件",
      dragHint: "拖动可调整顺序",
      resumeSelect: "选择需要保留的文件",
      resumeSave: "保存所选待处理文件",
      resumeStop: "停止保留记录",
      resumeSaved: "已保存恢复记录，不包含工具参数。",
      resumeRestore: "发现上次保存的文件清单。确认载入后仍需检查参数并手动开始。",
      resumeLoad: "确认载入",
      resumeDismiss: "暂不载入",
      resumePartial: "部分文件不可用或不被当前工具接受，原记录仍保留。",
      resumeCombined: "合并处理必须选择全部文件。",
      resumeError: "恢复记录保存失败：{error}",
    },
    en: {
      drop: "Drop files here or click to choose",
      dropFolders: "Drop files or folders here, or click to choose",
      addFiles: "Add files",
      addFolder: "Add folder",
      accepts: "Accepts {exts}",
      clear: "Clear",
      start: "Start",
      cancel: "Cancel",
      retry: "Retry",
      remove: "Remove",
      reveal: "Show in Finder",
      revealWin: "Show in Explorer",
      up: "Move up",
      down: "Move down",
      queued: "Queued",
      running: "Working",
      done: "Done",
      failed: "Failed",
      cancelled: "Cancelled",
      count: "{n} files · {size}",
      progress: "{done} / {total}",
      saved: "Saved {size} ({pct}%)",
      grew: "Total size grew by {size}",
      output: "Output",
      beside: "Next to the original",
      settingsFolder: "Folder from Settings",
      chooseFolder: "Choose folder…",
      needApp: "File processing runs in the OmniKit desktop app. The browser preview only shows the layout.",
      needMore: "Needs at least {n} files",
      tooMany: "Up to {n} files; extra files were ignored",
      skipped: "Skipped {n} unsupported files",
      result: "Result",
      empty: "No files yet",
      dragHint: "Drag to reorder",
      resumeSelect: "Select files to keep",
      resumeSave: "Save selected pending files",
      resumeStop: "Stop keeping record",
      resumeSaved: "Resume record saved without tool options.",
      resumeRestore: "A saved file list is available. Confirm to load it, review options and start manually.",
      resumeLoad: "Confirm load",
      resumeDismiss: "Not now",
      resumePartial: "Some files are unavailable or unsupported; the original record remains.",
      resumeCombined: "Select every file for a combined job.",
      resumeError: "Could not save resume record: {error}",
    },
  }),
);

const inApp = isInApp();
const isMac = navigator.userAgent.includes("Mac");
const dropId = `drop-${props.toolId.replace(/\W/g, "-")}`;
const items = ref<BatchItem[]>([]);
const notice = ref("");
const batchId = ref("");
const running = ref(false);
let unlisten: (() => void) | null = null;
// Output folder for this run: "" = Settings policy.
const outChoice = ref<"settings" | "custom">("settings");
const customFolder = ref("");
const route = useRoute();
const resumeSelection = ref<string[]>([]);
const trackedPaths = ref<string[]>([]);
const tracking = ref(false);
const resumeDismissed = ref(false);
let resumeWrites: Promise<void> = Promise.resolve();
const recordID = computed(() => resumeId(props.toolId));
const restoreRecord = computed(() => {
  void records.value;
  const id = route.query.resume;
  if (typeof id !== "string" || id !== recordID.value) return undefined;
  const e = item(id);
  return e && e.kind === "resume" && !e.archived && e.data.toolId === props.toolId && validResumeFiles(e.data.files) ? e : undefined;
});
const selectedPending = computed(() => pendingFiles(items.value, new Set(resumeSelection.value)));
function resumeError(e: unknown) { setNotice(t("resumeError", { error: String((e as Error)?.message ?? e) })); }
function scheduleResume(status: string, archive = false) {
  if (!tracking.value) return;
  const selected = new Set(trackedPaths.value);
  const files = pendingFiles(items.value, selected);
  const done = archive || files.length === 0;
  const effectiveStatus = !done && status !== "interrupted" && items.value.some(x => selected.has(x.path) && x.status === "failed") ? "failed" : status;
  resumeWrites = resumeWrites.then(async () => {
    const old = item(recordID.value);
    if (!old || old.kind !== "resume" || old.data.toolId !== props.toolId) throw new Error("Resume record unavailable");
    await persist({ ...old, body: "", archived: done, data: { toolId: props.toolId, files, status: done ? "done" : effectiveStatus } });
  }).catch(resumeError);
  if (done) tracking.value = false;
}
async function saveResume() {
  if (!inApp || running.value || !selectedPending.value.length) return;
  if (props.mode === "combine" && selectedPending.value.length !== items.value.length) { setNotice(t("resumeCombined")); return; }
  const files = [...selectedPending.value];
  try {
    await resumeWrites;
    const old = item(recordID.value);
    if (old && (old.kind !== "resume" || old.data.toolId !== props.toolId)) throw new Error("Resume record ID conflict");
    await persist(old ? { ...old, body: "", archived: false, done: false, data: { toolId: props.toolId, files, status: "pending" } } : entry("resume", props.toolId, { id: recordID.value, data: { toolId: props.toolId, files, status: "pending" } }));
    trackedPaths.value = files; tracking.value = true; setNotice(t("resumeSaved"));
  } catch (e) { resumeError(e); }
}
async function restoreResume() {
  const saved = restoreRecord.value;
  if (!saved || running.value || items.value.length) return;
  const paths = validResumeFiles(saved.data.files);
  if (!paths) return;
  try {
    await addPaths(paths);
    const loaded = new Set(items.value.map(x => x.path));
    if (paths.length !== loaded.size || paths.some(p => !loaded.has(p))) { setNotice(t("resumePartial")); return; }
    trackedPaths.value = [...paths]; resumeSelection.value = [...paths]; tracking.value = true; resumeDismissed.value = true;
  } catch (e) { resumeError(e); }
}
function stopResume() { scheduleResume("disabled", true); trackedPaths.value = []; resumeSelection.value = []; }


const acceptsText = computed(() => (props.exts.length ? t("accepts", { exts: props.exts.map((e) => e.toUpperCase()).join(" / ") }) : ""));
const totalIn = computed(() => items.value.reduce((s, x) => s + x.size, 0));
const finished = computed(() => items.value.filter((x) => ["done", "failed", "cancelled"].includes(x.status)).length);
const combinedResult = ref<{ status: JobStatus | "idle"; progress: number; result?: JobResult; error?: string }>({ status: "idle", progress: 0 });
const saving = computed(() => {
  const done = items.value.filter((x) => x.status === "done" && x.result);
  if (!done.length) return null;
  const before = done.reduce((s, x) => s + x.size, 0);
  const after = done.reduce((s, x) => s + (x.result?.outSize ?? 0), 0);
  return { diff: before - after, pct: before ? Math.round(((before - after) / before) * 100) : 0 };
});
const startable = computed(
  () => inApp && props.canStart && !running.value && items.value.length >= Math.max(1, props.minFiles),
);
const settingsOutLabel = computed(() =>
  settings.outputMode === "folder" && settings.outputFolder ? `${t("settingsFolder")} (${baseName(settings.outputFolder)})` : t("beside"),
);

function setNotice(msg: string) {
  notice.value = msg;
  if (msg) setTimeout(() => notice.value === msg && (notice.value = ""), 5000);
}

async function addPaths(paths: string[]) {
  const infos = await expandPaths(paths, props.exts, { recursive: props.recursive, keepDirs: props.folders });
  addInfos(infos, paths.length);
}

function addInfos(infos: FileInfo[], requested: number) {
  const have = new Set(items.value.map((x) => x.path));
  let fresh = infos.filter((f) => !have.has(f.path));
  if (props.maxFiles > 0) {
    if (props.maxFiles === 1) {
      items.value = [];
      fresh = fresh.slice(0, 1);
    } else if (items.value.length + fresh.length > props.maxFiles) {
      fresh = fresh.slice(0, Math.max(0, props.maxFiles - items.value.length));
      setNotice(t("tooMany", { n: props.maxFiles }));
    }
  }
  if (!infos.length && requested > 0) setNotice(t("skipped", { n: requested }));
  resetResults();
  for (const f of fresh) {
    const item = reactive<BatchItem>({ path: f.path, name: f.name, ext: f.ext, size: f.size, isDir: f.isDir, thumb: "", status: "idle", progress: 0 });
    items.value.push(item);
    if (props.thumbs && !f.isDir) void thumbnail(f.path, 80).then((d) => (item.thumb = d));
  }
  emit("files", items.value);
}

async function choose() {
  if (!inApp) return browserPick();
  const paths = await pickFiles({ exts: props.exts, multiple: props.maxFiles !== 1 });
  if (paths.length) await addPaths(paths);
}

async function chooseFolderItems() {
  const p = await pickFolder();
  if (p) await addPaths([p]);
}

// Browser-only dev: show picked files in the list so the layout can be checked. Nothing is processed.
function browserPick() {
  const input = document.createElement("input");
  input.type = "file";
  input.multiple = props.maxFiles !== 1;
  if (props.exts.length) input.accept = props.exts.map((e) => "." + e).join(",");
  input.onchange = () => {
    const files = Array.from(input.files ?? []);
    addInfos(
      files.map((f) => ({ path: f.name, name: f.name, ext: f.name.split(".").pop()?.toLowerCase() ?? "", size: f.size, modTime: f.lastModified, isDir: false })),
      files.length,
    );
    if (props.thumbs) files.forEach((f, i) => f.type.startsWith("image/") && (items.value[items.value.length - files.length + i].thumb = URL.createObjectURL(f)));
  };
  input.click();
}

function removeAt(i: number) {
  const path = items.value[i]?.path;
  items.value.splice(i, 1);
  resumeSelection.value = resumeSelection.value.filter(p => p !== path);
  trackedPaths.value = trackedPaths.value.filter(p => p !== path);
  scheduleResume("pending");
  resetResults();
  emit("files", items.value);
}

function move(i: number, d: number) {
  const j = i + d;
  if (j < 0 || j >= items.value.length) return;
  const arr = items.value;
  [arr[i], arr[j]] = [arr[j], arr[i]];
  resetResults();
  emit("files", items.value);
}

// Drag to reorder (HTML5 DnD inside the list; separate from OS file drops).
let dragFrom = -1;
function onDragStart(i: number, e: DragEvent) {
  dragFrom = i;
  e.dataTransfer?.setData("text/plain", String(i));
}
function onDropRow(i: number) {
  if (dragFrom < 0 || dragFrom === i) return;
  const [x] = items.value.splice(dragFrom, 1);
  items.value.splice(i, 0, x);
  dragFrom = -1;
  resetResults();
  emit("files", items.value);
}

function resetResults() {
  if (running.value) return;
  for (const x of items.value) {
    x.status = "idle";
    x.progress = 0;
    x.result = undefined;
    x.error = undefined;
  }
  combinedResult.value = { status: "idle", progress: 0 };
  if (batchId.value) void forgetJob(batchId.value);
  batchId.value = "";
}

function clearAll() {
  if (running.value) return;
  resetResults();
  items.value = [];
  scheduleResume("cleared", true);
  trackedPaths.value = []; resumeSelection.value = [];
  emit("files", items.value);
}

async function chooseOutputFolder() {
  const p = await pickFolder();
  if (p) {
    customFolder.value = p;
    outChoice.value = "custom";
  }
}

function onUpdate(u: JobUpdate) {
  if (props.mode === "combine") {
    combinedResult.value = { status: u.status, progress: u.progress, result: u.result, error: u.error };
    for (const x of items.value) {
      x.status = u.status;
      x.progress = u.progress;
    }
  } else {
    const x = items.value[u.index];
    if (x) {
      x.status = u.status;
      x.progress = u.progress;
      x.result = u.result;
      x.error = u.error;
    }
  }
  if (["done", "failed", "cancelled"].includes(u.status)) {
    scheduleResume(u.status === "done" ? "pending" : u.status);
    if (u.status === "done") trackedPaths.value = trackedPaths.value.filter(path => items.value.some(x => x.path === path && x.status !== "done"));
    emit("update", u, items.value[u.index]);
    const all = props.mode === "combine" ? 1 : items.value.length;
    const doneCount = props.mode === "combine" ? 1 : finished.value;
    if (doneCount >= all) {
      running.value = false;
      emit("finished", items.value);
    }
  }
}

async function start() {
  if (!startable.value) return;
  resetResults();
  running.value = true;
  scheduleResume("running");
  unlisten?.();
  try {
    const r = await startJob(
      {
        toolId: props.toolId,
        files: items.value.map((x) => x.path),
        options: props.options ?? null,
        outputFolder: !props.noOutput && outChoice.value === "custom" ? customFolder.value : "",
      },
      onUpdate,
    );
    batchId.value = r.batchId;
    unlisten = r.unlisten;
  } catch (e) {
    running.value = false;
    scheduleResume("failed");
    setNotice(String((e as Error)?.message ?? e));
  }
}

function cancel() {
  if (batchId.value) void cancelJob(batchId.value);
}

async function retry(i: number) {
  if (!batchId.value) return;
  running.value = true;
  scheduleResume("running");
  try { await retryJob(batchId.value, i); }
  catch (e) { running.value = false; scheduleResume("failed"); setNotice(String((e as Error)?.message ?? e)); }
}

// Options changed after a run: old results no longer match.
watch(
  () => JSON.stringify(props.options ?? null),
  () => {
    if (!running.value && items.value.some((x) => x.status !== "idle")) resetResults();
  },
);

const stopDrop = onFilesDropped((p) => {
  // Accept drops on our zone, or anywhere on the page when no other zone claimed them.
  if (p.target && p.target !== dropId && !p.target.startsWith("list-" + dropId)) return;
  void addPaths(p.paths);
});
onUnmounted(() => {
  stopDrop();
  if (running.value) scheduleResume("interrupted");
  unlisten?.();
  if (running.value && batchId.value) void cancelJob(batchId.value);
  else if (batchId.value) void forgetJob(batchId.value);
});

function statusText(x: BatchItem) {
  return x.status === "idle" ? "" : t(x.status);
}
function sizeChange(x: BatchItem) {
  if (!x.result || !x.size) return "";
  const pct = Math.round(((x.size - x.result.outSize) / x.size) * 100);
  return pct >= 0 ? `−${pct}%` : `+${-pct}%`;
}

defineExpose({ items, addPaths, clearAll, start, running });
</script>

<template>
  <div class="fb">
    <div class="fb-main">
      <div v-if="restoreRecord && !resumeDismissed" class="pane" style="padding: 10px">
        <p>{{ t("resumeRestore") }}</p>
        <button class="btn" :disabled="running || items.length > 0" @click="restoreResume">{{ t("resumeLoad") }}</button>
        <button class="btn" @click="resumeDismissed = true">{{ t("resumeDismiss") }}</button>
      </div>
      <div
        :id="dropId"
        class="fb-drop"
        :class="{ compact: items.length > 0 }"
        data-file-drop-target
        role="button"
        tabindex="0"
        @click="choose"
        @keydown.enter.prevent="choose"
        @keydown.space.prevent="choose"
      >
        <span class="fb-drop-icon" aria-hidden="true">⇪</span>
        <span>{{ dropHint || (folders ? t("dropFolders") : t("drop")) }}</span>
        <small v-if="acceptsText" class="muted">{{ acceptsText }}</small>
      </div>

      <div class="pane fb-list">
        <div class="pane-head">
          <span>{{ items.length ? t("count", { n: items.length, size: formatBytes(totalIn, locale) }) : t("empty") }}</span>
          <span v-if="reorder && items.length > 1" class="muted">· {{ t("dragHint") }}</span>
          <span class="spacer" />
          <button v-if="folders && inApp" class="icon-btn" :disabled="running" @click="chooseFolderItems">{{ t("addFolder") }}</button>
          <button class="icon-btn" :disabled="running" @click="choose">{{ t("addFiles") }}</button>
          <button class="icon-btn" :disabled="running || !items.length" @click="clearAll">{{ t("clear") }}</button>
        </div>
        <div :id="'list-' + dropId" class="fb-rows" data-file-drop-target>
          <template v-for="(x, i) in items" :key="x.path">
          <div
            class="fb-row"
            :class="x.status"
            :draggable="reorder && !running"
            @dragstart="onDragStart(i, $event)"
            @dragover.prevent
            @drop.prevent="onDropRow(i)"
          >
            <input v-if="inApp" v-model="resumeSelection" type="checkbox" :value="x.path" :disabled="running || x.status === 'done'" :aria-label="t('resumeSelect') + ': ' + x.name" />
            <span v-if="reorder" class="fb-idx muted">{{ i + 1 }}</span>
            <span v-if="thumbs" class="fb-thumb" :style="x.thumb ? { backgroundImage: `url(${x.thumb})` } : {}" />
            <span v-else class="fb-ext">{{ x.isDir ? "📁" : (x.ext || "?").slice(0, 4).toUpperCase() }}</span>
            <span class="fb-name" :title="x.path">{{ x.name }}</span>
            <span class="fb-size muted">{{ x.isDir ? "" : formatBytes(x.size, locale) }}</span>
            <span class="fb-res">
              <template v-if="mode === 'each' && x.status === 'done' && x.result">
                <template v-if="showSaving">
                  → <b :class="x.result.outSize <= x.size ? 'ok' : 'danger'">{{ formatBytes(x.result.outSize, locale) }}</b>
                  <small class="muted">{{ sizeChange(x) }}</small>
                </template>
                <small v-if="x.result.note" class="muted">{{ x.result.note }}</small>
              </template>
              <span v-else-if="x.status === 'failed'" class="danger fb-err" :title="x.error">{{ x.error }}</span>
              <span v-else-if="x.status !== 'idle' && x.status !== 'running'" class="muted">{{ statusText(x) }}</span>
            </span>
            <span class="fb-bar" :class="{ hidden: x.status === 'idle' || x.status === 'failed' }"><i :style="{ width: (x.status === 'done' ? 100 : x.progress * 100) + '%' }" /></span>
            <span class="fb-acts">
              <button v-if="mode === 'each' && x.status === 'done' && x.result?.outputs?.length" class="icon-btn" :title="isMac ? t('reveal') : t('revealWin')" @click="reveal(x.result.outputs[0])">↗</button>
              <button v-if="mode === 'each' && (x.status === 'failed' || x.status === 'cancelled') && batchId" class="icon-btn" :title="t('retry')" @click="retry(i)">↻</button>
              <template v-if="reorder && !running">
                <button class="icon-btn" :title="t('up')" :disabled="i === 0" @click="move(i, -1)">↑</button>
                <button class="icon-btn" :title="t('down')" :disabled="i === items.length - 1" @click="move(i, 1)">↓</button>
              </template>
              <button v-if="!running" class="icon-btn" :title="t('remove')" @click="removeAt(i)">×</button>
            </span>
          </div>
          <div v-if="$slots.row" class="fb-row-extra"><slot name="row" :item="x" :index="i" /></div>
          </template>
          <slot name="list-extra" :items="items" />
        </div>
        <div v-if="items.length" class="pane-head fb-foot">
          <template v-if="mode === 'combine'">
            <template v-if="combinedResult.status === 'done' && combinedResult.result">
              <span class="ok">✓ {{ t("done") }}</span>
              <span class="fb-name" :title="combinedResult.result.outputs?.[0]">{{ baseName(combinedResult.result.outputs?.[0] ?? "") }}</span>
              <span class="muted">{{ formatBytes(combinedResult.result.outSize, locale) }}</span>
              <small v-if="combinedResult.result.note" class="muted">{{ combinedResult.result.note }}</small>
              <button v-if="combinedResult.result.outputs?.length" class="icon-btn" @click="reveal(combinedResult.result.outputs[0])">{{ isMac ? t("reveal") : t("revealWin") }}</button>
            </template>
            <span v-else-if="combinedResult.status === 'failed'" class="danger fb-err" :title="combinedResult.error">{{ combinedResult.error }}</span>
            <span v-else-if="combinedResult.status !== 'idle'" class="muted">{{ t(combinedResult.status) }}</span>
          </template>
          <template v-else>
            <span v-if="showSaving && saving" :class="saving.diff >= 0 ? 'ok' : 'danger'">
              {{ saving.diff >= 0 ? t("saved", { size: formatBytes(saving.diff, locale), pct: saving.pct }) : t("grew", { size: formatBytes(-saving.diff, locale) }) }}
            </span>
          </template>
          <span class="spacer" />
          <span v-if="running || finished" class="muted">{{ t("progress", { done: mode === "combine" ? (running ? 0 : 1) : finished, total: mode === "combine" ? 1 : items.length }) }}</span>
        </div>
      </div>
    </div>

    <div class="pane fb-side">
      <div class="fb-opts">
        <slot name="options" />
      </div>
      <div class="fb-bottom">
        <div v-if="inApp" class="field">
          <button class="btn" :disabled="running || !selectedPending.length" @click="saveResume">{{ t("resumeSave") }}</button>
          <button v-if="tracking" class="btn" :disabled="running" @click="stopResume">{{ t("resumeStop") }}</button>
        </div>
        <div v-if="!noOutput" class="field">
          <label>{{ t("output") }}</label>
          <select
            :value="outChoice"
            :disabled="running"
            @change="($event.target as HTMLSelectElement).value === 'pick' ? chooseOutputFolder() : (outChoice = 'settings')"
          >
            <option value="settings">{{ settingsOutLabel }}</option>
            <option v-if="customFolder" value="custom">{{ baseName(customFolder) }}</option>
            <option value="pick">{{ t("chooseFolder") }}</option>
          </select>
        </div>
        <p v-if="!inApp" class="hint">{{ t("needApp") }}</p>
        <p v-else-if="items.length && items.length < minFiles" class="hint">{{ t("needMore", { n: minFiles }) }}</p>
        <p v-if="notice" class="hint danger">{{ notice }}</p>
        <button v-if="running" class="btn fb-start" @click="cancel">{{ t("cancel") }}</button>
        <button v-else class="btn primary fb-start" :disabled="!startable" @click="start">{{ startLabel || t("start") }}</button>
      </div>
    </div>
  </div>
</template>

<style scoped>
.fb {
  flex: 1;
  min-height: 0;
  display: grid;
  grid-template-columns: minmax(0, 1fr) 280px;
  gap: 12px;
}
.fb-main {
  display: flex;
  flex-direction: column;
  gap: 12px;
  min-height: 0;
  min-width: 0;
}
.fb-drop {
  border: 1.5px dashed var(--line);
  border-radius: var(--radius);
  background: var(--panel);
  color: var(--muted);
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: 4px;
  padding: 26px 16px;
  cursor: pointer;
  text-align: center;
  transition: border-color 0.15s, background 0.15s;
}
.fb-drop.compact {
  flex-direction: row;
  gap: 10px;
  padding: 10px 16px;
}
.fb-drop:hover,
.fb-drop.file-drop-target-active {
  border-color: var(--accent);
  background: var(--accent-soft);
  color: var(--text);
}
.fb-drop-icon {
  font-size: 22px;
  line-height: 1;
}
.fb-drop.compact .fb-drop-icon {
  font-size: 15px;
}
.fb-list {
  flex: 1;
}
.fb-rows {
  flex: 1;
  overflow: auto;
  min-height: 0;
}
.fb-row {
  display: flex;
  align-items: center;
  gap: 10px;
  padding: 6px 10px;
  border-bottom: 1px solid var(--line);
  min-height: 40px;
}
/* Row slot: the tool styles its own content (e.g. .fb-detail below). */
.fb-row-extra {
  min-width: 0;
}
.fb-row-extra :deep(.fb-detail) {
  padding: 6px 10px 8px 56px;
  border-bottom: 1px solid var(--line);
}
.fb-row[draggable="true"] {
  cursor: grab;
}
.fb-idx {
  width: 18px;
  text-align: right;
  font-variant-numeric: tabular-nums;
  font-size: 12px;
}
.fb-thumb {
  width: 36px;
  height: 28px;
  flex: none;
  border-radius: 4px;
  background: var(--soft) center / cover no-repeat;
}
.fb-ext {
  width: 36px;
  flex: none;
  font: 600 10px/22px var(--mono);
  text-align: center;
  border-radius: 4px;
  background: var(--soft);
  color: var(--muted);
}
.fb-name {
  flex: 1 1 auto;
  min-width: 60px;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  user-select: text;
}
.fb-size {
  flex: none;
  font-variant-numeric: tabular-nums;
  font-size: 12px;
}
.fb-res {
  flex: 0 1 auto;
  min-width: 0;
  display: flex;
  gap: 6px;
  align-items: baseline;
  font-variant-numeric: tabular-nums;
  white-space: nowrap;
  overflow: hidden;
}
.fb-err {
  overflow: hidden;
  text-overflow: ellipsis;
  max-width: 260px;
  font-size: 12px;
}
.fb-bar {
  width: 80px;
  height: 5px;
  flex: none;
  background: var(--soft);
  border-radius: 3px;
  overflow: hidden;
}
.fb-bar.hidden {
  visibility: hidden;
}
.fb-bar i {
  display: block;
  height: 100%;
  background: var(--accent);
  transition: width 0.2s;
}
.fb-row.done .fb-bar i {
  background: var(--ok);
}
.fb-acts {
  flex: none;
  display: flex;
  gap: 0;
}
.fb-acts .icon-btn {
  padding: 2px 6px;
}
.fb-foot {
  border-top: 1px solid var(--line);
  border-bottom: 0;
  gap: 8px;
}
.fb-side {
  min-height: 0;
}
.fb-opts {
  flex: 1;
  overflow: auto;
  padding: 12px;
  min-height: 0;
}
.fb-bottom {
  padding: 12px;
  border-top: 1px solid var(--line);
}
.fb-bottom .field {
  margin-bottom: 10px;
}
.fb-bottom .hint {
  margin-bottom: 8px;
}
.fb-start {
  width: 100%;
  padding: 6px 10px;
}
</style>
