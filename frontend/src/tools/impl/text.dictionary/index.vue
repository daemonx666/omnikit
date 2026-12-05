<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from "vue";
import { Events } from "@wailsio/runtime";
import { useToolI18n } from "../../toolkit/i18n";
import { usePersisted } from "../../toolkit/persisted";
import { isInApp } from "../../../stores/settings";
import { networkAllowed } from "../../toolkit/network";
import { formatBytes } from "../../toolkit/files";
import * as DevService from "../../../../bindings/github.com/daemonx666/omnikit/internal/tools/devtools/service";
import type { DictBrief, DictEntry, DictInfo } from "../../../../bindings/github.com/daemonx666/omnikit/internal/tools/devtools/models";
import messages from "./messages";
import { FORM_KEYS, hasChinese, lines, parsePos, progressFraction, sortTags, stars, TAG_KEYS, type Phase } from "./dict";

const ID = "text.dictionary";
const { t, locale } = useToolI18n(messages);
type Key = Parameters<typeof t>[0];

const inApp = isInApp();
const allowed = computed(() => networkAllowed(ID));
const info = ref<DictInfo | null>(null);
const loadError = ref("");

// ---- setup / download ----
const progress = ref<{ phase: Phase; done: number; total: number } | null>(null);
const downloading = computed(() => progress.value !== null && progress.value.phase !== "done");
const setupError = ref("");
let off: (() => void) | undefined;

async function refresh() {
  try {
    info.value = await DevService.DictStatus();
    if (info.value.downloading && !progress.value) progress.value = { phase: "download", done: 0, total: 0 };
  } catch (e) {
    loadError.value = String(e instanceof Error ? e.message : e);
  }
}

onMounted(async () => {
  if (!inApp) return;
  off = Events.On("devtools:dict", (ev: { data: { phase: Phase; done: number; total: number; message: string } }) => {
    const d = ev.data;
    if (d.phase === "done" || d.phase === "cancelled" || d.phase === "error") return;
    progress.value = { phase: d.phase, done: d.done, total: d.total };
  });
  await refresh();
});
onBeforeUnmount(() => {
  off?.();
  clearTimeout(timer);
  window.speechSynthesis?.cancel();
});

async function download() {
  setupError.value = "";
  progress.value = { phase: "download", done: 0, total: 0 };
  try {
    await DevService.DictDownload();
    query.value = "";
  } catch (e) {
    const s = (e instanceof Error ? e.message : String(e)).trim();
    setupError.value = /^cancelled$/i.test(s) ? t("errCancelled") : s.includes("network-disabled") ? t("errNetworkOff") : t("errGeneric", { message: s });
  } finally {
    progress.value = null;
    await refresh();
  }
}
function cancelDownload() {
  void DevService.DictCancel();
}
const phaseLabel = computed(() => {
  const p = progress.value?.phase;
  return p === "verify" ? t("phaseVerify") : p === "import" ? t("phaseImport") : t("phaseDownload");
});
const fraction = computed(() => (progress.value ? progressFraction(progress.value.done, progress.value.total) : -1));
const progressText = computed(() => {
  const p = progress.value;
  if (!p || p.phase !== "download" || !p.total) return p?.phase === "import" && fraction.value >= 0 ? `${Math.round(fraction.value * 100)}%` : "";
  return `${formatBytes(p.done, locale.value)} / ${formatBytes(p.total, locale.value)}`;
});

// ---- search ----
const query = ref("");
const suggestions = ref<DictBrief[]>([]);
const zhMode = ref(false);
const active = ref(0);
const entry = ref<DictEntry | null>(null);
const missing = ref("");
const recent = usePersisted<string[]>(ID, "recent", []);
let timer: ReturnType<typeof setTimeout> | undefined;
let seq = 0;

watch(query, () => {
  clearTimeout(timer);
  timer = setTimeout(runSearch, 60);
});

async function runSearch() {
  const q = query.value.trim();
  const mine = ++seq;
  if (!q) {
    suggestions.value = [];
    return;
  }
  try {
    const zh = hasChinese(q);
    const list = (zh ? await DevService.DictSearchZh(q, 40) : await DevService.DictSuggest(q, 15)) ?? [];
    if (mine !== seq) return;
    zhMode.value = zh;
    suggestions.value = list;
    active.value = 0;
  } catch {
    if (mine === seq) suggestions.value = [];
  }
}

