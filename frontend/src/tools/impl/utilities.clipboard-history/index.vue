<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref, watch } from "vue";
import { useToolI18n } from "../../toolkit/i18n";
import { formatBytes } from "../../toolkit/files";
import { formatAccelerator } from "../../toolkit/desktop";
import { isInApp, settings } from "../../../stores/settings";
import * as Clip from "../../../../bindings/github.com/daemonx666/omnikit/internal/tools/cliptools/service";
import type { ClipStatus, Full, Item } from "../../../../bindings/github.com/daemonx666/omnikit/internal/tools/cliptools/models";
import { ago, clampInt, clipDisplay, fileName } from "./helpers";
import { readHistoryWindow } from "./pagination";
import messages from "./messages";
import {entry,editEntry,lang} from "../../../workbench/store";
function captureSelected(){
 const f=full.value;if(!f)return;
 const e=entry('inbox',f.kind==='text'?(f.text||'').trim().split('\n')[0].slice(0,80):lang('剪贴板文件','Clipboard files'),{body:f.kind==='text'?f.text||'':'',data:{files:f.files||[]}});
 editEntry('inbox',e)
}

const { t, locale } = useToolI18n(messages);
const PAGE = 100;
const SHOW_CHARS = 20000;

const status = ref<ClipStatus | null>(null);
const items = ref<Item[]>([]);
const more = ref(false);
const query = ref("");
const kind = ref("");
const selectedId = ref<number | null>(null);
const full = ref<Full | null>(null);
const error = ref("");
const note = ref("");
const confirmClear = ref(false);
const now = ref(Date.now());

const cfg = computed(() => settings.clipboardHistory);
const shortcut = computed(() => settings.shortcuts?.["clipboard-history"] ?? "");
const enabled = computed(() => cfg.value.enabled);
const showEmptyDisabled = computed(() => !enabled.value && (status.value?.count ?? 0) === 0);
const selected = computed(() => items.value.find((i) => i.id === selectedId.value) ?? null);
const KINDS = [
  ["", "kindAll"],
  ["text", "kindText"],
  ["image", "kindImage"],
  ["files", "kindFiles"],
] as const;

const statusText = computed(() => {
  const s = status.value;
  if (!s) return "";
  if (!s.supported) return t("statusUnsupported");
  if (s.error) return t("statusError", { error: s.error });
  return t(s.running ? "statusRunning" : "statusStopped", { n: s.count });
});

const FULL_REFRESH_MS = 30_000;
const loadingMore = ref(false);
let generation = 0;
let detailGeneration = 0;
let busy = false;
let pendingReload = false;
let pendingMore = false;
let disposed = false;
let lastFullRefresh = 0;
let debounce: ReturnType<typeof setTimeout> | undefined;
let settingsTimer: ReturnType<typeof setTimeout> | undefined;

type RefreshMode = "poll" | "reload" | "append";
function sameHead(a: Item[], b: Item[]) {
  return a.length === b.length && a.every((item, i) => {
    const other = b[i];
    return item.id === other.id && item.pinned === other.pinned && item.lastUsedAt === other.lastUsedAt;
  });
}
async function refresh(mode: RefreshMode = "poll") {
  if (!isInApp() || disposed) return;
  if (busy) {
    if (mode === "reload") pendingReload = true;
    if (mode === "append") pendingMore = true;
    return;
  }
  busy = true;
  const mine = generation;
  const text = query.value;
  const type = kind.value;
  const current = () => !disposed && mine === generation;
  const fetchPage = async (offset: number, limit: number) => {
    const result = await Clip.ClipboardList({ text, kind: type, offset, limit });
    return { items: result?.items ?? [], more: result?.more ?? false };
  };
  try {
    const st = await Clip.ClipboardStatus();
    if (!current()) return;
    if (mode === "append") {
      const page = await fetchPage(items.value.length, PAGE);
      if (!current()) return;
      const seen = new Set(items.value.map((item) => item.id));
      items.value = [...items.value, ...page.items.filter((item) => !seen.has(item.id))];
      more.value = page.more && page.items.length > 0;
    } else {
      const first = await fetchPage(0, PAGE);
      if (!current()) return;
      const unchanged = mode === "poll" && status.value?.count === st.count &&
        sameHead(items.value.slice(0, PAGE), first.items) && Date.now() - lastFullRefresh < FULL_REFRESH_MS;
      if (!unchanged) {
        const result = await readHistoryWindow(Math.max(PAGE, items.value.length), fetchPage, current, first, () => selectedId.value);
        if (!result || !current()) return;
        items.value = result.items;
        more.value = result.more;
        lastFullRefresh = Date.now();
      }
    }
    status.value = st;
    error.value = "";
    now.value = Date.now();
    if (selectedId.value !== null && !items.value.some((item) => item.id === selectedId.value)) selectedId.value = null;
    if (selectedId.value === null && items.value.length) selectedId.value = items.value[0].id;
  } catch (e) {
    if (current()) error.value = String(e);
  } finally {
    busy = false;
    if (mode === "append") loadingMore.value = false;
    if (!disposed && pendingReload) {
      pendingReload = false;
      void refresh("reload");
    } else if (!disposed && pendingMore) {
      pendingMore = false;
      if (more.value) void refresh("append");
      else loadingMore.value = false;
    }
  }
}
function loadMore() {
  if (!more.value || loadingMore.value) return;
  loadingMore.value = true;
  void refresh("append");
}

