<script setup lang="ts">
import { computed, onUnmounted, ref } from "vue";
import { Events } from "@wailsio/runtime";
import { isInApp } from "../../../stores/settings";
import { useToolI18n } from "../../toolkit/i18n";
import { usePersisted } from "../../toolkit/persisted";
import { baseName, formatBytes, onFilesDropped, pickFolder, reveal, statFile } from "../../toolkit/files";
import * as FileTools from "../../../../bindings/github.com/daemonx666/omnikit/internal/tools/filetools/service";
import messages from "./messages";
import {
  autoSelect,
  canSelect,
  EXT_PRESETS,
  enforceKeepOne,
  parseExts,
  summarize,
  trashRequest,
  wasted,
  withoutPaths,
  type DupeGroup,
  type KeepRule,
} from "./dupes";

const { t, locale } = useToolI18n(messages);
const inApp = isInApp();
const PAGE = 100;

const dirs = ref<string[]>([]);
const minValue = usePersisted("file.duplicates", "minValue", 1);
const minUnit = usePersisted<"KB" | "MB" | "GB">("file.duplicates", "minUnit", "KB");
const includeHidden = usePersisted("file.duplicates", "hidden", false);
const extText = usePersisted("file.duplicates", "exts", "");
const rule = usePersisted<KeepRule>("file.duplicates", "rule", "newest");
const keepFolder = ref("");

const scanning = ref(false);
const progress = ref("");
const hasResult = ref(false);
const groups = ref<DupeGroup[]>([]);
const scannedCount = ref(0);
const wasCancelled = ref(false);
const selected = ref(new Set<string>());
const shown = ref(PAGE);
const confirming = ref(false);
const message = ref<{ text: string; error: boolean } | null>(null);
const dragOver = ref(false);

const fmt = (n: number) => formatBytes(n, locale.value);
const minBytes = computed(() => Math.max(0, Math.round(minValue.value || 0)) * { KB: 1024, MB: 1024 ** 2, GB: 1024 ** 3 }[minUnit.value]);
const totalWasted = computed(() => groups.value.reduce((s, g) => s + wasted(g), 0));
const totalCopies = computed(() => groups.value.reduce((s, g) => s + g.files.length, 0));
const sel = computed(() => summarize(groups.value, selected.value));
const visible = computed(() => groups.value.slice(0, shown.value));

function setPreset(key: string) {
  extText.value = key ? EXT_PRESETS[key] : "";
}

async function addDir() {
  const p = await pickFolder();
  if (p && !dirs.value.includes(p)) dirs.value.push(p);
}

async function addDropped(paths: string[]) {
  for (const p of paths) {
    try {
      const info = await statFile(p);
      if (info.isDir && !dirs.value.includes(p)) dirs.value.push(p);
    } catch {
      /* not readable */
    }
  }
}

const stopDrop = onFilesDropped((p) => {
  dragOver.value = false;
  if (p.target && p.target !== "dupes-drop") return;
  void addDropped(p.paths);
});
const stopEvents = inApp
  ? Events.On("filetools:dupes", (ev: { data: { phase: string; done: number; total: number } }) => {
      const d = ev.data;
      const key = { walk: "phaseWalk", size: "phaseSize", partial: "phasePartial", full: "phaseFull" }[d.phase];
      if (key) progress.value = t(key as "phaseWalk", { n: d.done, done: d.done, total: d.total });
    })
  : () => {};
onUnmounted(() => {
  stopDrop();
  stopEvents();
  if (scanning.value) void FileTools.CancelDuplicates();
});

async function scan() {
  if (!inApp || scanning.value || !dirs.value.length) return;
  scanning.value = true;
  message.value = null;
  progress.value = t("scanning");
  try {
    const res = await FileTools.FindDuplicates({ dirs: dirs.value, minSize: minBytes.value, includeHidden: includeHidden.value, exts: parseExts(extText.value) });
    groups.value = (res.groups ?? []).map((g) => ({ size: g.size, hash: g.hash, files: g.files ?? [] }));
    scannedCount.value = res.scanned;
    wasCancelled.value = res.cancelled;
    hasResult.value = true;
    selected.value = new Set();
    shown.value = PAGE;
  } catch (e) {
    message.value = { text: String((e as Error)?.message ?? e), error: true };
  } finally {
    scanning.value = false;
    progress.value = "";
  }
}

