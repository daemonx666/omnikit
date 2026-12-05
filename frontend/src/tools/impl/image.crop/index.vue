<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, ref } from "vue";
import { isInApp } from "../../../stores/settings";
import { baseName, onFilesDropped, pickFiles, readFileBytes } from "../../toolkit/files";
import { saveFile } from "../../toolkit/file";
import { useToolI18n } from "../../toolkit/i18n";
import { usePersisted } from "../../toolkit/persisted";
import messages from "./messages";
import {
  clampRect,
  fitRatioRect,
  formatFor,
  fullRect,
  mimeOf,
  moveRect,
  outName,
  parseRatio,
  resizeRect,
  setHeight,
  setWidth,
  type Handle,
  type OutFormat,
  type Rect,
} from "./crop";

const ID = "image.crop";
const EXTS = ["png", "jpg", "jpeg", "webp", "gif", "bmp", "avif"];
const PRESETS = ["free", "1:1", "4:3", "16:9", "3:2", "9:16"] as const;
const { t } = useToolI18n(messages);

const prefs = usePersisted(ID, "opts", { preset: "free" as string, custom: "", format: "same" as "same" | OutFormat, quality: 92 });

const stageEl = ref<HTMLElement | null>(null);
const canvasEl = ref<HTMLCanvasElement | null>(null);
const fileInput = ref<HTMLInputElement | null>(null);
const name = ref("");
const status = ref("");
const statusKind = ref<"ok" | "danger" | "">("");
const loaded = ref(false);
const W = ref(0);
const H = ref(0);
const sel = ref<Rect>({ x: 0, y: 0, w: 0, h: 0 });
const scale = ref(1);
let work: HTMLCanvasElement | null = null;
let hadAlpha = false;

const ratio = computed(() => (prefs.value.preset === "custom" ? parseRatio(prefs.value.custom) : prefs.value.preset === "free" ? null : parseRatio(prefs.value.preset)));
const outFormat = computed<OutFormat>(() => (prefs.value.format === "same" ? formatFor(name.value) : prefs.value.format));

// ---- loading -------------------------------------------------------------
async function loadBlob(blob: Blob, fileName: string) {
  status.value = "";
  try {
    const bmp = await createImageBitmap(blob);
    const c = document.createElement("canvas");
    c.width = bmp.width;
    c.height = bmp.height;
    const ctx = c.getContext("2d")!;
    ctx.drawImage(bmp, 0, 0);
    bmp.close?.();
    hadAlpha = blob.type !== "image/jpeg" && blob.type !== "image/bmp";
    work = c;
    name.value = fileName;
    loaded.value = true;
    W.value = c.width;
    H.value = c.height;
    sel.value = fullRect(c.width, c.height);
    await nextTick();
    refit();
    draw();
    applyPreset();
  } catch (e) {
    status.value = t("loadFailed", { msg: e instanceof Error ? e.message : String(e) });
    statusKind.value = "danger";
  }
}
const MIME: Record<string, string> = { png: "image/png", jpg: "image/jpeg", jpeg: "image/jpeg", webp: "image/webp", gif: "image/gif", bmp: "image/bmp", avif: "image/avif" };
async function openPath(path: string) {
  try {
    const bytes = await readFileBytes(path);
    const ext = path.split(".").pop()?.toLowerCase() ?? "";
    await loadBlob(new Blob([bytes as BlobPart], { type: MIME[ext] ?? "" }), baseName(path));
  } catch (e) {
    status.value = t("loadFailed", { msg: e instanceof Error ? e.message : String(e) });
    statusKind.value = "danger";
  }
}
async function choose() {
  if (isInApp()) {
    const [p] = await pickFiles({ exts: EXTS, multiple: false, filterName: "Images" });
    if (p) await openPath(p);
  } else {
    fileInput.value?.click();
  }
}
async function onInput(e: Event) {
  const f = (e.target as HTMLInputElement).files?.[0];
  (e.target as HTMLInputElement).value = "";
  if (f) await loadBlob(f, f.name);
}
async function onDomDrop(e: DragEvent) {
  const f = e.dataTransfer?.files?.[0];
  if (f && !isInApp()) await loadBlob(f, f.name);
}
let unDrop: () => void = () => {};

