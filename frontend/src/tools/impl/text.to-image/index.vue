<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, ref, shallowRef, watch } from "vue";
import { useToolI18n } from "../../toolkit/i18n";
import { usePersisted } from "../../toolkit/persisted";
import { saveFile } from "../../toolkit/file";
import { takePendingInput } from "../../../stores/handoff";
import messages from "./messages";
import { drawPage, EXPORT_PIXEL_RATIO, layoutFor, THEME_IDS, type RenderSettings, type ThemeId } from "./draw";
import { maxPageHeight, type Layout } from "./layout";
import { canCopyImage, canvasToBlob, copyPng, safeFileName } from "./png";

const ID = "text.to-image";
const { t, locale } = useToolI18n(messages);

const MAX_CHARS = 100_000;
const PRESETS = [750, 1080, 1242];

const text = ref(takePendingInput(ID) ?? "");
const title = ref("");
const footer = usePersisted(ID, "footer", "");
const width = usePersisted(ID, "width", 750);
const fontSize = usePersisted(ID, "fontSize", 32);
const lineHeight = usePersisted(ID, "lineHeight", 1.7);
const padding = usePersisted(ID, "padding", 56);
const theme = usePersisted<ThemeId>(ID, "theme", "light");

const clamp = (v: number, lo: number, hi: number, fallback: number) => (Number.isFinite(v) ? Math.min(hi, Math.max(lo, v)) : fallback);
function setWidth(w: number) {
  const next = clamp(Math.round(w), 320, 4000, width.value);
  const k = next / width.value;
  // keep the proportions when the width changes
  fontSize.value = clamp(Math.round(fontSize.value * k), 12, 200, fontSize.value);
  padding.value = clamp(Math.round(padding.value * k), 0, 400, padding.value);
  width.value = next;
}

const settings = computed<RenderSettings>(() => ({
  width: clamp(width.value, 320, 4000, 750),
  fontSize: clamp(fontSize.value, 12, 200, 32),
  lineHeight: clamp(lineHeight.value, 1, 3, 1.7),
  padding: clamp(padding.value, 0, 400, 56),
  theme: theme.value,
  title: title.value,
  footer: footer.value,
}));

const layout = shallowRef<Layout | null>(null);
const truncated = ref(false);
const rendering = ref(false);
const message = ref("");
const failed = ref(false);
const canvases: (HTMLCanvasElement | null)[] = [];
const measureCanvas = document.createElement("canvas");
let timer: ReturnType<typeof setTimeout> | undefined;
let run = 0;

function currentText() {
  return text.value.length > MAX_CHARS ? text.value.slice(0, MAX_CHARS) : text.value;
}

async function render() {
  const id = ++run;
  const body = currentText();
  truncated.value = text.value.length > MAX_CHARS;
  if (!body.trim() && !title.value.trim()) {
    layout.value = null;
    rendering.value = false;
    return;
  }
  try {
    const ctx = measureCanvas.getContext("2d");
    if (!ctx) throw new Error("Canvas 2D is not available");
    const l = layoutFor(ctx, body, settings.value);
    if (id !== run) return;
    layout.value = l;
    await nextTick();
    // The preview is drawn at 1x to stay light; export renders again at the full pixel ratio.
    l.pages.forEach((p, i) => {
      const c = canvases[i];
      if (c) drawPage(c, p, l.width, settings.value, 1);
    });
    failed.value = false;
  } catch (e) {
    failed.value = true;
    message.value = t("error", { message: e instanceof Error ? e.message : String(e) });
  } finally {
    if (id === run) rendering.value = false;
  }
}
watch(
  [text, title, footer, width, fontSize, lineHeight, padding, theme],
  () => {
    clearTimeout(timer);
    rendering.value = true;
    timer = setTimeout(render, text.value.length > 30000 ? 400 : 120);
  },
  { immediate: true },
);
onBeforeUnmount(() => {
  clearTimeout(timer);
  clearTimeout(flashTimer);
  run++;
});

let flashTimer: ReturnType<typeof setTimeout> | undefined;
function flash(msg: string, isError = false) {
  message.value = msg;
  failed.value = isError;
  clearTimeout(flashTimer);
  flashTimer = setTimeout(() => (message.value = ""), 5000);
}

const pageCount = computed(() => layout.value?.pages.length ?? 0);
const baseName = computed(() => safeFileName(title.value || text.value.split("\n")[0], "text"));

/** Render one page at the export pixel ratio. */
async function exportBlob(index: number): Promise<Blob> {
  const l = layout.value;
  if (!l) throw new Error("Nothing to export");
  const c = document.createElement("canvas");
  drawPage(c, l.pages[index], l.width, settings.value, EXPORT_PIXEL_RATIO);
  const blob = await canvasToBlob(c);
  c.width = c.height = 0; // release the big bitmap
  return blob;
}
async function save(indices: number[]) {
  try {
    let n = 0;
    let last = "";
    for (const i of indices) {
      const name = `${baseName.value}${pageCount.value > 1 ? `-${i + 1}` : ""}.png`;
      const path = await saveFile(name, await exportBlob(i));
      if (!path) break; // cancelled
      n++;
      last = path;
    }
    if (n === 1) flash(t("saved", { path: last }));
    else if (n > 1) flash(t("savedN", { n }));
  } catch (e) {
    flash(t("error", { message: e instanceof Error ? e.message : String(e) }), true);
  }
}
async function copy(index: number) {
  const ok = await copyPng(exportBlob(index));
  flash(ok ? t("copied") : t("copyUnsupported"), !ok);
}

function loadSample() {
  text.value = t("sampleText");
  title.value = t("sampleTitle");
  if (!footer.value) footer.value = t("sampleFooter");
}
const pageHeights = computed(() => layout.value?.pages.map((p) => p.height) ?? []);
const limit = computed(() => maxPageHeight(EXPORT_PIXEL_RATIO));
</script>