function cancel() {
  void FileTools.CancelDuplicates();
}

async function chooseKeepFolder() {
  const p = await pickFolder();
  if (p) keepFolder.value = p;
}

function apply() {
  selected.value = autoSelect(groups.value, rule.value, keepFolder.value);
}

function toggle(g: DupeGroup, path: string, on: boolean) {
  const next = new Set(selected.value);
  if (on) {
    if (!canSelect(g, next, path)) return;
    next.add(path);
  } else next.delete(path);
  selected.value = next;
}

async function doTrash() {
  confirming.value = false;
  const req = trashRequest(groups.value, enforceKeepOne(groups.value, selected.value));
  if (!req.length) return;
  try {
    const res = await FileTools.TrashDuplicates(req);
    const failed = new Set(Object.keys(res.failed ?? {}));
    const gone = new Set(req.flatMap((r) => r.delete).filter((p) => !failed.has(p)));
    groups.value = withoutPaths(groups.value, gone);
    selected.value = new Set([...selected.value].filter((p) => failed.has(p)));
    let text = t("trashed", { n: res.trashed, size: fmt(res.freed) });
    if (failed.size) text += ". " + t("trashFailed", { n: failed.size });
    message.value = { text, error: failed.size > 0 };
  } catch (e) {
    message.value = { text: String((e as Error)?.message ?? e), error: true };
  }
}

const dateText = (ms: number) => new Date(ms).toLocaleString(locale.value);
const dirName = (p: string) => p.replace(/[\\/][^\\/]*$/, "");
</script>