// ---- drawing -------------------------------------------------------------
function draw() {
  const c = canvasEl.value;
  if (!c || !work) return;
  c.width = work.width;
  c.height = work.height;
  c.getContext("2d")!.drawImage(work, 0, 0);
}
function refit() {
  const s = stageEl.value;
  if (!s || !W.value) return;
  const pad = 24;
  const k = Math.min((s.clientWidth - pad) / W.value, (s.clientHeight - pad) / H.value, 2);
  scale.value = Math.max(0.02, k);
}
let ro: ResizeObserver | null = null;
onMounted(() => {
  ro = new ResizeObserver(refit);
  if (stageEl.value) ro.observe(stageEl.value);
  unDrop = onFilesDropped((p) => {
    if (p.target === "crop-stage" && p.paths[0]) void openPath(p.paths[0]);
  });
});
onBeforeUnmount(() => {
  ro?.disconnect();
  unDrop();
});

// ---- selection interaction -----------------------------------------------
type Drag = { mode: "move" | Handle; x: number; y: number; start: Rect };
let drag: Drag | null = null;
function down(e: PointerEvent, mode: "move" | Handle) {
  e.preventDefault();
  e.stopPropagation();
  (e.currentTarget as HTMLElement).setPointerCapture(e.pointerId);
  drag = { mode, x: e.clientX, y: e.clientY, start: { ...sel.value } };
}
function bgDown(e: PointerEvent) {
  // Drag on the picture outside the selection: start a new one from this point.
  const wrap = (e.currentTarget as HTMLElement).getBoundingClientRect();
  const px = (e.clientX - wrap.left) / scale.value;
  const py = (e.clientY - wrap.top) / scale.value;
  sel.value = clampRect({ x: px, y: py, w: 4, h: 4 }, W.value, H.value, 4);
  (e.currentTarget as HTMLElement).setPointerCapture(e.pointerId);
  drag = { mode: "se", x: e.clientX, y: e.clientY, start: { ...sel.value } };
}
function move(e: PointerEvent) {
  if (!drag) return;
  const dx = (e.clientX - drag.x) / scale.value;
  const dy = (e.clientY - drag.y) / scale.value;
  sel.value = drag.mode === "move" ? moveRect(drag.start, dx, dy, W.value, H.value) : resizeRect(drag.start, drag.mode, dx, dy, W.value, H.value, ratio.value);
}
function up() {
  drag = null;
}
const HANDLES: Handle[] = ["nw", "n", "ne", "e", "se", "s", "sw", "w"];

// ---- presets and numeric fields -----------------------------------------
function applyPreset() {
  if (!loaded.value) return;
  const r = ratio.value;
  sel.value = r ? fitRatioRect(W.value, H.value, r) : fullRect(W.value, H.value);
}
function pick(p: string) {
  prefs.value.preset = p;
  applyPreset();
}
function onCustom() {
  prefs.value.preset = "custom";
  if (ratio.value) applyPreset();
}
function field(k: "x" | "y" | "w" | "h", v: number) {
  if (!Number.isFinite(v)) return;
  const r = sel.value;
  if (k === "w") sel.value = setWidth(r, v, W.value, H.value, ratio.value);
  else if (k === "h") sel.value = setHeight(r, v, W.value, H.value, ratio.value);
  else sel.value = clampRect({ ...r, [k]: v }, W.value, H.value);
}

// ---- rotate / flip ------------------------------------------------------
function transform(kind: "left" | "right" | "h" | "v") {
  if (!work) return;
  const turn = kind === "left" || kind === "right";
  const c = document.createElement("canvas");
  c.width = turn ? work.height : work.width;
  c.height = turn ? work.width : work.height;
  const ctx = c.getContext("2d")!;
  if (kind === "right") ctx.setTransform(0, 1, -1, 0, c.width, 0);
  else if (kind === "left") ctx.setTransform(0, -1, 1, 0, 0, c.height);
  else if (kind === "h") ctx.setTransform(-1, 0, 0, 1, c.width, 0);
  else ctx.setTransform(1, 0, 0, -1, 0, c.height);
  ctx.drawImage(work, 0, 0);
  work = c;
  W.value = c.width;
  H.value = c.height;
  draw();
  refit();
  applyPreset();
}

