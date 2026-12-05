<script setup lang="ts">
// Fallback engine (Windows, macOS < 14): the WebView runs an ONNX model, one image at a time.
// Same look as FileBatch: drop zone, list, options on the right, Start / Cancel.
import { computed, onUnmounted, reactive, ref } from "vue";
import { isInApp, settings } from "../../../stores/settings";
import ModelPicker from "../../toolkit/ModelPicker.vue";
import { useToolI18n } from "../../toolkit/i18n";
import { baseName, expandPaths, formatBytes, onFilesDropped, pickFiles, reveal, thumbnail } from "../../toolkit/files";
import messages from "./messages";
import { getSession, removeBackground, saveResult, type BgOptions } from "./onnx";

const props = defineProps<{ toolId: string; exts: string[]; options: BgOptions }>();
const { t, locale } = useToolI18n(messages);

interface Item {
  path: string;
  name: string;
  size: number;
  thumb: string;
  status: "idle" | "queued" | "running" | "done" | "failed" | "cancelled";
  progress: number;
  out: string;
  note: string;
  error: string;
}

const inApp = isInApp();
const isMac = navigator.userAgent.includes("Mac");
const dropId = "drop-onnx-bg";
const items = ref<Item[]>([]);
const model = ref("");
const readyId = ref("");
const running = ref(false);
const loading = ref(false);
let stopRequested = false;

const modelReady = computed(() => !!model.value && readyId.value === model.value);
const startable = computed(() => inApp && modelReady.value && !running.value && items.value.length > 0);
const finished = computed(() => items.value.filter((x) => ["done", "failed", "cancelled"].includes(x.status)).length);
const outFolder = computed(() => (settings.outputMode === "folder" && settings.outputFolder ? settings.outputFolder : ""));
const outLabel = computed(() => (outFolder.value ? `${t("settingsFolder")} (${baseName(outFolder.value)})` : t("beside")));

async function addPaths(paths: string[]) {
  const infos = await expandPaths(paths, props.exts, { recursive: true });
  const have = new Set(items.value.map((x) => x.path));
  for (const f of infos) {
    if (have.has(f.path)) continue;
    const it = reactive<Item>({ path: f.path, name: f.name, size: f.size, thumb: "", status: "idle", progress: 0, out: "", note: "", error: "" });
    items.value.push(it);
    void thumbnail(f.path, 80).then((d) => (it.thumb = d));
  }
}
async function choose() {
  const paths = await pickFiles({ exts: props.exts, multiple: true });
  if (paths.length) await addPaths(paths);
}
function removeAt(i: number) {
  items.value.splice(i, 1);
}
function clearAll() {
  if (!running.value) items.value = [];
}

async function runOne(it: Item) {
  it.status = "running";
  it.progress = 0.02;
  it.error = "";
  try {
    const r = await removeBackground(model.value, it.path, props.options, (p) => (it.progress = p));
    if (stopRequested) {
      it.status = "cancelled";
      return;
    }
    it.out = await saveResult(it.path, r.bytes, props.options.format, outFolder.value);
    it.note = `${r.width}×${r.height}`;
    it.status = "done";
    it.progress = 1;
  } catch (e) {
    it.status = "failed";
    it.error = String((e as Error)?.message ?? e);
  }
}

async function start() {
  if (!startable.value) return;
  stopRequested = false;
  running.value = true;
  for (const x of items.value) {
    x.status = "queued";
    x.progress = 0;
    x.out = x.note = x.error = "";
  }
  loading.value = true;
  try {
    // Load the model once, before the first image, so the first row does not look stuck.
    await getSession(model.value);
  } catch (e) {
    for (const x of items.value) {
      x.status = "failed";
      x.error = String((e as Error)?.message ?? e);
    }
    loading.value = false;
    running.value = false;
    return;
  }
  loading.value = false;
  for (const it of items.value) {
    if (stopRequested) {
      if (it.status === "queued") it.status = "cancelled";
      continue;
    }
    await runOne(it);
  }
  running.value = false;
}
function cancel() {
  stopRequested = true;
}
async function retry(it: Item) {
  if (running.value) return;
  stopRequested = false;
  running.value = true;
  await runOne(it);
  running.value = false;
}

const stopDrop = onFilesDropped((p) => {
  if (p.target && p.target !== dropId && !p.target.startsWith("list-" + dropId)) return;
  void addPaths(p.paths);
});
onUnmounted(() => {
  stopDrop();
  stopRequested = true;
});
</script>

