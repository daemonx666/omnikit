<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from "vue";
import { useToolI18n } from "../../toolkit/i18n";
import { baseName, onFilesDropped, pickFiles, pickSavePath, reveal } from "../../toolkit/files";
import { isInApp } from "../../../stores/settings";
import * as OfficeService from "../../../../bindings/github.com/daemonx666/omnikit/internal/tools/officetools/service";
import type { OfdInfo } from "../../../../bindings/github.com/daemonx666/omnikit/internal/tools/officetools/models";
import messages from "./messages";
import { canvasSize, fitZoom, svgToBlobUrl, svgToJpeg, viewSize } from "./ofd";

const ID = "office.ofd";
const { t } = useToolI18n(messages);
const inApp = isInApp();
const isMac = navigator.platform.toLowerCase().includes("mac");

const info = ref<OfdInfo | null>(null);
const page = ref(0);
const zoom = ref(1);
const fit = ref<"width" | "page" | "custom">("width");
const pageUrl = ref("");
const loading = ref(false);
const error = ref("");
const warn = ref(false);
const exporting = ref(false);
const exportPage = ref(0);
const cancelled = ref(false);
const savedPath = ref("");
const stage = ref<HTMLElement | null>(null);
const box = ref({ w: 800, h: 500 });
const dragging = ref(false);

const size = computed(() => info.value?.sizes?.[page.value] ?? { w: 210, h: 297 });
const shown = computed(() => viewSize(size.value.w, size.value.h, zoom.value));
let renderToken = 0;

function measure() {
  if (stage.value) box.value = { w: stage.value.clientWidth - 32, h: stage.value.clientHeight - 32 };
}
function applyFit() {
  if (fit.value === "custom") return;
  zoom.value = fitZoom(size.value.w, size.value.h, box.value.w, box.value.h, fit.value === "page");
}
let ro: ResizeObserver | null = null;
let off = () => {};
onMounted(() => {
  measure();
  if (stage.value) {
    ro = new ResizeObserver(() => {
      measure();
      applyFit();
    });
    ro.observe(stage.value);
  }
  off = onFilesDropped((p) => {
    const f = p.paths.find((x) => /\.ofd$/i.test(x));
    if (f) void openFile(f);
  });
});
onBeforeUnmount(() => {
  ro?.disconnect();
  off();
  if (pageUrl.value) URL.revokeObjectURL(pageUrl.value);
  if (inApp) void OfficeService.OfdClose();
});
watch([() => page.value, () => info.value], applyFit);

async function choose() {
  const [p] = await pickFiles({ exts: ["ofd"], filterName: "OFD", multiple: false });
  if (p) await openFile(p);
}
async function openFile(path: string) {
  if (!inApp || exporting.value) return;
  error.value = "";
  savedPath.value = "";
  try {
    info.value = await OfficeService.OfdOpen(path);
    page.value = 0;
    fit.value = "width";
    await renderPage();
  } catch (e) {
    info.value = null;
    error.value = t("failed", { err: String((e as Error)?.message ?? e) });
  }
}
async function renderPage() {
  if (!info.value) return;
  const token = ++renderToken;
  loading.value = true;
  try {
    const svg = await OfficeService.OfdPage(page.value);
    if (token !== renderToken) return;
    const url = svgToBlobUrl(svg);
    if (pageUrl.value) URL.revokeObjectURL(pageUrl.value);
    pageUrl.value = url;
    warn.value = ((await OfficeService.OfdWarnings()) ?? []).includes("image");
    error.value = "";
  } catch (e) {
    error.value = t("failed", { err: String((e as Error)?.message ?? e) });
  } finally {
    if (token === renderToken) loading.value = false;
  }
}
function go(delta: number) {
  if (!info.value) return;
  const n = Math.min(info.value.pages - 1, Math.max(0, page.value + delta));
  if (n !== page.value) {
    page.value = n;
    void renderPage();
  }
}
function setZoom(z: number) {
  fit.value = "custom";
  zoom.value = Math.min(4, Math.max(0.25, z));
}

async function exportPdf() {
  if (!info.value || exporting.value) return;
  const name = baseName(info.value.path).replace(/\.ofd$/i, "") + ".pdf";
  const dest = await pickSavePath(name);
  if (!dest) return;
  exporting.value = true;
  cancelled.value = false;
  error.value = "";
  savedPath.value = "";
  try {
    await OfficeService.OfdPdfBegin();
    const total = info.value.pages;
    for (let i = 0; i < total; i++) {
      if (cancelled.value) return;
      exportPage.value = i + 1;
      const svg = await OfficeService.OfdPage(i);
      const sz = info.value.sizes?.[i] ?? { w: 210, h: 297 };
      const px = canvasSize(sz.w, sz.h, 200);
      await OfficeService.OfdPdfAddPage(i, await svgToJpeg(svg, px.w, px.h));
    }
    savedPath.value = await OfficeService.OfdPdfFinish(dest);
  } catch (e) {
    error.value = t("failed", { err: String((e as Error)?.message ?? e) });
  } finally {
    exporting.value = false;
  }
}
</script>