async function loadFull(id: number | null) {
  const mine = ++detailGeneration;
  full.value = null;
  if (id === null || !isInApp()) return;
  try {
    const f = await Clip.ClipboardGet(id);
    if (!disposed && mine === detailGeneration && selectedId.value === id) full.value = f;
  } catch (e) {
    if (!disposed && mine === detailGeneration) error.value = String(e);
  }
}
watch(selectedId, (id) => void loadFull(id));

watch([query, kind], () => {
  generation++;
  detailGeneration++;
  pendingMore = false;
  loadingMore.value = false;
  items.value = [];
  more.value = false;
  selectedId.value = null;
  full.value = null;
  error.value = "";
  clearTimeout(debounce);
  debounce = setTimeout(() => void refresh("reload"), 150);
}, { flush: "sync" });
// Settings reach Go after the debounced settings save.
watch(
  () => JSON.stringify(cfg.value),
  () => {
    clearTimeout(settingsTimer);
    settingsTimer = setTimeout(() => void refresh("reload"), 800);
  },
);

function flash(msg: string) {
  note.value = msg;
  setTimeout(() => {
    if (note.value === msg) note.value = "";
  }, 1800);
}

async function guard(f: () => Promise<unknown>) {
  try {
    error.value = "";
    await f();
  } catch (e) {
    error.value = String(e);
  }
}
async function copy(it: Item) {
  await guard(async () => {
    await Clip.ClipboardCopy(it.id);
    flash(t("copied"));
    await refresh("reload");
  });
}
async function pin(it: Item) {
  await guard(async () => {
    await Clip.ClipboardPin(it.id, !it.pinned);
    await refresh("reload");
  });
}
async function remove(it: Item) {
  await guard(async () => {
    await Clip.ClipboardDelete(it.id);
    if (selectedId.value === it.id) selectedId.value = null;
    await refresh("reload");
  });
}
async function clearAll() {
  confirmClear.value = false;
  await guard(async () => {
    const n = await Clip.ClipboardClear(true);
    if (!selected.value?.pinned) selectedId.value = null;
    flash(t("cleared", { n }));
    await refresh("reload");
  });
}

function setMax(e: Event) {
  cfg.value.maxItems = clampInt((e.target as HTMLInputElement).value, 10, 5000, cfg.value.maxItems);
  (e.target as HTMLInputElement).value = String(cfg.value.maxItems);
}
function setDays(e: Event) {
  cfg.value.keepDays = clampInt((e.target as HTMLInputElement).value, 0, 3650, cfg.value.keepDays);
  (e.target as HTMLInputElement).value = String(cfg.value.keepDays);
}

function agoText(ms: number) {
  const a = ago(ms, now.value);
  if (a.unit === "date") return new Date(ms).toLocaleDateString(locale.value);
  return t(`ago_${a.unit}` as "ago_now", { n: a.n });
}
function meta(it: Item) {
  const parts = [agoText(it.lastUsedAt)];
  if (it.source) parts.push(t("from", { app: it.source }));
  if (it.kind === "files") parts.push(t("filesCount", { n: it.count }));
  else if (it.kind === "text") parts.push(formatBytes(it.size, locale.value));
  return parts.join(" · ");
}
const shownText = computed(() => clipDisplay(full.value?.text ?? "", SHOW_CHARS));
const fullMeta = computed(() => {
  const f = full.value;
  if (!f) return "";
  if (f.kind === "image") return t("imageSize", { size: `${f.preview} · ${formatBytes(f.size, locale.value)}` });
  if (f.kind === "text") return t("textSize", { n: [...f.text].length.toLocaleString(locale.value), size: formatBytes(f.size, locale.value) });
  return t("filesCount", { n: f.files?.length ?? 0 });
});
const icon = (k: string) => (k === "image" ? "🖼" : k === "files" ? "📁" : "📝");

