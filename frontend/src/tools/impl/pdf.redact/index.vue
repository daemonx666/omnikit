<script setup lang="ts">
import { computed, onMounted, onUnmounted, reactive, ref } from "vue";
import { isInApp } from "../../../stores/settings";
import { useToolI18n } from "../../toolkit/i18n";
import { usePersisted } from "../../toolkit/persisted";
import { baseName, onFilesDropped, pickFiles, pickSavePath, reveal } from "../../toolkit/files";
import PdfPages from "../pdf.sign/PdfPages.vue";
import { dragBox, isTinyBox, keepInside, moveBox, pointerFraction, type FBox } from "../pdf.sign/boxes";
import { errorKind, errorMessage, openPdf, Pdf, suffixedName, type DocInfo } from "../pdf.sign/pdfdoc";
import messages from "./messages";

const { t } = useToolI18n(messages);
const inApp = isInApp();

// ---- document ----
const doc = ref<DocInfo | null>(null);
const pageSizes = computed(() => (doc.value?.pages ?? []).map((p) => ({ w: p.w, h: p.h })));
const viewer = ref<InstanceType<typeof PdfPages>>();
const current = ref(1);
const zoom = ref(1);
const askPassword = ref<{ path: string; wrong: boolean } | null>(null);
const password = ref("");
const status = ref<{ kind: "ok" | "err" | "busy"; text: string; path?: string } | null>(null);
const dpi = usePersisted("pdf.redact", "dpi", 200);
const strip = usePersisted("pdf.redact", "strip", true);

interface Mark {
  id: string;
  page: number;
  box: FBox;
  source: "manual" | "search";
}
const marks = reactive<Mark[]>([]);
const selected = ref("");
const undo: string[] = [];
let seq = 0;

async function open(path: string, pw = "") {
  status.value = null;
  try {
    const d = await openPdf(path, pw);
    const old = doc.value;
    doc.value = d;
    marks.splice(0);
    undo.length = 0;
    selected.value = "";
    searchInfo.value = "";
    askPassword.value = null;
    password.value = "";
    current.value = 1;
    if (old) void Pdf.ClosePDF(old.id);
  } catch (e) {
    const msg = errorMessage(e);
    const kind = errorKind(msg);
    if (kind === "other") status.value = { kind: "err", text: t("error", { msg: msg.replace(/^Error: /, "") }) };
    else askPassword.value = { path, wrong: kind === "password-wrong" };
  }
}
async function choose() {
  const [p] = await pickFiles({ exts: ["pdf"], multiple: false, filterName: "PDF" });
  if (p) await open(p);
}
function unlock() {
  if (askPassword.value) void open(askPassword.value.path, password.value);
}
const stopDrop = onFilesDropped((p) => {
  if (p.target && p.target !== "pdfredact-drop") return;
  const f = p.paths.find((x) => /\.pdf$/i.test(x));
  if (f) void open(f);
});
function onWindowKey(e: KeyboardEvent) {
  const tag = (e.target as HTMLElement)?.tagName;
  if (tag === "INPUT" || tag === "TEXTAREA" || tag === "SELECT") return;
  if ((e.ctrlKey || e.metaKey) && e.key.toLowerCase() === "z") {
    const id = undo.pop();
    if (id) remove(id, false);
    e.preventDefault();
  }
}
onMounted(() => window.addEventListener("keydown", onWindowKey));
onUnmounted(() => {
  window.removeEventListener("keydown", onWindowKey);
  stopDrop();
  if (doc.value) void Pdf.ClosePDF(doc.value.id);
});

function goto(n: number) {
  if (!doc.value) return;
  const page = Math.min(doc.value.pages!.length, Math.max(1, n));
  current.value = page;
  viewer.value?.scrollToPage(page);
}
const zoomBy = (f: number) => (zoom.value = Math.min(2.5, Math.max(0.5, +(zoom.value * f).toFixed(2))));
const pageCount = computed(() => doc.value?.pages?.length ?? 0);

// ---- boxes ----
function addMark(page: number, box: FBox, source: Mark["source"]) {
  const m: Mark = { id: `m${++seq}`, page, box, source };
  marks.push(m);
  if (source === "manual") {
    undo.push(m.id);
    selected.value = m.id;
  }
  return m;
}
function remove(id: string, forget = true) {
  const i = marks.findIndex((x) => x.id === id);
  if (i >= 0) marks.splice(i, 1);
  if (selected.value === id) selected.value = "";
  if (forget) {
    const u = undo.indexOf(id);
    if (u >= 0) undo.splice(u, 1);
  }
}
const marksOn = (page: number) => marks.filter((m) => m.page === page);
const boxStyle = (b: FBox) => ({ left: b.x * 100 + "%", top: b.y * 100 + "%", width: b.w * 100 + "%", height: b.h * 100 + "%" });
const pagesWithMarks = computed(() => new Set(marks.map((m) => m.page)).size);