<template>
  <div class="tool-page">
    <div class="opts-row">
      <button class="btn primary" :disabled="!inApp || exporting" @click="choose">{{ t("open") }}</button>
      <template v-if="info">
        <span class="mono name" :title="info.path">{{ info.name }}</span>
        <span class="spacer" />
        <button class="icon-btn" :title="t('prev')" :disabled="page === 0" @click="go(-1)">‹</button>
        <span class="muted pg">{{ t("page", { n: page + 1, total: info.pages }) }}</span>
        <button class="icon-btn" :title="t('next')" :disabled="page >= info.pages - 1" @click="go(1)">›</button>
        <span class="sep" />
        <button class="icon-btn" :title="t('zoomOut')" @click="setZoom(zoom / 1.25)">−</button>
        <span class="muted pg">{{ Math.round(zoom * 100) }}%</span>
        <button class="icon-btn" :title="t('zoomIn')" @click="setZoom(zoom * 1.25)">+</button>
        <div class="seg">
          <button :class="{ on: fit === 'width' }" @click="fit = 'width'; applyFit()">{{ t("fitWidth") }}</button>
          <button :class="{ on: fit === 'page' }" @click="fit = 'page'; applyFit()">{{ t("fitPage") }}</button>
        </div>
        <button v-if="!exporting" class="btn primary" @click="exportPdf">{{ t("export") }}</button>
        <button v-else class="btn" @click="cancelled = true">{{ t("cancel") }}</button>
      </template>
    </div>

    <div
      id="ofd-stage"
      ref="stage"
      class="pane stage"
      :class="{ over: dragging }"
      data-file-drop-target
      @dragenter.prevent="dragging = true"
      @dragleave="dragging = false"
      @drop="dragging = false"
    >
      <template v-if="info && pageUrl">
        <div class="paper" :style="{ width: shown.w + 'px', height: shown.h + 'px' }">
          <img :src="pageUrl" :width="shown.w" :height="shown.h" alt="" draggable="false" />
        </div>
      </template>
      <div v-else class="empty muted">
        <p>{{ t("drop") }}</p>
        <p v-if="!inApp" class="hint">{{ t("needApp") }}</p>
      </div>
      <div v-if="loading" class="busy muted">{{ t("loading") }}</div>
    </div>

    <div class="status">
      <span v-if="exporting" class="muted">{{ t("exporting", { n: exportPage, total: info?.pages ?? 0 }) }}</span>
      <template v-else-if="savedPath">
        <span class="ok">✓ {{ t("saved", { path: savedPath }) }}</span>
        <button class="icon-btn" @click="reveal(savedPath)">{{ isMac ? t("reveal") : t("revealWin") }}</button>
      </template>
      <span v-else-if="error" class="danger">{{ error }}</span>
      <span v-else-if="info" class="muted">{{ t("pages", { n: info.pages, w: Math.round(size.w), h: Math.round(size.h) }) }}</span>
      <span v-if="warn" class="danger">· {{ t("warnImage") }}</span>
      <span class="spacer" />
      <span class="hint note">{{ t("note") }}</span>
    </div>
  </div>
</template>

<style scoped>
.name {
  max-width: 260px;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.pg {
  min-width: 52px;
  text-align: center;
  font-variant-numeric: tabular-nums;
}
.sep {
  width: 1px;
  height: 18px;
  background: var(--line);
  margin: 0 4px;
}
.stage {
  flex: 1;
  min-height: 0;
  overflow: auto;
  padding: 16px;
  background: var(--soft);
  position: relative;
  display: flex;
}
.stage.over {
  outline: 2px dashed var(--accent);
  outline-offset: -6px;
}
.paper {
  margin: auto;
  flex: none;
  background: #fff;
  box-shadow: 0 1px 8px rgba(0, 0, 0, 0.25);
}
.paper img {
  display: block;
  user-select: none;
}
.empty {
  margin: auto;
  text-align: center;
  max-width: 420px;
}
.busy {
  position: absolute;
  top: 10px;
  right: 14px;
  font-size: 12px;
}
.status {
  display: flex;
  align-items: center;
  gap: 8px;
  min-height: 22px;
  font-size: 12px;
}
.note {
  max-width: 560px;
  text-align: right;
  font-size: 11px;
  line-height: 1.3;
}
</style>
