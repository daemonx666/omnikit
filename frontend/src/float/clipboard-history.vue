<script setup lang="ts">
// Floating clipboard picker, opened by the global shortcut. Keyboard first:
// type to search, ↑↓ to move, Enter copies the item and closes, Cmd/Ctrl+1…9 picks directly.
// It only reads settings (the main window owns them) and never pastes by itself.
import { computed, nextTick, onMounted, onUnmounted, ref, watch } from "vue";
import { useToolI18n } from "../tools/toolkit/i18n";
import { hideFloat, onFloatShow, showMain } from "../tools/toolkit/desktop";
import { isInApp } from "../stores/settings";
import * as Clip from "../../bindings/github.com/daemonx666/omnikit/internal/tools/cliptools/service";
import type { Item } from "../../bindings/github.com/daemonx666/omnikit/internal/tools/cliptools/models";
import { moveIndex, quickPickIndex } from "../tools/impl/utilities.clipboard-history/helpers";
import messages from "../tools/impl/utilities.clipboard-history/messages";

const NAME = "clipboard-history";
const TOOL = "utilities.clipboard-history";
const { t } = useToolI18n(messages);
const isMac = /Mac/.test(navigator.userAgent);

const input = ref<HTMLInputElement>();
const list = ref<HTMLElement>();
const query = ref("");
const items = ref<Item[]>([]);
const enabled = ref(true);
const loaded = ref(false);
const error = ref("");
const sel = ref(0);

let seq = 0;
async function load() {
  if (!isInApp()) {
    loaded.value = true;
    return;
  }
  const mine = ++seq;
  try {
    const st = await Clip.ClipboardStatus();
    const res = st.enabled ? await Clip.ClipboardList({ text: query.value, kind: "", offset: 0, limit: 60 }) : null;
    if (mine !== seq) return;
    enabled.value = st.enabled;
    items.value = res?.items ?? [];
    error.value = "";
    sel.value = items.value.length ? Math.min(sel.value, items.value.length - 1) : -1;
    if (sel.value < 0 && items.value.length) sel.value = 0;
  } catch (e) {
    if (mine === seq) error.value = String(e);
  } finally {
    if (mine === seq) loaded.value = true;
  }
}

let debounce: ReturnType<typeof setTimeout> | undefined;
watch(query, () => {
  sel.value = 0;
  clearTimeout(debounce);
  debounce = setTimeout(() => void load(), 100);
});
watch(sel, async () => {
  await nextTick();
  list.value?.querySelector(".on")?.scrollIntoView({ block: "nearest" });
});

async function pick(i: number) {
  const it = items.value[i];
  if (!it) return;
  try {
    await Clip.ClipboardCopy(it.id);
  } catch (e) {
    error.value = String(e);
    return;
  }
  await hideFloat(NAME);
}
async function close() {
  await hideFloat(NAME);
}
async function openMain() {
  await hideFloat(NAME);
  await showMain(`/tool/${TOOL}`);
}

function onKey(e: KeyboardEvent) {
  const q = quickPickIndex(e, isMac);
  if (q !== null) {
    e.preventDefault();
    void pick(q);
    return;
  }
  if (e.key === "ArrowDown" || e.key === "ArrowUp") {
    e.preventDefault();
    sel.value = moveIndex(sel.value, e.key === "ArrowDown" ? 1 : -1, items.value.length);
  } else if (e.key === "Enter" && !e.isComposing) {
    e.preventDefault();
    void pick(sel.value);
  } else if (e.key === "Escape") {
    e.preventDefault();
    void close();
  }
}

function shown() {
  query.value = "";
  sel.value = 0;
  void load();
  void nextTick(() => input.value?.focus());
}

let off = () => {};
onMounted(() => {
  off = onFloatShow(NAME, shown);
  window.addEventListener("keydown", onKey, true);
  window.addEventListener("focus", () => input.value?.focus());
  shown();
});
onUnmounted(() => {
  off();
  clearTimeout(debounce);
  window.removeEventListener("keydown", onKey, true);
});

const hint = computed(() =>
  t("floatHint", { paste: isMac ? "⌘V" : "Ctrl+V", quick: isMac ? "⌘1–9" : "Ctrl+1–9" }),
);
const icon = (k: string) => (k === "image" ? "🖼" : k === "files" ? "📁" : "📝");
const quickLabel = (i: number) => (i < 9 ? `${isMac ? "⌘" : "^"}${i + 1}` : "");
</script>

<template>
  <div class="float-clip">
    <template v-if="loaded && !enabled">
      <div class="off">
        <h3>{{ t("floatDisabled") }}</h3>
        <p class="muted">{{ t("floatDisabledBody") }}</p>
        <button class="btn primary" @click="openMain">{{ t("floatOpen") }}</button>
      </div>
    </template>
    <template v-else>
      <input
        ref="input"
        v-model="query"
        type="text"
        class="search"
        :placeholder="t('searchPlaceholder')"
        spellcheck="false"
        autofocus
      />
      <div ref="list" class="rows">
        <button v-for="(it, i) in items" :key="it.id" class="row" :class="{ on: i === sel }" @click="pick(i)" @mousemove="sel = i">
          <img v-if="it.kind === 'image' && it.thumb" :src="it.thumb" class="thumb" alt="" />
          <span v-else class="ic">{{ icon(it.kind) }}</span>
          <span class="rp">{{ it.preview }}</span>
          <span v-if="it.pinned" class="pin">📌</span>
          <kbd class="q">{{ quickLabel(i) }}</kbd>
        </button>
        <p v-if="loaded && !items.length" class="muted empty">{{ query ? t("noMatch") : t("floatEmpty") }}</p>
      </div>
      <p v-if="error" class="danger err">{{ error }}</p>
      <footer class="muted">{{ hint }}</footer>
    </template>
  </div>
</template>

<style scoped>
.float-clip {
  height: 100vh;
  display: flex;
  flex-direction: column;
  background: var(--panel);
  color: var(--text);
}
.search {
  margin: 10px 10px 6px;
  padding: 8px 10px;
  font-size: 14px;
  flex: none;
}
.rows {
  flex: 1;
  min-height: 0;
  overflow: auto;
  padding: 0 6px 6px;
}
.row {
  display: flex;
  align-items: center;
  gap: 8px;
  width: 100%;
  min-height: 38px;
  border: 0;
  background: none;
  border-radius: 7px;
  padding: 5px 8px;
  text-align: left;
}
.row.on {
  background: var(--accent-soft);
}
.ic {
  width: 24px;
  text-align: center;
  flex: none;
}
.thumb {
  width: 34px;
  height: 26px;
  object-fit: cover;
  border-radius: 4px;
  border: 1px solid var(--line);
  flex: none;
}
.rp {
  flex: 1;
  min-width: 0;
  display: -webkit-box;
  -webkit-line-clamp: 2;
  -webkit-box-orient: vertical;
  overflow: hidden;
  overflow-wrap: anywhere;
  font-size: 12.5px;
}
.pin {
  font-size: 11px;
}
.q {
  font: 11px var(--mono);
  color: var(--muted);
  min-width: 24px;
  text-align: right;
}
.empty,
.err {
  padding: 14px;
  text-align: center;
  margin: 0;
}
footer {
  flex: none;
  border-top: 1px solid var(--line);
  padding: 6px 12px;
  font-size: 11px;
}
.off {
  margin: auto;
  text-align: center;
  padding: 24px;
}
.off h3 {
  margin: 0 0 6px;
}
.off p {
  margin: 0 0 14px;
}
</style>
