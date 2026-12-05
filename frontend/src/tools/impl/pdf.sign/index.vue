<script setup lang="ts">
import { computed, nextTick, onMounted, onUnmounted, reactive, ref, watch } from "vue";
import { isInApp } from "../../../stores/settings";
import { useToolI18n } from "../../toolkit/i18n";
import { baseName, onFilesDropped, pickFiles, pickSavePath, reveal } from "../../toolkit/files";
import PdfPages from "./PdfPages.vue";
import { defaultImageBox, moveBox, pointerFraction, resizeKeepAspect, type FBox } from "./boxes";
import { errorKind, errorMessage, openPdf, Pdf, suffixedName, type DocInfo } from "./pdfdoc";
import { PEN_COLORS, SIGNATURE_FONTS, textPicture, todayISO, trimCanvas, type Picture } from "./signature";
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

async function open(path: string, pw = "") {
  status.value = null;
  try {
    const d = await openPdf(path, pw);
    const old = doc.value;
    doc.value = d;
    items.splice(0);
    selected.value = "";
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
  if (p.target && p.target !== "pdfsign-drop") return;
  const f = p.paths.find((x) => /\.pdf$/i.test(x));
  if (f) void open(f);
});
onUnmounted(() => {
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

// ---- signature builder ----
type Tab = "draw" | "type" | "image";
const tab = ref<Tab>("draw");
const canvas = ref<HTMLCanvasElement>();
const pen = ref<string>(PEN_COLORS[0]);
const drawPic = ref<Picture | null>(null);
const typeText = ref("");
const fontId = ref<(typeof SIGNATURE_FONTS)[number]["id"]>("script");
const typeColor = ref<string>(PEN_COLORS[1]);
const typePic = ref<Picture | null>(null);
const imagePic = ref<Picture | null>(null);
const imageErr = ref("");
const sig = computed(() => ({ draw: drawPic.value, type: typePic.value, image: imagePic.value })[tab.value]);

watch([typeText, fontId, typeColor], () => {
  const font = SIGNATURE_FONTS.find((f) => f.id === fontId.value)!;
  typePic.value = textPicture(typeText.value, font.css, typeColor.value, 110);
});

let drawing = false;
let last: { x: number; y: number } | null = null;
function canvasPoint(e: PointerEvent) {
  const c = canvas.value!;
  const r = c.getBoundingClientRect();
  return { x: ((e.clientX - r.left) / r.width) * c.width, y: ((e.clientY - r.top) / r.height) * c.height };
}
function penDown(e: PointerEvent) {
  if (!canvas.value) return;
  drawing = true;
  canvas.value.setPointerCapture(e.pointerId);
  last = canvasPoint(e);
  const ctx = canvas.value.getContext("2d")!;
  ctx.fillStyle = pen.value;
  ctx.beginPath();
  ctx.arc(last.x, last.y, 2.6, 0, Math.PI * 2);
  ctx.fill();
}
function penMove(e: PointerEvent) {
  if (!drawing || !canvas.value || !last) return;
  const p = canvasPoint(e);
  const ctx = canvas.value.getContext("2d")!;
  ctx.strokeStyle = pen.value;
  ctx.lineWidth = 5;
  ctx.lineCap = "round";
  ctx.lineJoin = "round";
  ctx.beginPath();
  ctx.moveTo(last.x, last.y);
  ctx.quadraticCurveTo(last.x, last.y, (last.x + p.x) / 2, (last.y + p.y) / 2);
  ctx.stroke();
  last = p;
}
function penUp() {
  if (!drawing || !canvas.value) return;
  drawing = false;
  last = null;
  drawPic.value = trimCanvas(canvas.value, 6);
}
function clearCanvas() {
  const c = canvas.value;
  if (c) c.getContext("2d")!.clearRect(0, 0, c.width, c.height);
  drawPic.value = null;
}
async function chooseImage() {
  imageErr.value = "";
  const [p] = await pickFiles({ exts: ["png", "jpg", "jpeg", "webp", "gif", "bmp"], multiple: false, filterName: "Image" });
  if (!p) return;
  try {
    const url = await Pdf.ImageDataURL(p, 1200);
    const img = new Image();
    img.src = url;
    await img.decode();
    imagePic.value = { dataUrl: url, w: img.naturalWidth, h: img.naturalHeight };
  } catch {
    imageErr.value = t("imageError");
  }
}

// ---- date stamp ----
const dateText = ref(todayISO());
function datePicture(): Picture | null {
  return textPicture(dateText.value, `system-ui, "PingFang SC", "Microsoft YaHei", sans-serif`, "#111111", 72);
}

// ---- placed items ----
interface Item {
  id: string;
  page: number;
  kind: "sig" | "date";
  box: FBox;
  pic: Picture;
}
const items = reactive<Item[]>([]);
const selected = ref("");
let seq = 0;

function pageAspect(page: number) {
  const p = doc.value?.pages?.[page - 1];
  return p ? p.w / p.h : 0.7;
}
function place(pic: Picture | null, kind: Item["kind"]) {
  if (!doc.value || !pic) return;
  const page = current.value;
  const box = defaultImageBox(pic.w / pic.h, pageAspect(page), kind === "date" ? 0.2 : 0.3);
  const it: Item = { id: `i${++seq}`, page, kind, box, pic };
  items.push(it);
  selected.value = it.id;
  void nextTick(() => document.getElementById(it.id)?.focus());
}
function remove(id: string) {
  const i = items.findIndex((x) => x.id === id);
  if (i >= 0) items.splice(i, 1);
  if (selected.value === id) selected.value = "";
}
function aspectOf(it: Item) {
  return it.pic.w / it.pic.h;
}
function startDrag(e: PointerEvent, it: Item, mode: "move" | "resize") {
  e.preventDefault();
  e.stopPropagation();
  selected.value = it.id;
  const el = viewer.value?.pageEl(it.page);
  if (!el) return;
  const rect = el.getBoundingClientRect();
  const start = pointerFraction(e.clientX, e.clientY, rect);
  const orig = { ...it.box };
  const move = (ev: PointerEvent) => {
    const p = pointerFraction(ev.clientX, ev.clientY, rect);
    it.box = mode === "move" ? moveBox(orig, p.x - start.x, p.y - start.y) : resizeKeepAspect(orig, orig.w + (p.x - start.x), aspectOf(it), pageAspect(it.page));
  };
  const up = () => {
    window.removeEventListener("pointermove", move);
    window.removeEventListener("pointerup", up);
  };
  window.addEventListener("pointermove", move);
  window.addEventListener("pointerup", up);
}
function onItemKey(e: KeyboardEvent, it: Item) {
  const step = e.shiftKey ? 0.02 : 0.005;
  const arrows: Record<string, [number, number]> = { ArrowLeft: [-step, 0], ArrowRight: [step, 0], ArrowUp: [0, -step], ArrowDown: [0, step] };
  if (arrows[e.key]) {
    it.box = moveBox(it.box, ...arrows[e.key]);
  } else if (e.key === "+" || e.key === "=") {
    it.box = resizeKeepAspect(it.box, it.box.w * 1.05, aspectOf(it), pageAspect(it.page));
  } else if (e.key === "-" || e.key === "_") {
    it.box = resizeKeepAspect(it.box, it.box.w / 1.05, aspectOf(it), pageAspect(it.page));
  } else if (e.key === "Delete" || e.key === "Backspace") {
    remove(it.id);
  } else return;
  e.preventDefault();
}
const itemsOn = (page: number) => items.filter((x) => x.page === page);
const boxStyle = (b: FBox) => ({ left: b.x * 100 + "%", top: b.y * 100 + "%", width: b.w * 100 + "%", height: b.h * 100 + "%" });

// ---- save ----
async function save() {
  if (!doc.value || !items.length) return;
  const path = await pickSavePath(suffixedName(doc.value.name, "-signed"));
  if (!path) return;
  status.value = { kind: "busy", text: t("saving") };
  try {
    const r = await Pdf.SaveSigned(
      doc.value.id,
      path,
      items.map((it) => ({ page: it.page, x: it.box.x, y: it.box.y, w: it.box.w, h: it.box.h, image: it.pic.dataUrl })),
    );
    status.value = { kind: "ok", text: t("saved", { name: baseName(r.path) }), path: r.path };
  } catch (e) {
    status.value = { kind: "err", text: t("error", { msg: errorMessage(e).replace(/^Error: /, "") }) };
  }
}

onMounted(() => {
  const c = canvas.value;
  if (c) {
    c.width = 720;
    c.height = 260;
  }
});
const pageCount = computed(() => doc.value?.pages?.length ?? 0);
const fontLabel = (id: string) => t(({ script: "fontScript", chancery: "fontChancery", hand: "fontHand", sans: "fontSans" } as const)[id as "script"]);
</script>

<template>
  <div class="tool-page sg">
    <div class="opts-row">
      <button class="btn primary" :disabled="!inApp" @click="choose">{{ doc ? t("openAnother") : t("open") }}</button>
      <template v-if="doc">
        <span class="sg-name" :title="doc.path">{{ doc.name }}</span>
        <button class="icon-btn" :title="t('prev')" :aria-label="t('prev')" :disabled="current <= 1" @click="goto(current - 1)">↑</button>
        <span class="muted sg-page">
          {{ t("pageOf", { n: current, total: pageCount }) }}
        </span>
        <button class="icon-btn" :title="t('next')" :aria-label="t('next')" :disabled="current >= pageCount" @click="goto(current + 1)">↓</button>
        <button class="icon-btn" :title="t('zoomOut')" :aria-label="t('zoomOut')" @click="zoomBy(1 / 1.2)">−</button>
        <span class="muted">{{ Math.round(zoom * 100) }}%</span>
        <button class="icon-btn" :title="t('zoomIn')" :aria-label="t('zoomIn')" @click="zoomBy(1.2)">+</button>
      </template>
      <span class="spacer" />
      <span v-if="status" class="sg-status" :class="status.kind === 'err' ? 'danger' : status.kind === 'ok' ? 'ok' : 'muted'">{{ status.text }}</span>
      <button v-if="status?.path" class="icon-btn" @click="reveal(status.path)">{{ t("reveal") }}</button>
      <button class="btn primary" :disabled="!doc || !items.length || status?.kind === 'busy'" @click="save">{{ t("save") }}</button>
    </div>

    <div class="sg-main">
      <div class="pane sg-view">
        <PdfPages v-if="doc" ref="viewer" :doc-id="doc.id" :pages="pageSizes" :zoom="zoom" @current="current = $event">
          <template #overlay="{ page }">
            <div
              v-for="it in itemsOn(page)"
              :id="it.id"
              :key="it.id"
              class="it"
              :class="{ sel: selected === it.id }"
              :style="boxStyle(it.box)"
              tabindex="0"
              role="img"
              :aria-label="it.kind === 'date' ? t('kindDate') : t('kindSig')"
              @pointerdown="startDrag($event, it, 'move')"
              @focus="selected = it.id"
              @keydown="onItemKey($event, it)"
            >
              <img :src="it.pic.dataUrl" draggable="false" alt="" />
              <button class="it-del" :title="t('remove')" :aria-label="t('remove')" @pointerdown.stop @click.stop="remove(it.id)">×</button>
              <span class="it-grip" @pointerdown="startDrag($event, it, 'resize')" />
            </div>
          </template>
        </PdfPages>
        <div v-else id="pdfsign-drop" class="sg-empty" data-file-drop-target role="button" tabindex="0" @click="choose" @keydown.enter.prevent="choose">
          <span>{{ t("dropHere") }}</span>
          <p v-if="!inApp" class="hint">{{ t("needApp") }}</p>
        </div>
        <form v-if="askPassword" class="sg-pw" @submit.prevent="unlock">
          <span :class="{ danger: askPassword.wrong }">{{ askPassword.wrong ? t("passwordWrong") : t("password") }}</span>
          <input v-model="password" type="password" autocomplete="off" :aria-label="t('passwordLabel')" autofocus />
          <button class="btn primary" type="submit">{{ t("unlock") }}</button>
        </form>
      </div>

      <div class="pane sg-side">
        <div class="sg-scroll">
          <div class="section-title">{{ t("sigTitle") }}</div>
          <div class="seg" role="tablist">
            <button v-for="k in (['draw', 'type', 'image'] as const)" :key="k" role="tab" :aria-selected="tab === k" :class="{ on: tab === k }" @click="tab = k">{{ t(k) }}</button>
          </div>

          <div v-show="tab === 'draw'" class="sg-box">
            <canvas ref="canvas" class="sg-canvas" @pointerdown="penDown" @pointermove="penMove" @pointerup="penUp" @pointercancel="penUp" />
            <div class="sg-row">
              <span class="muted">{{ t("pen") }}</span>
              <button
                v-for="c in PEN_COLORS"
                :key="c"
                class="swatch"
                :class="{ on: pen === c }"
                :style="{ background: c }"
                :aria-label="c"
                @click="pen = c"
              />
              <span class="spacer" />
              <button class="icon-btn" @click="clearCanvas">{{ t("clear") }}</button>
            </div>
            <p class="hint">{{ t("drawHint") }}</p>
          </div>

          <div v-show="tab === 'type'" class="sg-box">
            <input v-model="typeText" type="text" :placeholder="t('typePh')" :aria-label="t('typeText')" />
            <div class="sg-row">
              <select v-model="fontId" :aria-label="t('font')">
                <option v-for="f in SIGNATURE_FONTS" :key="f.id" :value="f.id">{{ fontLabel(f.id) }}</option>
              </select>
              <button v-for="c in PEN_COLORS" :key="c" class="swatch" :class="{ on: typeColor === c }" :style="{ background: c }" :aria-label="c" @click="typeColor = c" />
            </div>
          </div>

          <div v-show="tab === 'image'" class="sg-box">
            <button class="btn" :disabled="!inApp" @click="chooseImage">{{ t("chooseImage") }}</button>
            <p class="hint" :class="{ danger: imageErr }">{{ imageErr || t("imageHint") }}</p>
          </div>

          <div v-if="sig" class="sg-preview"><img :src="sig.dataUrl" alt="" /></div>
          <button class="btn sg-place" :disabled="!doc || !sig" @click="place(sig, 'sig')">
            {{ sig ? t("placeSig", { n: current }) : t("noSig") }}
          </button>

          <div class="section-title">{{ t("dateTitle") }}</div>
          <div class="field">
            <label for="sg-date">{{ t("dateLabel") }}</label>
            <input id="sg-date" v-model="dateText" type="text" />
          </div>
          <button class="btn sg-place" :disabled="!doc || !dateText.trim()" @click="place(datePicture(), 'date')">{{ t("placeDate", { n: current }) }}</button>

          <div class="section-title">{{ t("placed") }}</div>
          <p v-if="!items.length" class="hint">{{ t("nothing") }}</p>
          <ul v-else class="sg-list">
            <li v-for="it in items" :key="it.id" :class="{ sel: selected === it.id }">
              <button class="sg-li" @click="selected = it.id; goto(it.page)">
                <img :src="it.pic.dataUrl" alt="" />
                <span>{{ it.kind === "date" ? t("kindDate") : t("kindSig") }} · {{ t("page", { n: it.page }) }}</span>
              </button>
              <button class="icon-btn" :title="t('remove')" :aria-label="t('remove')" @click="remove(it.id)">×</button>
            </li>
          </ul>
          <p class="hint">{{ t("keys") }}</p>
        </div>
        <p class="sg-note" role="note">{{ t("notCrypto") }}</p>
      </div>
    </div>
  </div>
</template>

<style scoped>
.sg-main {
  flex: 1;
  min-height: 0;
  display: grid;
  grid-template-columns: minmax(0, 1fr) 270px;
  gap: 12px;
}
.sg-view {
  position: relative;
  overflow: hidden;
}
.sg-name {
  max-width: 220px;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.sg-page {
  min-width: 90px;
  text-align: center;
  font-variant-numeric: tabular-nums;
}
.sg-status {
  max-width: 260px;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.sg-empty {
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
.sg-empty:hover,
.sg-empty.file-drop-target-active {
  border-color: var(--accent);
  background: var(--accent-soft);
  color: var(--text);
}
.sg-pw {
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
.sg-side {
  overflow: hidden;
}
.sg-scroll {
  flex: 1;
  min-height: 0;
  overflow: auto;
  padding: 10px 12px;
}
.sg-box {
  margin-top: 8px;
  display: flex;
  flex-direction: column;
  gap: 6px;
}
.sg-canvas {
  width: 100%;
  aspect-ratio: 720 / 260;
  background: #fff; /* paper: pen colours must stay readable in dark mode */
  border: 1px solid var(--line);
  border-radius: 6px;
  touch-action: none;
  cursor: crosshair;
}
.sg-row {
  display: flex;
  align-items: center;
  gap: 6px;
}
.swatch {
  width: 18px;
  height: 18px;
  border-radius: 50%;
  border: 2px solid var(--panel);
  box-shadow: 0 0 0 1px var(--line);
  padding: 0;
}
.swatch.on {
  box-shadow: 0 0 0 2px var(--accent);
}
.sg-preview {
  margin-top: 8px;
  height: 56px;
  display: flex;
  align-items: center;
  justify-content: center;
  background: #fff; /* paper */
  border: 1px solid var(--line);
  border-radius: 6px;
}
.sg-preview img {
  max-width: 100%;
  max-height: 100%;
}
.sg-place {
  margin-top: 8px;
  width: 100%;
}
.sg-list {
  list-style: none;
  margin: 0 0 8px;
  padding: 0;
}
.sg-list li {
  display: flex;
  align-items: center;
  border-radius: 6px;
}
.sg-list li.sel {
  background: var(--accent-soft);
}
.sg-li {
  flex: 1;
  min-width: 0;
  display: flex;
  align-items: center;
  gap: 8px;
  background: none;
  border: 0;
  padding: 3px 4px;
  text-align: left;
  font-size: 12px;
}
.sg-li img {
  width: 44px;
  height: 24px;
  object-fit: contain;
  background: #fff;
  border-radius: 3px;
}
.sg-note {
  margin: 0;
  padding: 8px 12px;
  border-top: 1px solid var(--line);
  font-size: 11px;
  color: var(--muted);
  background: var(--soft);
  border-radius: 0 0 var(--radius) var(--radius);
}
.it {
  position: absolute;
  cursor: move;
  touch-action: none;
  outline: 1px dashed transparent;
}
.it:hover,
.it.sel,
.it:focus-visible {
  outline: 1px dashed var(--accent);
}
.it img {
  width: 100%;
  height: 100%;
  display: block;
  pointer-events: none;
}
.it-del {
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
.it.sel .it-del,
.it:hover .it-del {
  display: block;
}
.it-grip {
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
.it.sel .it-grip,
.it:hover .it-grip {
  display: block;
}
</style>