// Drawing a new box on a page.
const drawing = reactive<{ page: number; box: FBox } | { page: 0; box: FBox }>({ page: 0, box: { x: 0, y: 0, w: 0, h: 0 } });
function drawStart(e: PointerEvent, page: number) {
  if (e.button !== 0) return;
  const el = viewer.value?.pageEl(page);
  if (!el) return;
  e.preventDefault();
  const rect = el.getBoundingClientRect();
  const s = pointerFraction(e.clientX, e.clientY, rect);
  drawing.page = page;
  drawing.box = { x: s.x, y: s.y, w: 0, h: 0 };
  const move = (ev: PointerEvent) => {
    const p = pointerFraction(ev.clientX, ev.clientY, rect);
    drawing.box = dragBox(s.x, s.y, p.x, p.y);
  };
  const up = () => {
    window.removeEventListener("pointermove", move);
    window.removeEventListener("pointerup", up);
    const size = doc.value!.pages![page - 1];
    if (!isTinyBox(drawing.box, rect.width || size.w, rect.height || size.h)) addMark(page, drawing.box, "manual");
    drawing.page = 0;
  };
  window.addEventListener("pointermove", move);
  window.addEventListener("pointerup", up);
}
function markDrag(e: PointerEvent, m: Mark, mode: "move" | "resize") {
  e.preventDefault();
  e.stopPropagation();
  selected.value = m.id;
  const el = viewer.value?.pageEl(m.page);
  if (!el) return;
  const rect = el.getBoundingClientRect();
  const s = pointerFraction(e.clientX, e.clientY, rect);
  const orig = { ...m.box };
  const move = (ev: PointerEvent) => {
    const p = pointerFraction(ev.clientX, ev.clientY, rect);
    if (mode === "move") m.box = moveBox(orig, p.x - s.x, p.y - s.y);
    else m.box = keepInside({ x: orig.x, y: orig.y, w: Math.max(0.005, Math.min(1 - orig.x, orig.w + p.x - s.x)), h: Math.max(0.005, Math.min(1 - orig.y, orig.h + p.y - s.y)) });
  };
  const up = () => {
    window.removeEventListener("pointermove", move);
    window.removeEventListener("pointerup", up);
  };
  window.addEventListener("pointermove", move);
  window.addEventListener("pointerup", up);
}
function markKey(e: KeyboardEvent, m: Mark) {
  const step = e.shiftKey ? 0.02 : 0.004;
  const arrows: Record<string, [number, number]> = { ArrowLeft: [-step, 0], ArrowRight: [step, 0], ArrowUp: [0, -step], ArrowDown: [0, step] };
  if (arrows[e.key]) m.box = moveBox(m.box, ...arrows[e.key]);
  else if (e.key === "Delete" || e.key === "Backspace") remove(m.id);
  else return;
  e.preventDefault();
}

// ---- search ----
const query = ref("");
const matchCase = ref(false);
const searchInfo = ref("");
const searchFailed = ref(false);
const searching = ref(false);
async function find() {
  if (!doc.value || !query.value.trim()) return;
  searching.value = true;
  searchInfo.value = "";
  searchFailed.value = false;
  try {
    const hits = (await Pdf.FindText(doc.value.id, query.value, matchCase.value)) ?? [];
    for (const m of marks.filter((x) => x.source === "search")) remove(m.id);
    for (const h of hits) addMark(h.page, keepInside({ x: h.x, y: h.y, w: h.w, h: h.h }), "search");
    searchInfo.value = hits.length ? t("found", { n: hits.length, pages: new Set(hits.map((h) => h.page)).size }) : t("notFound", { q: query.value });
    if (hits.length) goto(hits[0].page);
  } catch (e) {
    searchFailed.value = true;
    searchInfo.value = t("error", { msg: errorMessage(e).replace(/^Error: /, "") });
  } finally {
    searching.value = false;
  }
}
function clearSearch() {
  for (const m of marks.filter((x) => x.source === "search")) remove(m.id);
  searchInfo.value = "";
}
const hasSearchMarks = computed(() => marks.some((m) => m.source === "search"));