// ---- export ----------------------------------------------------------------
async function save() {
  if (!work) return;
  const r = sel.value;
  const out = document.createElement("canvas");
  out.width = r.w;
  out.height = r.h;
  const ctx = out.getContext("2d")!;
  const f = outFormat.value;
  if (f === "jpeg" || !hadAlpha) {
    ctx.fillStyle = "#fff";
    ctx.fillRect(0, 0, r.w, r.h);
  }
  ctx.drawImage(work, r.x, r.y, r.w, r.h, 0, 0, r.w, r.h);
  const blob = await new Promise<Blob | null>((res) => out.toBlob(res, mimeOf(f), prefs.value.quality / 100));
  if (!blob) {
    status.value = t("saveFailed", { msg: "toBlob" });
    statusKind.value = "danger";
    return;
  }
  try {
    const path = await saveFile(outName(name.value, f), blob);
    if (path) {
      status.value = t("saved", { path });
      statusKind.value = "ok";
    }
  } catch (e) {
    status.value = t("saveFailed", { msg: e instanceof Error ? e.message : String(e) });
    statusKind.value = "danger";
  }
}

const boxStyle = computed(() => ({ width: `${W.value * scale.value}px`, height: `${H.value * scale.value}px` }));
const selStyle = computed(() => ({
  left: `${sel.value.x * scale.value}px`,
  top: `${sel.value.y * scale.value}px`,
  width: `${sel.value.w * scale.value}px`,
  height: `${sel.value.h * scale.value}px`,
}));
</script>

<template>
  <div class="calc">
    <div class="pane side">
      <div class="field">
        <button class="btn primary" @click="choose">{{ t("open") }}</button>
        <input ref="fileInput" type="file" hidden :accept="EXTS.map((e) => '.' + e).join(',')" @change="onInput" />
      </div>
      <template v-if="loaded">
        <div class="field">
          <span class="label">{{ t("aspect") }}</span>
          <div class="chips">
            <button v-for="p in PRESETS" :key="p" class="chip" :class="{ on: prefs.preset === p }" @click="pick(p)">{{ p === "free" ? t("free") : p }}</button>
            <button class="chip" :class="{ on: prefs.preset === 'custom' }" @click="pick('custom')">{{ t("custom") }}</button>
          </div>
          <input v-if="prefs.preset === 'custom'" v-model="prefs.custom" type="text" :placeholder="t('customPh')" :aria-label="t('custom')" @input="onCustom" />
        </div>
        <div class="field">
          <span class="label">{{ t("position") }}</span>
          <div class="nums">
            <label v-for="k in ['x', 'y', 'w', 'h'] as const" :key="k">
              <span>{{ t(k) }}</span>
              <input type="number" :value="sel[k]" min="0" step="1" @change="field(k, Number(($event.target as HTMLInputElement).value))" />
            </label>
          </div>
        </div>
        <div class="field">
          <div class="rowbtns">
            <button class="btn" :title="t('rotateLeft')" :aria-label="t('rotateLeft')" @click="transform('left')">↺</button>
            <button class="btn" :title="t('rotateRight')" :aria-label="t('rotateRight')" @click="transform('right')">↻</button>
            <button class="btn" :title="t('flipH')" :aria-label="t('flipH')" @click="transform('h')">⇋</button>
            <button class="btn" :title="t('flipV')" :aria-label="t('flipV')" @click="transform('v')">⇅</button>
            <button class="btn" @click="applyPreset">{{ t("reset") }}</button>
          </div>
        </div>
        <div class="field">
          <label for="cr-f">{{ t("format") }}</label>
          <select id="cr-f" v-model="prefs.format">
            <option value="same">{{ t("same") }}</option>
            <option value="png">PNG</option>
            <option value="jpeg">JPEG</option>
            <option value="webp">WebP</option>
          </select>
        </div>
        <div v-if="outFormat !== 'png'" class="field">
          <label for="cr-q">{{ t("quality", { n: prefs.quality }) }}</label>
          <input id="cr-q" v-model.number="prefs.quality" type="range" min="1" max="100" />
        </div>
        <button class="btn primary" :disabled="!sel.w" @click="save">{{ t("save") }}</button>
      </template>
      <p v-if="status" class="hint status" :class="statusKind">{{ status }}</p>
      <p class="hint">{{ t("hint") }}</p>
    </div>
    <div class="pane stage-pane">
      <div v-if="loaded" class="pane-head">
        <span class="mono">{{ name }}</span>
        <span class="spacer" />
        <span class="muted">{{ t("selection", { w: sel.w.toLocaleString(), h: sel.h.toLocaleString(), W: W.toLocaleString(), H: H.toLocaleString() }) }}</span>
      </div>
      <div id="crop-stage" ref="stageEl" class="stage" data-file-drop-target @dragover.prevent @drop.prevent="onDomDrop">
        <div v-if="!loaded" class="empty">
          <p>{{ t("dropHere") }}</p>
          <p class="hint">{{ t("formats") }}</p>
        </div>
        <div v-show="loaded" class="wrap" :style="boxStyle" @pointerdown="bgDown" @pointermove="move" @pointerup="up" @pointercancel="up">
          <canvas ref="canvasEl" class="cv" />
          <div class="sel" :style="selStyle" @pointerdown="down($event, 'move')" @pointermove="move" @pointerup="up" @pointercancel="up">
            <i class="gl v1" /><i class="gl v2" /><i class="gl h1" /><i class="gl h2" />
            <span v-for="h in HANDLES" :key="h" class="hd" :class="'hd-' + h" @pointerdown="down($event, h)" />
          </div>
        </div>
      </div>
    </div>
  </div>