<template>
  <div class="tool-page dp">
    <div class="pane dp-side">
      <div class="pane-head">{{ t("folders") }}<span class="spacer" /><button class="icon-btn" :disabled="scanning" @click="addDir">{{ t("addFolder") }}</button></div>
      <div id="dupes-drop" class="dirs" :class="{ over: dragOver }" data-file-drop-target @dragenter="dragOver = true" @dragleave="dragOver = false">
        <div v-if="!dirs.length" class="empty muted" role="button" tabindex="0" @click="addDir" @keydown.enter.prevent="addDir">⇪ {{ t("dropFolders") }}</div>
        <div v-for="d in dirs" :key="d" class="dir">
          <span class="nm" :title="d">📁 {{ baseName(d) }}<small class="muted"> {{ dirName(d) }}</small></span>
          <button v-if="!scanning" class="icon-btn" :title="t('remove')" @click="dirs = dirs.filter((x) => x !== d)">×</button>
        </div>
      </div>
      <div class="opts">
        <div class="field">
          <label for="dp-min">{{ t("minSize") }}</label>
          <div class="inline">
            <input id="dp-min" v-model.number="minValue" type="number" min="0" />
            <select v-model="minUnit"><option>KB</option><option>MB</option><option>GB</option></select>
          </div>
        </div>
        <div class="field">
          <label for="dp-ext">{{ t("types") }}</label>
          <input id="dp-ext" v-model="extText" type="text" :placeholder="t('typesPh')" />
          <div class="presets">
            <button class="icon-btn" @click="setPreset('')">{{ t("presetAll") }}</button>
            <button class="icon-btn" @click="setPreset('images')">{{ t("presetImages") }}</button>
            <button class="icon-btn" @click="setPreset('video')">{{ t("presetVideo") }}</button>
            <button class="icon-btn" @click="setPreset('audio')">{{ t("presetAudio") }}</button>
            <button class="icon-btn" @click="setPreset('docs')">{{ t("presetDocs") }}</button>
            <button class="icon-btn" @click="setPreset('archives')">{{ t("presetArchives") }}</button>
          </div>
        </div>
        <label class="check"><input v-model="includeHidden" type="checkbox" /> {{ t("includeHidden") }}</label>
      </div>
      <div class="side-foot">
        <p v-if="!inApp" class="hint danger">{{ t("needApp") }}</p>
        <p v-else-if="scanning" class="hint">{{ progress }}</p>
        <button v-if="scanning" class="btn" @click="cancel">{{ t("cancel") }}</button>
        <button v-else class="btn primary" :disabled="!inApp || !dirs.length" @click="scan">{{ t("scan") }}</button>
        <p class="hint">{{ t("hint") }}</p>
      </div>
    </div>

    <div class="pane dp-main">
      <template v-if="hasResult && groups.length">
        <div class="stats top">
          <div class="stat"><small>{{ t("groups") }}</small><b>{{ groups.length.toLocaleString(locale) }}</b></div>
          <div class="stat"><small>{{ t("copies") }}</small><b>{{ totalCopies.toLocaleString(locale) }}</b></div>
          <div class="stat"><small>{{ t("wasted") }}</small><b>{{ fmt(totalWasted) }}</b></div>
        </div>
        <div class="bar">
          <span class="muted">{{ t("keep") }}</span>
          <select v-model="rule">
            <option value="newest">{{ t("keepNewest") }}</option>
            <option value="oldest">{{ t("keepOldest") }}</option>
            <option value="shortest">{{ t("keepShortest") }}</option>
            <option value="folder">{{ t("keepFolder") }}</option>
          </select>
          <template v-if="rule === 'folder'">
            <button class="btn" @click="chooseKeepFolder">{{ keepFolder ? baseName(keepFolder) : t("pickKeepFolder") }}</button>
          </template>
          <button class="btn" :disabled="rule === 'folder' && !keepFolder" @click="apply">{{ t("apply") }}</button>
          <button class="icon-btn" :disabled="!selected.size" @click="selected = new Set()">{{ t("clearSelection") }}</button>
        </div>
        <div class="groups">
          <div v-for="g in visible" :key="g.hash + g.files[0].path" class="group">
            <div class="ghead muted">{{ t("groupHead", { n: g.files.length, size: fmt(g.size), waste: fmt(wasted(g)) }) }}</div>
            <label v-for="f in g.files" :key="f.path" class="frow" :class="{ on: selected.has(f.path) }">
              <input
                type="checkbox"
                :checked="selected.has(f.path)"
                :disabled="!selected.has(f.path) && !canSelect(g, selected, f.path)"
                :title="!selected.has(f.path) && !canSelect(g, selected, f.path) ? t('lastCopy') : ''"
                @change="toggle(g, f.path, ($event.target as HTMLInputElement).checked)"
              />
              <span class="path" :title="f.path"><b>{{ baseName(f.path) }}</b><small class="muted"> {{ dirName(f.path) }}</small></span>
              <span class="muted when">{{ dateText(f.modTime) }}</span>
              <button class="icon-btn" :title="t('reveal')" @click.prevent="reveal(f.path)">↗</button>
            </label>
          </div>
          <button v-if="groups.length > shown" class="btn more" @click="shown += PAGE">{{ t("showMore", { n: groups.length - shown }) }}</button>
        </div>
        <div class="pane-head foot">
          <span :class="message?.error ? 'danger' : 'ok'" class="msg">{{ message?.text }}</span>
          <span class="spacer" />
          <span class="muted">{{ t("selected", { n: sel.count, size: fmt(sel.bytes) }) }}</span>
          <button class="btn primary" :disabled="!sel.count" @click="confirming = true">{{ t("trash") }}</button>
        </div>
      </template>
      <div v-else class="placeholder muted">
        <template v-if="scanning">{{ progress }}</template>
        <template v-else-if="message"><span :class="message.error ? 'danger' : 'ok'">{{ message.text }}</span></template>
        <template v-else-if="hasResult">{{ wasCancelled ? t("cancelled") : t("noResult") }}<small>{{ t("scanned", { n: scannedCount.toLocaleString(locale) }) }}</small></template>
        <template v-else>{{ t("dropFolders") }}</template>
      </div>
    </div>

    <div v-if="confirming" class="overlay" @click.self="confirming = false">
      <div class="modal" role="dialog" aria-modal="true" :aria-label="t('confirmTitle')">
        <h3>{{ t("confirmTitle") }}</h3>
        <p>{{ t("confirmBody", { n: sel.count, size: fmt(sel.bytes) }) }}</p>
        <div class="acts">
          <button class="btn" @click="confirming = false">{{ t("keepCancel") }}</button>
          <button class="btn primary" @click="doTrash">{{ t("confirm") }}</button>
        </div>
      </div>
    </div>
  </div>