// ---- save ----
const canSave = computed(() => !!doc.value && (marks.length > 0 || strip.value) && status.value?.kind !== "busy");
async function save() {
  if (!doc.value || !canSave.value) return;
  const path = await pickSavePath(suffixedName(doc.value.name, "-redacted"));
  if (!path) return;
  status.value = { kind: "busy", text: t("saving") };
  try {
    const r = await Pdf.SaveRedacted(
      doc.value.id,
      path,
      marks.map((m) => ({ page: m.page, x: m.box.x, y: m.box.y, w: m.box.w, h: m.box.h })),
      Number(dpi.value),
      strip.value,
    );
    status.value = { kind: "ok", text: t("saved", { name: baseName(r.path) }), path: r.path };
  } catch (e) {
    status.value = { kind: "err", text: t("error", { msg: errorMessage(e).replace(/^Error: /, "") }) };
  }
}
</script>

<template>
  <div class="tool-page rd">
    <div class="opts-row">
      <button class="btn primary" :disabled="!inApp" @click="choose">{{ doc ? t("openAnother") : t("open") }}</button>
      <template v-if="doc">
        <span class="rd-name" :title="doc.path">{{ doc.name }}</span>
        <button class="icon-btn" :title="t('prev')" :aria-label="t('prev')" :disabled="current <= 1" @click="goto(current - 1)">↑</button>
        <span class="muted rd-page">{{ t("pageOf", { n: current, total: pageCount }) }}</span>
        <button class="icon-btn" :title="t('next')" :aria-label="t('next')" :disabled="current >= pageCount" @click="goto(current + 1)">↓</button>
        <button class="icon-btn" :title="t('zoomOut')" :aria-label="t('zoomOut')" @click="zoomBy(1 / 1.2)">−</button>
        <span class="muted">{{ Math.round(zoom * 100) }}%</span>
        <button class="icon-btn" :title="t('zoomIn')" :aria-label="t('zoomIn')" @click="zoomBy(1.2)">+</button>
      </template>
      <span class="spacer" />
      <span v-if="status" class="rd-status" :class="status.kind === 'err' ? 'danger' : status.kind === 'ok' ? 'ok' : 'muted'">{{ status.text }}</span>
      <button v-if="status?.path" class="icon-btn" @click="reveal(status.path)">{{ t("reveal") }}</button>
      <button class="btn primary" :disabled="!canSave" :title="canSave ? '' : t('nothing')" @click="save">{{ t("save") }}</button>
    </div>

    <div class="rd-main">
      <div class="pane rd-view">
        <PdfPages v-if="doc" ref="viewer" :doc-id="doc.id" :pages="pageSizes" :zoom="zoom" @current="current = $event">
          <template #overlay="{ page }">
            <div class="draw-layer" @pointerdown="drawStart($event, page)" />
            <div
              v-for="m in marksOn(page)"
              :id="m.id"
              :key="m.id"
              class="mk"
              :class="[{ sel: selected === m.id }, m.source]"
              :style="boxStyle(m.box)"
              tabindex="0"
              role="img"
              :aria-label="t('boxLabel')"
              @pointerdown="markDrag($event, m, 'move')"
              @focus="selected = m.id"
              @keydown="markKey($event, m)"
            >
              <button class="mk-del" :title="t('remove')" :aria-label="t('remove')" @pointerdown.stop @click.stop="remove(m.id)">×</button>
              <span class="mk-grip" @pointerdown="markDrag($event, m, 'resize')" />
            </div>
            <div v-if="drawing.page === page" class="mk drawing" :style="boxStyle(drawing.box)" />
          </template>
        </PdfPages>
        <div v-else id="pdfredact-drop" class="rd-empty" data-file-drop-target role="button" tabindex="0" @click="choose" @keydown.enter.prevent="choose">
          <span>{{ t("dropHere") }}</span>
          <p v-if="!inApp" class="hint">{{ t("needApp") }}</p>
        </div>
        <form v-if="askPassword" class="rd-pw" @submit.prevent="unlock">
          <span :class="{ danger: askPassword.wrong }">{{ askPassword.wrong ? t("passwordWrong") : t("password") }}</span>
          <input v-model="password" type="password" autocomplete="off" :aria-label="t('passwordLabel')" autofocus />
          <button class="btn primary" type="submit">{{ t("unlock") }}</button>
        </form>
      </div>

      <div class="pane rd-side">
        <div class="rd-scroll">
          <div class="section-title">{{ t("drawTitle") }}</div>
          <p class="hint">{{ t("drawHelp") }}</p>

          <div class="section-title">{{ t("searchTitle") }}</div>
          <form class="rd-search" @submit.prevent="find">
            <input v-model="query" type="text" :placeholder="t('searchPh')" :aria-label="t('searchPh')" :disabled="!doc" />
            <label class="check"><input v-model="matchCase" type="checkbox" /> {{ t("matchCase") }}</label>
            <button class="btn" type="submit" :disabled="!doc || !query.trim() || searching">{{ t("find") }}</button>
          </form>
          <p v-if="searchInfo" class="hint" :class="{ danger: searchFailed }">{{ searchInfo }}</p>
          <p v-if="doc" class="hint">{{ t("noTextLayer") }}</p>
          <button v-if="hasSearchMarks" class="icon-btn" @click="clearSearch">{{ t("clearSearch") }}</button>

          <div class="section-title">{{ t("boxesTitle") }}</div>
          <p v-if="!marks.length" class="hint">{{ t("none") }}</p>
          <template v-else>
            <p class="hint">{{ t("summary", { n: marks.length, pages: pagesWithMarks }) }}</p>
            <button class="icon-btn" @click="marks.splice(0)">{{ t("clearAll") }}</button>
          </template>

          <div class="section-title">{{ t("optionsTitle") }}</div>
          <div class="field">
            <label for="rd-dpi">{{ t("dpi") }}</label>
            <select id="rd-dpi" v-model.number="dpi">
              <option v-for="d in [150, 200, 300, 400]" :key="d" :value="d">{{ d }} DPI</option>
            </select>
            <p class="hint">{{ t("dpiHint") }}</p>
          </div>
          <label class="check rd-strip"><input v-model="strip" type="checkbox" /> {{ t("strip") }}</label>
        </div>
        <p class="rd-note" role="note">{{ t("how") }}</p>
      </div>
    </div>
  </div>