async function open(word: string) {
  try {
    const e = await DevService.DictLookup(word);
    entry.value = e;
    missing.value = e ? "" : word;
    if (e) recent.value = [e.word, ...recent.value.filter((w) => w !== e.word)].slice(0, 20);
  } catch {
    entry.value = null;
    missing.value = word;
  }
}
async function submit() {
  const q = query.value.trim();
  if (!q) return;
  await runSearch();
  if (!hasChinese(q)) {
    const exact = suggestions.value.find((s) => s.word.toLowerCase() === q.toLowerCase());
    if (exact) return open(exact.word);
  }
  const pick = suggestions.value[active.value] ?? suggestions.value[0];
  if (pick) return open(pick.word);
  entry.value = null;
  missing.value = q;
}
function onKey(e: KeyboardEvent) {
  if (e.key === "ArrowDown" && suggestions.value.length) {
    e.preventDefault();
    active.value = (active.value + 1) % suggestions.value.length;
  } else if (e.key === "ArrowUp" && suggestions.value.length) {
    e.preventDefault();
    active.value = (active.value - 1 + suggestions.value.length) % suggestions.value.length;
  }
}

// ---- entry ----
const zhLines = computed(() => lines(entry.value?.translation ?? ""));
const enLines = computed(() => lines(entry.value?.definition ?? ""));
const posParts = computed(() => parsePos(entry.value?.pos ?? ""));
const tags = computed(() => sortTags(entry.value?.tags ?? []));
const forms = computed(() => entry.value?.forms ?? []);
const tagLabel = (tag: string) => (tag in TAG_KEYS ? t(TAG_KEYS[tag as keyof typeof TAG_KEYS] as Key) : tag.toUpperCase());
const formLabel = (kind: string) => (FORM_KEYS[kind] ? t(FORM_KEYS[kind] as Key) : kind);

const canSpeak = typeof window !== "undefined" && "speechSynthesis" in window && typeof SpeechSynthesisUtterance !== "undefined";
function speak(word: string) {
  if (!canSpeak) return;
  const u = new SpeechSynthesisUtterance(word);
  u.lang = "en-US";
  const v = window.speechSynthesis.getVoices().find((x) => x.lang.toLowerCase().startsWith("en") && x.localService);
  if (v) u.voice = v;
  window.speechSynthesis.cancel();
  window.speechSynthesis.speak(u);
}

// ---- delete data ----
const confirmDelete = ref(false);
const notice = ref("");
async function deleteData() {
  confirmDelete.value = false;
  try {
    await DevService.DictDelete();
    entry.value = null;
    suggestions.value = [];
    query.value = "";
    notice.value = t("deleteDone");
  } catch (e) {
    notice.value = t("deleteFailed", { message: e instanceof Error ? e.message : String(e) });
  }
  await refresh();
}
</script>