<template>
  <div class="tool-page">
    <div class="opts-row">
      <span class="muted">{{ t("width") }}</span>
      <div class="seg">
        <button v-for="w in PRESETS" :key="w" :class="{ on: width === w }" @click="setWidth(w)">{{ w }}</button>
      </div>
      <input class="num" type="number" min="320" max="4000" step="10" :value="width" :title="t('custom')" @change="setWidth(Number(($event.target as HTMLInputElement).value))" />
      <span class="muted">{{ t("fontSize") }}</span>
      <input v-model.number="fontSize" class="num" type="number" min="12" max="200" />
      <span class="muted">{{ t("lineHeight") }}</span>
      <input v-model.number="lineHeight" class="num" type="number" min="1" max="3" step="0.1" />
      <span class="muted">{{ t("padding") }}</span>
      <input v-model.number="padding" class="num" type="number" min="0" max="400" step="4" />
      <span class="muted">{{ t("theme") }}</span>
      <div class="seg">
        <button v-for="id in THEME_IDS" :key="id" :class="{ on: theme === id }" @click="theme = id">{{ t(`theme_${id}` as never) }}</button>
      </div>
    </div>
    <div class="opts-row">
      <input v-model="title" type="text" class="grow" :placeholder="t('titlePlaceholder')" :aria-label="t('title')" />
      <input v-model="footer" type="text" class="grow" :placeholder="t('footerPlaceholder')" :aria-label="t('footer')" />
    </div>

    <div class="grid2">
      <div class="pane">
        <div class="pane-head">
          {{ t("text") }}<span class="spacer" />
          <button class="icon-btn" @click="loadSample">{{ t("sample") }}</button>
          <button class="icon-btn" :disabled="!text && !title" @click="text = ''; title = ''">{{ t("clear") }}</button>
        </div>
        <textarea v-model="text" spellcheck="false" autocomplete="off" :placeholder="t('textPlaceholder')" autofocus />
      </div>
      <div class="pane">
        <div class="pane-head">
          {{ t("preview") }}<span v-if="rendering" class="muted">· {{ t("rendering") }}</span>
          <span class="spacer" />
          <button class="btn" :disabled="!pageCount || !canCopyImage()" :title="canCopyImage() ? '' : t('copyUnsupported')" @click="copy(0)">
            {{ pageCount > 1 ? t("copyImageN", { n: 1 }) : t("copyImage") }}
          </button>
          <button class="btn primary" :disabled="!pageCount" @click="save(Array.from({ length: pageCount }, (_, i) => i))">
            {{ pageCount > 1 ? t("saveAll", { n: pageCount }) : t("savePng") }}
          </button>
        </div>
        <div class="stage">
          <div v-if="!layout" class="empty muted">{{ t("empty") }}</div>
          <figure v-for="(p, i) in layout?.pages ?? []" :key="i" class="page">
            <canvas :ref="(el) => (canvases[i] = el as HTMLCanvasElement | null)" />
            <figcaption>
              <span class="muted">{{ t("page", { i: i + 1, n: pageCount, h: Math.round(pageHeights[i]).toLocaleString(locale) }) }}</span>
              <span class="spacer" />
              <template v-if="pageCount > 1">
                <button class="icon-btn" :disabled="!canCopyImage()" @click="copy(i)">{{ t("copyImage") }}</button>
                <button class="icon-btn" @click="save([i])">{{ t("savePng") }}</button>
              </template>
            </figcaption>
          </figure>
        </div>
      </div>
    </div>
    <div class="foot">
      <span v-if="message" :class="failed ? 'danger' : 'ok'">{{ message }}</span>
      <span v-else-if="layout" class="hint">{{ t("info", { n: pageCount, w: layout.width, r: EXPORT_PIXEL_RATIO }) }}</span>
      <span v-if="pageCount > 1" class="hint">{{ t("splitNote", { max: limit.toLocaleString(locale), n: pageCount }) }}</span>
      <span v-if="layout?.overflow" class="danger hint">{{ t("overflowNote") }}</span>
      <span v-if="truncated" class="danger hint">{{ t("truncatedNote", { n: MAX_CHARS.toLocaleString(locale) }) }}</span>
    </div>
  </div>
</template>

<style scoped>
.num {
  width: 64px;
}
.grow {
  flex: 1;
  min-width: 160px;
}
.grid2 {
  flex: 1;
  min-height: 0;
  display: grid;
  grid-template-columns: minmax(0, 4fr) minmax(0, 5fr);
  gap: 12px;
}
textarea {
  flex: 1;
  min-height: 0;
  margin: 0;
  padding: 10px 12px;
  border: 0;
  background: transparent;
  resize: none;
  outline: none;
  font-size: 13px;
  line-height: 1.6;
  white-space: pre-wrap;
  word-break: break-word;
}
.stage {
  flex: 1;
  min-height: 0;
  overflow: auto;
  padding: 12px;
  background: var(--soft);
  border-radius: 0 0 var(--radius) var(--radius);
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 14px;
}
.empty {
  margin: auto;
}
.page {
  margin: 0;
  width: 100%;
  max-width: 560px;
}
canvas {
  display: block;
  width: 100%;
  height: auto;
  border: 1px solid var(--line);
  border-radius: 4px;
  box-shadow: 0 2px 10px rgba(0, 0, 0, 0.12);
}
figcaption {
  display: flex;
  align-items: center;
  gap: 6px;
  margin-top: 4px;
  font-size: 12px;
}
.foot {
  display: flex;
  flex-wrap: wrap;
  gap: 4px 14px;
  min-height: 18px;
  align-items: center;
}
</style>