</template>

<style scoped>
.dp {
  display: grid;
  grid-template-columns: 290px minmax(0, 1fr);
  gap: 12px;
  position: relative;
}
.dp-side,
.dp-main {
  min-height: 0;
}
.dirs {
  flex: 0 1 190px;
  min-height: 90px;
  overflow: auto;
  border-bottom: 1px solid var(--line);
}
.dirs.over,
.dirs.file-drop-target-active {
  background: var(--accent-soft);
}
.empty {
  height: 100%;
  min-height: 88px;
  display: flex;
  align-items: center;
  justify-content: center;
  text-align: center;
  padding: 12px;
  cursor: pointer;
}
.dir {
  display: flex;
  align-items: center;
  gap: 4px;
  padding: 4px 8px 4px 12px;
  border-bottom: 1px solid var(--line);
}
.nm {
  flex: 1;
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.opts {
  padding: 10px 12px 0;
  overflow: auto;
  flex: 1;
  min-height: 0;
}
.inline {
  display: flex;
  gap: 6px;
}
.inline input {
  flex: 1;
  min-width: 0;
}
.inline select {
  flex: none;
  width: 72px;
}
.presets {
  display: flex;
  flex-wrap: wrap;
  gap: 0;
}
.presets .icon-btn {
  padding: 0 6px;
  font-size: 12px;
}
.side-foot {
  padding: 10px 12px;
  border-top: 1px solid var(--line);
  display: flex;
  flex-direction: column;
  gap: 8px;
}
.stats.top {
  padding: 10px 12px 0;
}
.bar {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 6px 8px;
  padding: 8px 12px;
  border-bottom: 1px solid var(--line);
}
.groups {
  flex: 1;
  overflow: auto;
  min-height: 0;
}
.group {
  border-bottom: 1px solid var(--line);
}
.ghead {
  padding: 5px 12px 2px;
  font-size: 12px;
}
.frow {
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 3px 10px 3px 12px;
  cursor: pointer;
}
.frow:hover {
  background: var(--soft);
}
.frow.on {
  background: var(--accent-soft);
}
.path {
  flex: 1;
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  user-select: text;
}
.when {
  font-size: 12px;
  white-space: nowrap;
}
.more {
  margin: 10px 12px;
}
.foot {
  border-top: 1px solid var(--line);
  border-bottom: 0;
  gap: 8px;
  padding: 6px 10px;
}
.msg {
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.placeholder {
  flex: 1;
  display: flex;
  flex-direction: column;
  gap: 6px;
  align-items: center;
  justify-content: center;
  text-align: center;
  padding: 20px;
}
.overlay {
  position: absolute;
  inset: 0;
  background: color-mix(in srgb, var(--bg) 70%, transparent);
  display: flex;
  align-items: center;
  justify-content: center;
  z-index: 10;
}
.modal {
  background: var(--panel);
  border: 1px solid var(--line);
  border-radius: var(--radius);
  padding: 16px 18px;
  width: 400px;
  max-width: 90%;
  box-shadow: 0 8px 30px rgba(0, 0, 0, 0.25);
}
.modal h3 {
  margin: 0 0 8px;
  font-size: 15px;
}
.modal p {
  margin: 0 0 14px;
}
.acts {
  display: flex;
  justify-content: flex-end;
  gap: 8px;
}
</style>