<template>
  <div class="tool-page dict">
    <div v-if="!inApp" class="banner">{{ t("needApp") }}</div>
    <div v-else-if="loadError" class="banner danger">{{ loadError }}</div>
    <div v-else-if="!info" class="muted">{{ t("loading") }}</div>

    <!-- first use: what will be downloaded -->
    <div v-else-if="!info.installed" class="pane setup">
      <div class="setup-in">
        <h2>{{ t("setupTitle") }}</h2>
        <p>{{ t("setupIntro") }}</p>
        <table class="data facts">
          <tbody>
            <tr>
              <td class="muted">{{ t("setupSource") }}</td>
              <td class="mono selectable url">{{ info.sourceUrl }}</td>
            </tr>
            <tr>
              <td class="muted">{{ t("setupSize") }}</td>
              <td>{{ t("setupSizeValue", { size: formatBytes(info.approxSize, locale) }) }}</td>
            </tr>
            <tr>
              <td class="muted">{{ t("setupDisk") }}</td>
              <td>{{ t("setupDiskValue") }}</td>
            </tr>
            <tr>
              <td class="muted">{{ t("setupLicense") }}</td>
              <td>{{ t("setupLicenseValue") }}</td>
            </tr>
          </tbody>
        </table>
        <p class="hint">{{ t("setupNote") }}</p>

        <div v-if="!allowed" class="notice">
          <b>{{ t("netOffTitle") }}</b>
          <span>{{ t("netOffBody") }}</span>
        </div>

        <div v-if="downloading" class="prog">
          <div class="prog-line">
            <span>{{ phaseLabel }}</span>
            <span class="muted mono">{{ progressText }}</span>
            <span class="spacer" />
            <button class="btn" @click="cancelDownload">{{ t("cancel") }}</button>
          </div>
          <div class="bar" :class="{ indet: fraction < 0 }"><i :style="{ width: fraction < 0 ? '35%' : fraction * 100 + '%' }" /></div>
        </div>
        <div v-else class="opts-row">
          <button class="btn primary" :disabled="!allowed" @click="download">
            {{ info.partialBytes > 0 ? t("resume", { size: formatBytes(info.partialBytes, locale) }) : t("download") }}
          </button>
        </div>
        <p v-if="setupError" class="danger">{{ setupError }}</p>
        <p v-if="notice" class="muted">{{ notice }}</p>
      </div>
    </div>

    <!-- lookup -->
    <div v-else class="lookup">
      <div class="pane left">
        <div class="search">
          <input
            v-model="query"
            type="text"
            :placeholder="t('searchPlaceholder')"
            spellcheck="false"
            autocomplete="off"
            autofocus
            @keydown.enter.prevent="submit"
            @keydown="onKey"
          />
        </div>
        <div class="list">
          <template v-if="query.trim()">
            <div v-if="zhMode && suggestions.length" class="hint head">{{ t("zhResults", { q: query.trim() }) }}</div>
            <button v-for="(s, i) in suggestions" :key="s.word" class="item" :class="{ on: i === active }" @click="open(s.word)">
              <span class="w">{{ s.word }}</span>
              <span v-if="s.collins" class="muted star" :title="t('collins', { n: s.collins })">{{ "★".repeat(s.collins) }}</span>
              <span class="b muted">{{ s.brief }}</span>
            </button>
            <div v-if="!suggestions.length" class="muted pad">{{ t("noResults") }}</div>
          </template>
          <template v-else>
            <p class="hint pad">{{ t("suggestHint", { example: "abandon / 放弃" }) }}</p>
            <div v-if="recent.length" class="hint head">
              {{ t("recent") }} · <a href="#" @click.prevent="recent = []">{{ t("clearRecent") }}</a>
            </div>
            <button v-for="w in recent" :key="w" class="item" @click="open(w)">
              <span class="w">{{ w }}</span>
            </button>
          </template>
        </div>
        <div class="foot hint">
          <span>{{ t("dataInfo", { words: info.words.toLocaleString(locale), size: formatBytes(info.dbSize, locale) }) }}</span>
          <span class="spacer" />
          <template v-if="!confirmDelete">
            <a href="#" @click.prevent="confirmDelete = true">{{ t("deleteData") }}</a>
          </template>
        </div>
        <div v-if="confirmDelete" class="confirm">
          <span>{{ t("deleteConfirm", { size: formatBytes(info.dbSize, locale) }) }}</span>
          <button class="btn" @click="deleteData">{{ t("deleteYes") }}</button>
          <button class="btn" @click="confirmDelete = false">{{ t("cancel") }}</button>
        </div>
      </div>

      <div class="pane entry">
        <div v-if="entry" class="entry-in selectable">
          <div class="title">
            <h2>{{ entry.word }}</h2>
            <span v-if="entry.phonetic" class="ph mono">/{{ entry.phonetic }}/</span>
            <button class="icon-btn" :disabled="!canSpeak" :title="canSpeak ? t('pronounce') : t('noSpeech')" :aria-label="t('pronounce')" @click="speak(entry.word)">🔊</button>
          </div>
          <div class="badges">
            <span v-if="entry.collins" class="badge star" :title="t('collins', { n: entry.collins })">{{ stars(entry.collins) }}</span>
            <span v-if="entry.oxford" class="badge" :title="t('oxfordTip')">{{ t("oxford") }}</span>
            <span v-for="g in tags" :key="g" class="badge tag">{{ tagLabel(g) }}</span>
            <span v-if="entry.frq > 0" class="muted small">{{ t("frequency", { n: entry.frq.toLocaleString(locale) }) }}</span>
          </div>

          <template v-if="zhLines.length">
            <div class="section-title">{{ t("sectionZh") }}</div>
            <p v-for="(l, i) in zhLines" :key="i" class="line">{{ l }}</p>
          </template>
          <template v-if="enLines.length">
            <div class="section-title">{{ t("sectionEn") }}</div>
            <p v-for="(l, i) in enLines" :key="i" class="line en">{{ l }}</p>
          </template>
          <template v-if="forms.length">
            <div class="section-title">{{ t("sectionForms") }}</div>
            <div class="forms">
              <span v-for="f in forms" :key="f.kind + f.form" class="form">
                <span class="muted">{{ formLabel(f.kind) }}</span>
                <a href="#" @click.prevent="open(f.form)">{{ f.form }}</a>
              </span>
            </div>
          </template>
          <template v-if="posParts.length">
            <div class="section-title">{{ t("sectionPos") }}</div>
            <div class="forms">
              <span v-for="p in posParts" :key="p.pos" class="form"
                ><span class="mono">{{ p.pos }}.</span> <span class="muted">{{ p.pct }}%</span></span
              >
            </div>
          </template>
        </div>
        <div v-else-if="missing" class="muted pad">{{ t("notFound", { word: missing }) }}</div>
        <div v-else class="empty muted">{{ t("setupTitle") }}</div>
        <p v-if="notice" class="muted pad">{{ notice }}</p>
      </div>
    </div>
  </div>