let timer: ReturnType<typeof setInterval> | undefined;
function tick() {
  if (!document.hidden) void refresh();
}
onMounted(() => {
  void refresh("reload");
  timer = setInterval(tick, 1500);
  window.addEventListener("focus", tick);
});
onUnmounted(() => {
  disposed = true;
  generation++;
  detailGeneration++;
  clearInterval(timer);
  clearTimeout(debounce);
  clearTimeout(settingsTimer);
  window.removeEventListener("focus", tick);
});
</script>

<template>
  <div class="tool-page ch">
    <div class="pane top">
      <div class="top-row">
        <label class="check sw"><input v-model="cfg.enabled" type="checkbox" /> <b>{{ t("enable") }}</b></label>
        <span class="muted status" :class="{ danger: status?.error }">{{ statusText }}</span>
        <span class="spacer" />
        <span class="muted">{{ t("shortcut") }}:</span>
        <kbd class="kbd">{{ shortcut ? formatAccelerator(shortcut) : t("shortcutNone") }}</kbd>
        <router-link class="link" to="/settings/shortcuts">{{ t("shortcutEdit") }}</router-link>
      </div>
      <div class="opts-row">
        <label class="check">{{ t("maxItems") }}
          <input type="number" min="10" max="5000" :value="cfg.maxItems" class="num" :title="t('maxItemsHint')" @change="setMax" />
        </label>
        <label class="check">{{ t("keepDays") }}
          <input type="number" min="0" max="3650" :value="cfg.keepDays" class="num" :title="t('keepDaysHint')" @change="setDays" />
        </label>
        <label class="check"><input v-model="cfg.encrypt" type="checkbox" /> {{ t("encrypt") }}</label>
        <label class="check"><input v-model="cfg.images" type="checkbox" /> {{ t("images") }}</label>
      </div>
      <p class="hint">🔒 {{ t("privacy") }}</p>
    </div>

    <div v-if="showEmptyDisabled" class="pane empty-state">
      <h3>{{ t("emptyDisabledTitle") }}</h3>
      <p class="muted">{{ t("emptyDisabledBody") }}</p>
      <button class="btn primary" @click="cfg.enabled = true">{{ t("turnOn") }}</button>
    </div>

    <div v-else class="split">
      <div class="pane list-pane">
        <div class="pane-head list-head">
          <input v-model="query" type="text" class="search" :placeholder="t('searchPlaceholder')" spellcheck="false" />
          <div class="seg">
            <button v-for="[k, label] in KINDS" :key="k" :class="{ on: kind === k }" @click="kind = k">{{ t(label) }}</button>
          </div>
        </div>
        <div class="rows">
          <button
            v-for="it in items"
            :key="it.id"
            class="row"
            :class="{ on: it.id === selectedId }"
            @click="selectedId = it.id"
            @dblclick="copy(it)"
          >
            <img v-if="it.kind === 'image' && it.thumb" :src="it.thumb" class="thumb" alt="" />
            <span v-else class="ic">{{ icon(it.kind) }}</span>
            <span class="rt">
              <span class="rp">{{ it.preview }}</span>
              <span class="rm muted">{{ meta(it) }}</span>
            </span>
            <span v-if="it.pinned" class="pin" :title="t('pin')">📌</span>
          </button>
          <p v-if="!items.length" class="muted none">{{ query || kind ? t("noMatch") : t("emptyBody") }}</p>
          <button v-if="more" class="btn more" :disabled="loadingMore" @click="loadMore">{{ t("loadMore") }}</button>
        </div>
        <div class="list-foot">
          <template v-if="!confirmClear">
            <button class="btn" :disabled="!status?.count" @click="confirmClear = true">{{ t("clear") }}</button>
          </template>
          <template v-else>
            <button class="btn danger-btn" @click="clearAll">{{ t("clearConfirm") }}</button>
            <button class="btn" @click="confirmClear = false">{{ t("cancel") }}</button>
          </template>
          <span class="spacer" />
          <span class="ok">{{ note }}</span>
        </div>
      </div>

      <div class="pane view-pane">
        <template v-if="selected">
          <div class="pane-head">
            <span class="muted">{{ fullMeta }}</span>
            <span class="spacer" />
            <button v-if="full&&full.kind!=='image'" class="btn" @click="captureSelected">{{lang('放入收件箱','To inbox')}}</button>
            <button class="btn primary" @click="copy(selected)">{{ t("copy") }}</button>
            <button class="btn" @click="pin(selected)">{{ selected.pinned ? t("unpin") : t("pin") }}</button>
            <button class="btn" @click="remove(selected)">{{ t("remove") }}</button>
          </div>
          <div class="view">
            <template v-if="full">
              <template v-if="full.kind === 'text'">
                <pre class="text">{{ shownText.text }}</pre>
                <p v-if="shownText.cut" class="hint cut">{{ t("textCut", { n: SHOW_CHARS.toLocaleString(locale) }) }}</p>
              </template>
              <div v-else-if="full.kind === 'image'" class="img-wrap"><img :src="full.image" alt="" /></div>
              <ul v-else class="files">
                <li v-for="f in full.files ?? []" :key="f" class="selectable" :title="f"><b>{{ fileName(f) }}</b><span class="muted mono">{{ f }}</span></li>
              </ul>
            </template>
          </div>
        </template>
        <p v-else class="muted none">{{ t("selectHint") }}</p>
      </div>
    </div>
    <p v-if="error" class="danger hint">{{ t("loadError", { error }) }}</p>
  </div>
