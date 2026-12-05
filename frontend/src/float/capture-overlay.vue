<script setup lang="ts">
// Fullscreen overlay (Windows): shows the frozen screen and lets the user drag a
// region (screenshot) or click a pixel (color picker, with a magnifier).
// Positions go to Go as fractions of this window, so DPI scaling does not matter.
import { computed, onMounted, onUnmounted, ref } from "vue";
import { hideFloat, floatData, onFloatShow } from "../tools/toolkit/desktop";
import { readFileBytes } from "../tools/toolkit/files";
import { useToolI18n } from "../tools/toolkit/i18n";
import * as api from "../tools/impl/utilities.screenshot/api";
import { loupePlacement, loupeSource, rectBetween, selectionPixels, toFractions, toHexRgb, type Rect } from "../tools/impl/utilities.screenshot/capture";
import messages from "../tools/impl/utilities.screenshot/messages";

interface Data {
  id: string;
  mode: "region" | "pick";
  path: string;
  width: number;
  height: number;
}
const NAME = "capture-overlay";
const { t } = useToolI18n(messages);
const data = ref<Data | null>(null);
const imgUrl = ref("");
const ready = ref(false);
const root = ref<HTMLElement | null>(null);
const loupeEl = ref<HTMLCanvasElement | null>(null);
const mouse = ref<{ x: number; y: number } | null>(null);
const drag = ref<{ x0: number; y0: number; x1: number; y1: number; down: boolean } | null>(null);
const hex = ref("");
const LOUPE_N = 11;
const CELL = 11;
const LOUPE = LOUPE_N * CELL;
let pixels: HTMLCanvasElement | null = null; // the frozen image, read back for the loupe

function box(): { W: number; H: number } {
  return { W: root.value?.clientWidth ?? window.innerWidth, H: root.value?.clientHeight ?? window.innerHeight };
}
async function load(d: Data | null) {
  data.value = d;
  ready.value = false;
  drag.value = null;
  mouse.value = null;
  hex.value = "";
  if (imgUrl.value) URL.revokeObjectURL(imgUrl.value);
  imgUrl.value = "";
  pixels = null;
  if (!d) return;
  try {
    const bytes = await readFileBytes(d.path);
    const blob = new Blob([bytes as BlobPart], { type: "image/png" });
    imgUrl.value = URL.createObjectURL(blob);
    if (d.mode === "pick") {
      const bmp = await createImageBitmap(blob);
      const c = document.createElement("canvas");
      c.width = bmp.width;
      c.height = bmp.height;
      c.getContext("2d", { willReadFrequently: true })!.drawImage(bmp, 0, 0);
      bmp.close?.();
      pixels = c;
    }
    ready.value = true;
    root.value?.focus();
  } catch {
    await cancel();
  }
}

const sel = computed<Rect | null>(() => {
  const d = drag.value;
  return d ? rectBetween(d.x0, d.y0, d.x1, d.y1) : null;
});
const selStyle = computed(() => {
  const r = sel.value;
  return r ? { left: `${r.x}px`, top: `${r.y}px`, width: `${r.w}px`, height: `${r.h}px` } : {};
});
const sizeLabel = computed(() => {
  const r = sel.value;
  const d = data.value;
  if (!r || !d) return "";
  const { W, H } = box();
  const s = selectionPixels(r, W, H, d.width, d.height);
  return t("ovSize", { w: s.w, h: s.h });
});
const labelStyle = computed(() => {
  const r = sel.value;
  if (!r) return {};
  return { left: `${r.x}px`, top: `${r.y > 26 ? r.y - 24 : r.y + r.h + 4}px` };
});
const loupeStyle = computed(() => {
  const m = mouse.value;
  if (!m) return { display: "none" };
  const { W, H } = box();
  const p = loupePlacement(m.x, m.y, W, H, LOUPE + 2, 20);
  return { left: `${p.left}px`, top: `${p.top + 0}px` };
});

function drawLoupe() {
  const m = mouse.value;
  const c = loupeEl.value;
  const d = data.value;
  if (!m || !c || !d || !pixels) return;
  const { W, H } = box();
  const src = loupeSource(m.x / W, m.y / H, d.width, d.height, LOUPE_N);
  const ctx = c.getContext("2d")!;
  ctx.imageSmoothingEnabled = false;
  ctx.fillStyle = "#808080";
  ctx.fillRect(0, 0, LOUPE, LOUPE);
  ctx.drawImage(pixels, src.x, src.y, src.n, src.n, 0, 0, LOUPE, LOUPE);
  const mid = Math.floor(LOUPE_N / 2) * CELL;
  ctx.lineWidth = 1;
  ctx.strokeStyle = "#000";
  ctx.strokeRect(mid + 0.5, mid + 0.5, CELL - 1, CELL - 1);
  ctx.strokeStyle = "#fff";
  ctx.strokeRect(mid - 0.5, mid - 0.5, CELL + 1, CELL + 1);
  const px = pixels.getContext("2d", { willReadFrequently: true })!.getImageData(src.cx, src.cy, 1, 1).data;
  hex.value = toHexRgb(px[0], px[1], px[2]);
}