</template>

<style scoped>
.side {
  display: flex;
  flex-direction: column;
}
.stage-pane {
  display: flex;
  flex-direction: column;
  padding: 0 !important;
  min-width: 0;
}
.stage {
  flex: 1;
  min-height: 0;
  display: flex;
  align-items: center;
  justify-content: center;
  overflow: hidden;
  background: var(--soft);
}
.empty {
  text-align: center;
  color: var(--muted);
}
.wrap {
  position: relative;
  flex: none;
  touch-action: none;
  cursor: crosshair;
  user-select: none;
}
.cv {
  display: block;
  width: 100%;
  height: 100%;
}
.sel {
  position: absolute;
  box-shadow: 0 0 0 9999px rgba(0, 0, 0, 0.5);
  outline: 1.5px solid #fff;
  cursor: move;
}
.gl {
  position: absolute;
  background: rgba(255, 255, 255, 0.45);
  pointer-events: none;
}
.v1,
.v2 {
  top: 0;
  bottom: 0;
  width: 1px;
}
.h1,
.h2 {
  left: 0;
  right: 0;
  height: 1px;
}
.v1 {
  left: 33.33%;
}
.v2 {
  left: 66.66%;
}
.h1 {
  top: 33.33%;
}
.h2 {
  top: 66.66%;
}
.hd {
  position: absolute;
  width: 12px;
  height: 12px;
  margin: -6px 0 0 -6px;
  background: #fff;
  border: 1.5px solid var(--accent);
  border-radius: 3px;
}
.hd-nw { left: 0; top: 0; cursor: nwse-resize; }
.hd-n { left: 50%; top: 0; cursor: ns-resize; }
.hd-ne { left: 100%; top: 0; cursor: nesw-resize; }
.hd-e { left: 100%; top: 50%; cursor: ew-resize; }
.hd-se { left: 100%; top: 100%; cursor: nwse-resize; }
.hd-s { left: 50%; top: 100%; cursor: ns-resize; }
.hd-sw { left: 0; top: 100%; cursor: nesw-resize; }
.hd-w { left: 0; top: 50%; cursor: ew-resize; }
.chips {
  display: flex;
  flex-wrap: wrap;
  gap: 4px;
}
.chip {
  border: 1px solid var(--line);
  background: var(--panel);
  border-radius: 6px;
  padding: 2px 8px;
}
.chip.on {
  background: var(--accent);
  color: var(--accent-text);
  border-color: var(--accent);
}
.nums {
  display: grid;
  grid-template-columns: 1fr 1fr;
  gap: 6px;
}
.nums label {
  display: flex;
  align-items: center;
  gap: 6px;
  color: var(--muted);
  font-size: 12px;
}
.nums input {
  width: 100%;
  min-width: 0;
}
.rowbtns {
  display: flex;
  flex-wrap: wrap;
  gap: 6px;
}
input[type="range"] {
  width: 100%;
  accent-color: var(--accent);
}
.status {
  margin: 8px 0;
  overflow-wrap: anywhere;
}
</style>