</template>

<style scoped>
.rd-main {
  flex: 1;
  min-height: 0;
  display: grid;
  grid-template-columns: minmax(0, 1fr) 270px;
  gap: 12px;
}
.rd-view {
  position: relative;
  overflow: hidden;
}
.rd-name {
  max-width: 220px;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.rd-page {
  min-width: 90px;
  text-align: center;
  font-variant-numeric: tabular-nums;
}
.rd-status {
  max-width: 260px;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.rd-empty {
  flex: 1;
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: 8px;
  color: var(--muted);
  border: 1.5px dashed var(--line);
  border-radius: var(--radius);
  margin: 12px;
  cursor: pointer;
  text-align: center;
  padding: 16px;
}
.rd-empty:hover,
.rd-empty.file-drop-target-active {
  border-color: var(--accent);
  background: var(--accent-soft);
  color: var(--text);
}
.rd-pw {
  position: absolute;
  left: 50%;
  top: 40%;
  transform: translateX(-50%);
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 10px 12px;
  background: var(--panel);
  border: 1px solid var(--line);
  border-radius: var(--radius);
  box-shadow: 0 4px 16px color-mix(in srgb, var(--text) 20%, transparent);
}
.rd-side {
  overflow: hidden;
}
.rd-scroll {
  flex: 1;
  min-height: 0;
  overflow: auto;
  padding: 10px 12px;
}
.rd-search {
  display: flex;
  flex-direction: column;
  gap: 6px;
  margin-bottom: 6px;
}
.rd-strip {
  align-items: flex-start;
  font-size: 12px;
}
.rd-strip input {
  margin-top: 2px;
}
.rd-note {
  margin: 0;
  padding: 8px 12px;
  border-top: 1px solid var(--line);
  font-size: 11px;
  color: var(--muted);
  background: var(--soft);
  border-radius: 0 0 var(--radius) var(--radius);
}
.draw-layer {
  position: absolute;
  inset: 0;
  cursor: crosshair;
  touch-action: none;
}
.mk {
  position: absolute;
  background: rgb(0 0 0 / 0.78);
  outline: 1px solid transparent;
  cursor: move;
  touch-action: none;
}
.mk.search {
  background: rgb(0 0 0 / 0.62);
}
.mk.drawing {
  background: rgb(0 0 0 / 0.3);
  outline: 1px dashed var(--accent);
  pointer-events: none;
}
.mk.sel,
.mk:focus-visible,
.mk:hover {
  outline: 2px solid var(--accent);
}
.mk-del {
  position: absolute;
  top: -10px;
  right: -10px;
  width: 20px;
  height: 20px;
  border-radius: 50%;
  border: 1px solid var(--line);
  background: var(--panel);
  color: var(--text);
  line-height: 1;
  padding: 0;
  display: none;
}
.mk.sel .mk-del,
.mk:hover .mk-del {
  display: block;
}
.mk-grip {
  position: absolute;
  right: -6px;
  bottom: -6px;
  width: 12px;
  height: 12px;
  background: var(--accent);
  border-radius: 3px;
  cursor: nwse-resize;
  display: none;
}
.mk.sel .mk-grip,
.mk:hover .mk-grip {
  display: block;
}
</style>