function onMove(e: PointerEvent) {
  mouse.value = { x: e.clientX, y: e.clientY };
  if (drag.value?.down) drag.value = { ...drag.value, x1: e.clientX, y1: e.clientY };
  if (data.value?.mode === "pick") drawLoupe();
}
function onDown(e: PointerEvent) {
  if (e.button === 2) {
    void cancel();
    return;
  }
  if (e.button !== 0 || !data.value) return;
  if (data.value.mode === "pick") {
    void pick(e.clientX, e.clientY);
    return;
  }
  (e.currentTarget as HTMLElement).setPointerCapture?.(e.pointerId);
  drag.value = { x0: e.clientX, y0: e.clientY, x1: e.clientX, y1: e.clientY, down: true };
}
function onUp() {
  if (drag.value) drag.value = { ...drag.value, down: false };
}
async function pick(x: number, y: number) {
  const d = data.value;
  if (!d) return;
  const { W, H } = box();
  await finish(() => api.overlayPick(d.id, x / W, y / H));
}
async function confirm() {
  const d = data.value;
  const r = sel.value;
  if (!d || d.mode !== "region" || !r || r.w < 2 || r.h < 2) return;
  const { W, H } = box();
  const [a, b, c, e] = toFractions(r, W, H);
  await finish(() => api.overlayRegion(d.id, a, b, c, e));
}
async function finish(send: () => Promise<void>) {
  try {
    await send();
  } catch {
    await hideFloat(NAME);
  }
}
async function cancel() {
  const d = data.value;
  if (d) await api.overlayCancel(d.id).catch(() => {});
  await hideFloat(NAME);
}
function onKey(e: KeyboardEvent) {
  if (e.key === "Escape") {
    e.preventDefault();
    void cancel();
  } else if (e.key === "Enter") {
    e.preventDefault();
    if (data.value?.mode === "pick" && mouse.value) void pick(mouse.value.x, mouse.value.y);
    else void confirm();
  }
}
let off = () => {};
onMounted(async () => {
  window.addEventListener("keydown", onKey, true);
  off = onFloatShow<Data>(NAME, (d) => void load(d));
  await load(await floatData<Data>(NAME));
});
onUnmounted(() => {
  off();
  window.removeEventListener("keydown", onKey, true);
  if (imgUrl.value) URL.revokeObjectURL(imgUrl.value);
});
</script>

<template>
  <div
    ref="root"
    class="ov"
    :class="data?.mode"
    tabindex="0"
    @pointermove="onMove"
    @pointerdown="onDown"
    @pointerup="onUp"
    @dblclick="confirm"
    @contextmenu.prevent
  >
    <img v-if="imgUrl" :src="imgUrl" class="frozen" draggable="false" alt="" />
    <div v-if="!ready" class="loading">{{ t("ovLoading") }}</div>
    <template v-if="ready && data?.mode === 'region'">
      <div v-if="!sel" class="dim" />
      <template v-else>
        <div class="sel" :style="selStyle" />
        <div class="size" :style="labelStyle">{{ sizeLabel }}</div>
      </template>
      <div v-if="!sel" class="hint">{{ t("ovRegion") }}</div>
    </template>
    <template v-if="ready && data?.mode === 'pick'">
      <div class="loupe" :style="loupeStyle">
        <canvas ref="loupeEl" :width="LOUPE" :height="LOUPE" />
        <div class="hex">{{ hex }}</div>
      </div>
      <div class="hint">{{ t("ovPick") }}</div>
    </template>
  </div>
</template>

<style scoped>
.ov {
  position: fixed;
  inset: 0;
  overflow: hidden;
  background: #000;
  outline: none;
  user-select: none;
  cursor: crosshair;
}
.frozen {
  position: absolute;
  inset: 0;
  width: 100%;
  height: 100%;
  pointer-events: none;
}
.dim {
  position: absolute;
  inset: 0;
  background: rgb(0 0 0 / 0.3);
  pointer-events: none;
}
.sel {
  position: absolute;
  border: 1.5px solid #3b82f6;
  box-shadow: 0 0 0 9999px rgb(0 0 0 / 0.4);
  pointer-events: none;
}
.size,
.hint,
.loading,
.hex {
  font: 12px/1.2 var(--mono, ui-monospace, monospace);
  color: #fff;
  background: rgb(0 0 0 / 0.72);
  padding: 4px 8px;
  border-radius: 4px;
  pointer-events: none;
}
.size {
  position: absolute;
  white-space: nowrap;
}
.hint {
  position: absolute;
  left: 50%;
  top: 24px;
  transform: translateX(-50%);
  font-family: inherit;
}
.loading {
  position: absolute;
  left: 50%;
  top: 50%;
  transform: translate(-50%, -50%);
}
.loupe {
  position: absolute;
  pointer-events: none;
  border: 1px solid #fff;
  box-shadow: 0 2px 12px rgb(0 0 0 / 0.6);
  background: #000;
}
.loupe canvas {
  display: block;
}
.hex {
  border-radius: 0;
  text-align: center;
}
</style>