</template>

<style scoped>
.banner {
  padding: 8px 12px;
  border-radius: var(--radius);
  background: var(--accent-soft);
  border: 1px solid var(--line);
}
.setup {
  flex: 1;
  overflow: auto;
}
.setup-in {
  max-width: 640px;
  padding: 18px 22px;
  display: flex;
  flex-direction: column;
  gap: 10px;
}
.setup-in h2 {
  margin: 0;
  font-size: 18px;
}
.setup-in p {
  margin: 0;
}
.facts td {
  vertical-align: top;
}
.facts td:first-child {
  width: 110px;
  white-space: nowrap;
}
.url {
  overflow-wrap: anywhere;
  font-size: 12px;
}
.notice {
  display: flex;
  flex-direction: column;
  gap: 2px;
  padding: 8px 12px;
  border-radius: var(--radius);
  background: var(--soft);
  border: 1px solid var(--line);
}
.prog {
  display: flex;
  flex-direction: column;
  gap: 6px;
}
.prog-line {
  display: flex;
  align-items: center;
  gap: 10px;
}
.bar {
  height: 8px;
  border-radius: 4px;
  background: var(--soft);
  overflow: hidden;
}
.bar i {
  display: block;
  height: 100%;
  background: var(--accent);
  transition: width 0.15s;
}
.bar.indet i {
  animation: slide 1.1s ease-in-out infinite alternate;
}
@keyframes slide {
  from {
    margin-left: 0;
  }
  to {
    margin-left: 65%;
  }
}
.lookup {
  flex: 1;
  min-height: 0;
  display: grid;
  grid-template-columns: 330px minmax(0, 1fr);
  gap: 12px;
}
.search {
  padding: 8px;
  border-bottom: 1px solid var(--line);
}
.search input {
  width: 100%;
  padding: 6px 10px;
  font-size: 14px;
}
.list {
  flex: 1;
  min-height: 0;
  overflow: auto;
  padding: 4px;
}
.head {
  padding: 6px 8px 2px;
}
.pad {
  padding: 10px 12px;
}
.item {
  width: 100%;
  display: grid;
  grid-template-columns: auto auto minmax(0, 1fr);
  align-items: baseline;
  gap: 0 8px;
  border: 0;
  background: none;
  text-align: left;
  padding: 5px 8px;
  border-radius: 6px;
}
.item:hover {
  background: var(--soft);
}
.item.on {
  background: var(--accent-soft);
}
.item .w {
  font-weight: 600;
}
.item .b {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  font-size: 12px;
  grid-column: 3;
}
.item .star {
  font-size: 10px;
  grid-column: 2;
}
.foot {
  display: flex;
  gap: 8px;
  padding: 6px 10px;
  border-top: 1px solid var(--line);
}
.confirm {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 6px;
  padding: 6px 10px 8px;
  font-size: 12px;
}
.entry {
  overflow: auto;
}
.entry-in {
  padding: 16px 20px 24px;
}
.title {
  display: flex;
  align-items: baseline;
  gap: 10px;
  flex-wrap: wrap;
}
.title h2 {
  margin: 0;
  font-size: 26px;
  overflow-wrap: anywhere;
}
.ph {
  color: var(--muted);
}
.badges {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 6px;
  margin-top: 8px;
}
.badge {
  font-size: 11px;
  padding: 1px 8px;
  border-radius: 10px;
  background: var(--soft);
  border: 1px solid var(--line);
}
.badge.star {
  letter-spacing: 1px;
  color: var(--accent);
}
.badge.tag {
  background: var(--accent-soft);
  border-color: transparent;
}
.small {
  font-size: 11px;
}
.line {
  margin: 0 0 4px;
  line-height: 1.6;
  overflow-wrap: anywhere;
}
.line.en {
  color: var(--muted);
}
.forms {
  display: flex;
  flex-wrap: wrap;
  gap: 6px 16px;
}
.form {
  display: inline-flex;
  gap: 6px;
}
.form a,
.foot a,
.head a {
  color: var(--accent);
  text-decoration: none;
}
.form a:hover,
.foot a:hover,
.head a:hover {
  text-decoration: underline;
}
.empty {
  padding: 40px;
  text-align: center;
}
</style>