<template>
  <div class="oq">
    <div class="oq-main">
      <div :id="dropId" class="oq-drop" :class="{ compact: items.length > 0 }" data-file-drop-target role="button" tabindex="0" @click="choose" @keydown.enter.prevent="choose" @keydown.space.prevent="choose">
        <span aria-hidden="true">⇪</span>
        <span>{{ t("drop") }}</span>
        <small class="muted">{{ t("accepts") }}</small>
      </div>
      <div class="pane oq-list">
        <div class="pane-head">
          <span>{{ items.length ? t("count", { n: items.length }) : t("empty") }}</span>
          <span class="spacer" />
          <button class="icon-btn" :disabled="running" @click="choose">{{ t("addFiles") }}</button>
          <button class="icon-btn" :disabled="running || !items.length" @click="clearAll">{{ t("clear") }}</button>
        </div>
        <div :id="'list-' + dropId" class="oq-rows" data-file-drop-target>
          <div v-for="(x, i) in items" :key="x.path" class="oq-row" :class="x.status">
            <span class="oq-thumb" :style="x.thumb ? { backgroundImage: `url(${x.thumb})` } : {}" />
            <span class="oq-name" :title="x.path">{{ x.name }}</span>
            <span class="oq-size muted">{{ formatBytes(x.size, locale) }}</span>
            <span class="oq-res">
              <small v-if="x.status === 'done'" class="muted">{{ x.note }}</small>
              <span v-else-if="x.status === 'failed'" class="danger oq-err" :title="x.error">{{ x.error }}</span>
              <span v-else-if="x.status !== 'idle' && x.status !== 'running'" class="muted">{{ t(x.status) }}</span>
            </span>
            <span class="oq-bar" :class="{ hidden: x.status === 'idle' || x.status === 'failed' }"><i :style="{ width: (x.status === 'done' ? 100 : x.progress * 100) + '%' }" /></span>
            <span class="oq-acts">
              <button v-if="x.status === 'done' && x.out" class="icon-btn" :title="isMac ? t('reveal') : t('revealWin')" @click="reveal(x.out)">↗</button>
              <button v-if="(x.status === 'failed' || x.status === 'cancelled') && !running" class="icon-btn" :title="t('retry')" @click="retry(x)">↻</button>
              <button v-if="!running" class="icon-btn" :title="t('remove')" @click="removeAt(i)">×</button>
            </span>
          </div>
        </div>
        <div v-if="items.length" class="pane-head oq-foot">
          <span v-if="loading" class="muted">{{ t("loadingModel") }}</span>
          <span class="spacer" />
          <span v-if="running || finished" class="muted">{{ t("progress", { done: finished, total: items.length }) }}</span>
        </div>
      </div>
    </div>
    <div class="pane oq-side">
      <div class="oq-opts">
        <p class="engine">
          <span class="muted">{{ t("engine") }}</span><br />
          <b>{{ t("engineOnnx", { model: model || "…" }) }}</b>
        </p>
        <slot name="options" />
        <ModelPicker v-model="model" group="remove-bg" :tool-id="toolId" @ready="readyId = $event" />
      </div>
      <div class="oq-bottom">
        <p class="hint">{{ t("output") }}: {{ outLabel }}</p>
        <p v-if="!inApp" class="hint">{{ t("needApp") }}</p>
        <p v-else-if="!modelReady" class="hint">{{ t("needModel") }}</p>
        <button v-if="running" class="btn oq-start" @click="cancel">{{ t("cancel") }}</button>
        <button v-else class="btn primary oq-start" :disabled="!startable" @click="start">{{ t("start") }}</button>
      </div>
    </div>
  </div>
</template>

<style scoped>
.oq {
  flex: 1;
  min-height: 0;
  display: grid;
  grid-template-columns: minmax(0, 1fr) 280px;
  gap: 12px;
}
.oq-main {
  display: flex;
  flex-direction: column;
  gap: 12px;
  min-height: 0;
  min-width: 0;
}
.oq-drop {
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
}
.oq-drop.compact {
  flex-direction: row;
  gap: 10px;
  padding: 10px 16px;
}
.oq-drop:hover,
.oq-drop.file-drop-target-active {
  border-color: var(--accent);
  background: var(--accent-soft);
  color: var(--text);
}
.oq-list {
  flex: 1;
}
.oq-rows {
  flex: 1;
  overflow: auto;
  min-height: 0;
}
.oq-row {
  display: flex;
  align-items: center;
  gap: 10px;
  padding: 6px 10px;
  border-bottom: 1px solid var(--line);
  min-height: 40px;
}
.oq-thumb {
  width: 36px;
  height: 28px;
  flex: none;
  border-radius: 4px;
  background: var(--soft) center / cover no-repeat;
}
.oq-name {
  flex: 1 1 auto;
  min-width: 60px;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.oq-size {
  flex: none;
  font-size: 12px;
  font-variant-numeric: tabular-nums;
}
.oq-res {
  flex: 0 1 auto;
  min-width: 0;
  overflow: hidden;
  white-space: nowrap;
}
.oq-err {
  display: inline-block;
  max-width: 220px;
  overflow: hidden;
  text-overflow: ellipsis;
  font-size: 12px;
}
.oq-bar {
  width: 80px;
  height: 5px;
  flex: none;
  background: var(--soft);
  border-radius: 3px;
  overflow: hidden;
}
.oq-bar.hidden {
  visibility: hidden;
}
.oq-bar i {
  display: block;
  height: 100%;
  background: var(--accent);
  transition: width 0.2s;
}
.oq-row.done .oq-bar i {
  background: var(--ok);
}
.oq-acts {
  flex: none;
  display: flex;
}
.oq-acts .icon-btn {
  padding: 2px 6px;
}
.oq-foot {
  border-top: 1px solid var(--line);
  border-bottom: 0;
}
.oq-side {
  min-height: 0;
}
.oq-opts {
  flex: 1;
  overflow: auto;
  padding: 12px;
  min-height: 0;
}
.engine {
  margin: 0 0 12px;
  font-size: 13px;
}
.oq-bottom {
  padding: 12px;
  border-top: 1px solid var(--line);
}
.oq-start {
  width: 100%;
  margin-top: 8px;
}
</style>