</template>

<style scoped>
.ch {
  min-height: 0;
  gap: 10px;
}
.top {
  padding: 10px 12px;
  gap: 8px;
  flex: none;
}
.top-row {
  display: flex;
  align-items: center;
  gap: 8px;
  flex-wrap: wrap;
}
.status {
  font-size: 12px;
}
.num {
  width: 72px;
}
.opts-row {
  gap: 8px 18px;
}
.kbd {
  font: 12px var(--mono);
  background: var(--soft);
  border: 1px solid var(--line);
  border-radius: 5px;
  padding: 1px 6px;
}
.link {
  color: var(--accent);
  font-size: 12px;
}
.split {
  flex: 1;
  min-height: 0;
  display: grid;
  grid-template-columns: 380px minmax(0, 1fr);
  gap: 10px;
}
.list-head {
  flex-direction: column;
  align-items: stretch;
  gap: 6px;
  padding: 8px;
}
.list-head .seg {
  align-self: flex-start;
}
.search {
  width: 100%;
}
.rows {
  flex: 1;
  min-height: 0;
  overflow: auto;
  padding: 4px;
}
.row {
  display: flex;
  align-items: center;
  gap: 8px;
  width: 100%;
  text-align: left;
  border: 0;
  background: none;
  border-radius: 7px;
  padding: 6px 8px;
  min-height: 46px;
}
.row:hover {
  background: var(--soft);
}
.row.on {
  background: var(--accent-soft);
}
.ic {
  width: 28px;
  text-align: center;
  font-size: 16px;
  flex: none;
}
.thumb {
  width: 40px;
  height: 32px;
  object-fit: cover;
  border-radius: 4px;
  border: 1px solid var(--line);
  flex: none;
}
.rt {
  display: flex;
  flex-direction: column;
  min-width: 0;
  flex: 1;
}
.rp {
  display: -webkit-box;
  -webkit-line-clamp: 2;
  -webkit-box-orient: vertical;
  overflow: hidden;
  overflow-wrap: anywhere;
}
.rm {
  font-size: 11px;
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}
.pin {
  font-size: 12px;
  flex: none;
}
.none {
  padding: 16px;
  text-align: center;
}
.more {
  display: block;
  margin: 6px auto;
}
.list-foot {
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 6px 8px;
  border-top: 1px solid var(--line);
}
.danger-btn {
  border-color: var(--danger);
  color: var(--danger);
}
.view-pane {
  min-width: 0;
}
.view {
  flex: 1;
  min-height: 0;
  overflow: auto;
  padding: 10px 12px;
}
.text {
  margin: 0;
  white-space: pre-wrap;
  overflow-wrap: anywhere;
  font: 12.5px/1.55 var(--mono);
}
.cut {
  margin-top: 8px;
}
.img-wrap {
  display: flex;
  justify-content: center;
}
.img-wrap img {
  max-width: 100%;
  max-height: 440px;
  object-fit: contain;
  border: 1px solid var(--line);
  border-radius: 6px;
  background: repeating-conic-gradient(var(--soft) 0% 25%, var(--panel) 0% 50%) 0 0 / 14px 14px;
}
.files {
  list-style: none;
  margin: 0;
  padding: 0;
}
.files li {
  display: flex;
  flex-direction: column;
  padding: 6px 0;
  border-bottom: 1px solid var(--line);
  overflow-wrap: anywhere;
}
.files .mono {
  font-size: 11px;
}
.empty-state {
  flex: 1;
  align-items: center;
  justify-content: center;
  text-align: center;
  padding: 24px;
  gap: 4px;
}
.empty-state p {
  max-width: 440px;
  margin: 0 0 12px;
}
.empty-state h3 {
  margin: 0 0 6px;
}
</style>
