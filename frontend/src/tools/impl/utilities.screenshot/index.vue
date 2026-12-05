<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, ref, shallowRef } from "vue";
import { useRouter } from "vue-router";
import { isInApp } from "../../../stores/settings";
import { saveFile } from "../../toolkit/file";
import { readFileBytes, reveal, thumbnail } from "../../toolkit/files";
import { useToolI18n } from "../../toolkit/i18n";
import { usePersisted } from "../../toolkit/persisted";
import { History, annotatedName, nextBadge, rectFrom, unitFor, worthKeeping, type Shape, type ToolId } from "../image.annotate/annotate";
import { render, textSize } from "../image.annotate/render";
import * as api from "./api";
import { addRecent, captureFileName, clampRect, rectBetween, type CaptureInfo, type Rect } from "./capture";
import messages from "./messages";

const ID = "utilities.screenshot";
const TOOLS: { id: ToolId | "crop"; icon: string }[] = [
  { id: "arrow", icon: "↗" },
  { id: "rect", icon: "▭" },
  { id: "ellipse", icon: "◯" },
  { id: "line", icon: "╱" },
  { id: "pen", icon: "✎" },
  { id: "text", icon: "T" },
  { id: "badge", icon: "①" },
  { id: "mosaic", icon: "▦" },
  { id: "blur", icon: "◌" },
  { id: "highlight", icon: "▮" },
  { id: "crop", icon: "⛶" },
];
const COLORS = ["#e5322d", "#f59e0b", "#facc15", "#22a559", "#2f6fed", "#111111", "#ffffff"];
const { t } = useToolI18n(messages);
const router = useRouter();
const inApp = isInApp();

const prefs = usePersisted(ID, "opts", { tool: "arrow" as ToolId | "crop", color: "#e5322d", width: 4, delay: false });

// ---- capture state ------------------------------------------------------------------
const sys = ref(api.NO_INFO);
const capturing = ref(false);
const permMsg = ref("");
const recent = shallowRef<CaptureInfo[]>([]);
const thumbs = ref<Record<string, string>>({});
const status = ref("");
const statusKind = ref<"ok" | "danger" | "">("");
function say(msg: string, kind: "ok" | "danger" | "" = "") {
  status.value = msg;
  statusKind.value = kind;
}

async function refreshInfo() {
  try {
    sys.value = await api.info();
  } catch {
    sys.value = api.NO_INFO;
  }
}
async function start(mode: "region" | "window" | "full") {
  if (capturing.value) return;
  capturing.value = true;
  say(t("capturing"));
  try {
    handle(await api.capture(mode, prefs.value.delay ? 3 : 0));
  } catch (e) {
    say(t("failed", { msg: e instanceof Error ? e.message : String(e) }), "danger");
  } finally {
    capturing.value = false;
  }
}
function handle(res: api.CaptureResult | null) {
  if (!res) return;
  switch (res.status) {
    case "ok":
      if (res.capture) void openCapture(res.capture);
      break;
    case "cancelled":
      say(t("cancelled"));
      break;
    case "permission":
      sys.value = { ...sys.value, needsPermission: true };
      permMsg.value = "";
      say("");
      break;
    case "busy":
      say(t("busy"), "danger");
      break;
    default:
      say(t("failed", { msg: res.error ?? "" }), "danger");
  }
}
async function openCapture(c: CaptureInfo) {
  recent.value = addRecent(recent.value, c);
  void loadThumb(c.path);
  try {
    const bytes = await readFileBytes(c.path);
    await loadBlob(new Blob([bytes as BlobPart], { type: "image/png" }), captureFileName(c.at), c.path);
    say("");
  } catch (e) {
    say(t("loadFailed", { msg: e instanceof Error ? e.message : String(e) }), "danger");
  }
}
async function loadThumb(path: string) {
  if (thumbs.value[path]) return;
  const url = await thumbnail(path, 160);
  if (url) thumbs.value = { ...thumbs.value, [path]: url };
}
async function recheck() {
  await refreshInfo();
  permMsg.value = sys.value.needsPermission ? t("permStill") : "";
}
async function takePending() {
  try {
    handle(await api.takePending());
  } catch {
    /* ignore */
  }
}

// ---- document: base image + shapes (crop replaces the base, so both are in the history) ----
interface Doc {
  base: HTMLCanvasElement;
  shapes: Shape[];
}
const stageEl = ref<HTMLElement | null>(null);
const canvasEl = ref<HTMLCanvasElement | null>(null);
const textEl = ref<HTMLInputElement | null>(null);
const name = ref("");
const diskPath = ref(""); // the capture file on disk, when the image is an untouched capture
const loaded = ref(false);
const W = ref(0);
const H = ref(0);
const scale = ref(1);
const shapes = shallowRef<Shape[]>([]);
const hist = new History<Doc | null>(null);
const version = ref(0);
let doc: Doc | null = null;
let draft: Shape | null = null;
const editing = ref<{ x: number; y: number; value: string } | null>(null);
const cropBox = ref<Rect | null>(null);

function applyDoc(d: Doc | null) {
  doc = d;
  shapes.value = d?.shapes ?? [];
  version.value++;
  if (d && (W.value !== d.base.width || H.value !== d.base.height)) {
    W.value = d.base.width;
    H.value = d.base.height;
    void nextTick(() => {
      sizeCanvas();
      refit();
      redraw();
    });
  } else redraw();
}
function sizeCanvas() {
  if (canvasEl.value && doc) {
    canvasEl.value.width = doc.base.width;
    canvasEl.value.height = doc.base.height;
  }
}
function setShapes(next: Shape[]) {
  if (!doc) return;
  const d = { base: doc.base, shapes: next };
  hist.push(d);
  applyDoc(d);
}
function undo() {
  commitText();
  cropBox.value = null;
  applyDoc(hist.undo());
}
function redo() {
  cropBox.value = null;
  applyDoc(hist.redo());
}
const canUndo = computed(() => (version.value, hist.canUndo));
const canRedo = computed(() => (version.value, hist.canRedo));

function redraw() {
  const c = canvasEl.value;
  if (!c || !doc) return;
  const ctx = c.getContext("2d", { willReadFrequently: true });
  if (ctx) render(ctx, doc.base, shapes.value, draft);
}

async function loadBlob(blob: Blob, fileName: string, path = "") {
  const bmp = await createImageBitmap(blob);
  const b = document.createElement("canvas");
  b.width = bmp.width;
  b.height = bmp.height;
  b.getContext("2d")!.drawImage(bmp, 0, 0);
  bmp.close?.();
  name.value = fileName;
  diskPath.value = path;
  loaded.value = true;
  editing.value = null;
  cropBox.value = null;
  W.value = 0; // force re-layout
  const d: Doc = { base: b, shapes: [] };
  hist.reset(d);
  applyDoc(d);
}

function refit() {
  const s = stageEl.value;
  if (!s || !W.value) return;
  const k = Math.min((s.clientWidth - 24) / W.value, (s.clientHeight - 24) / H.value, 2);
  scale.value = Math.max(0.02, k);
}
let ro: ResizeObserver | null = null;
function onPaste(e: ClipboardEvent) {
  if (editing.value) return;
  const item = Array.from(e.clipboardData?.items ?? []).find((i) => i.type.startsWith("image/"));
  const f = item?.getAsFile();
  if (f) {
    e.preventDefault();
    void loadBlob(f, captureFileName(Date.now())).catch((err) => say(t("loadFailed", { msg: String(err) }), "danger"));
  }
}
let offEvent = () => {};
onMounted(() => {
  ro = new ResizeObserver(refit);
  if (stageEl.value) ro.observe(stageEl.value);
  window.addEventListener("paste", onPaste);
  window.addEventListener("keydown", onKey);
  offEvent = api.onCaptureResult(() => void takePending());
  void refreshInfo().then(takePending);
});
onBeforeUnmount(() => {
  ro?.disconnect();
  window.removeEventListener("paste", onPaste);
  window.removeEventListener("keydown", onKey);
  offEvent();
});
function onKey(e: KeyboardEvent) {
  const tag = (e.target as HTMLElement | null)?.tagName;
  if (tag === "INPUT" || tag === "TEXTAREA" || tag === "SELECT") return;
  if (cropBox.value && e.key === "Enter") {
    e.preventDefault();
    applyCrop();
  } else if (cropBox.value && e.key === "Escape") {
    cropBox.value = null;
  } else if ((e.metaKey || e.ctrlKey) && e.key.toLowerCase() === "z") {
    e.preventDefault();
    if (e.shiftKey) redo();
    else undo();
  } else if ((e.metaKey || e.ctrlKey) && e.key.toLowerCase() === "y") {
    e.preventDefault();
    redo();
  }
}

// ---- drawing -------------------------------------------------------------------------
function point(e: PointerEvent): [number, number] {
  const r = canvasEl.value!.getBoundingClientRect();
  return [((e.clientX - r.left) / r.width) * W.value, ((e.clientY - r.top) / r.height) * H.value];
}
let start0: [number, number] = [0, 0];
let cropping = false;
function down(e: PointerEvent) {
  if (!loaded.value || e.button !== 0) return;
  const [x, y] = point(e);
  const { tool, color, width } = prefs.value;
  if (editing.value) commitText();
  (e.currentTarget as HTMLElement).setPointerCapture?.(e.pointerId);
  start0 = [x, y];
  if (tool === "crop") {
    cropping = true;
    cropBox.value = { x, y, w: 0, h: 0 };
    return;
  }
  if (tool === "text") {
    e.preventDefault();
    editing.value = { x, y, value: "" };
    void nextTick(() => textEl.value?.focus());
    return;
  }
  if (tool === "badge") {
    setShapes([...shapes.value, { kind: "badge", x, y, n: nextBadge(shapes.value), color, width }]);
    return;
  }
  if (tool === "pen") draft = { kind: "pen", points: [[x, y]], color, width };
  else if (tool === "arrow" || tool === "line") draft = { kind: tool, x1: x, y1: y, x2: x, y2: y, color, width };
  else draft = { kind: tool, x, y, w: 0, h: 0, color, width };
  redraw();
}
function move(e: PointerEvent) {
  const [x, y] = point(e);
  if (cropping) {
    cropBox.value = rectBetween(start0[0], start0[1], x, y);
    return;
  }
  if (!draft) return;
  if (draft.kind === "pen") draft = { ...draft, points: [...draft.points, [x, y]] };
  else if (draft.kind === "arrow" || draft.kind === "line") draft = { ...draft, x2: x, y2: y };
  else if (draft.kind === "rect" || draft.kind === "ellipse" || draft.kind === "mosaic" || draft.kind === "blur" || draft.kind === "highlight") {
    draft = { ...draft, ...rectFrom(start0[0], start0[1], x, y) };
  }
  redraw();
}
function up() {
  if (cropping) {
    cropping = false;
    const r = cropBox.value && clampRect(cropBox.value, W.value, H.value);
    cropBox.value = r && r.w >= 4 && r.h >= 4 ? r : null;
    return;
  }
  if (!draft) return;
  const d = draft;
  draft = null;
  if (worthKeeping(d)) setShapes([...shapes.value, d]);
  else redraw();
}
function commitText() {
  const ed = editing.value;
  editing.value = null;
  if (!ed) return;
  const s: Shape = { kind: "text", x: ed.x, y: ed.y, text: ed.value, color: prefs.value.color, width: prefs.value.width };
  if (worthKeeping(s)) setShapes([...shapes.value, s]);
}
function onTextKey(e: KeyboardEvent) {
  if (e.isComposing || e.keyCode === 229) return;
  if (e.key === "Enter" || e.code === "NumpadEnter") {
    e.preventDefault();
    commitText();
  } else if (e.key === "Escape") {
    e.preventDefault();
    editing.value = null;
  }
}
const unit = computed(() => unitFor(W.value, H.value));
const textStyle = computed(() => {
  const ed = editing.value;
  if (!ed) return {};
  const size = textSize(prefs.value, unit.value) * scale.value;
  return { left: `${ed.x * scale.value}px`, top: `${ed.y * scale.value}px`, fontSize: `${size}px`, color: prefs.value.color };
});
const cropStyle = computed(() => {
  const c = cropBox.value;
  if (!c) return {};
  const k = scale.value;
  return { left: `${c.x * k}px`, top: `${c.y * k}px`, width: `${c.w * k}px`, height: `${c.h * k}px` };
});

/** Flatten the annotations and keep only the selected area (undoable). */
function applyCrop() {
  const c = cropBox.value && clampRect(cropBox.value, W.value, H.value);
  cropBox.value = null;
  if (!c || !doc) return;
  const flat = document.createElement("canvas");
  flat.width = doc.base.width;
  flat.height = doc.base.height;
  const fctx = flat.getContext("2d", { willReadFrequently: true })!;
  render(fctx, doc.base, shapes.value, null);
  const x = Math.round(c.x);
  const y = Math.round(c.y);
  const w = Math.max(1, Math.round(c.w));
  const h = Math.max(1, Math.round(c.h));
  const out = document.createElement("canvas");
  out.width = w;
  out.height = h;
  out.getContext("2d")!.drawImage(flat, x, y, w, h, 0, 0, w, h);
  diskPath.value = "";
  const d: Doc = { base: out, shapes: [] };
  hist.push(d);
  applyDoc(d);
}

// ---- output ---------------------------------------------------------------------------
function toBlob(): Promise<Blob | null> {
  commitText();
  const c = canvasEl.value;
  return new Promise((res) => (c ? c.toBlob(res, "image/png") : res(null)));
}
const errMsg = (e: unknown) => (e instanceof Error ? e.message : String(e));
async function copyBlob(blob: Blob) {
  await navigator.clipboard.write([new ClipboardItem({ "image/png": blob })]);
}
async function copy() {
  const blob = await toBlob();
  if (!blob) return;
  try {
    await copyBlob(blob);
    say(t("copied"), "ok");
  } catch (e) {
    say(t("copyFailed", { msg: errMsg(e) }), "danger");
  }
}
async function save() {
  const blob = await toBlob();
  if (!blob) return;
  try {
    const path = await saveFile(annotatedName(name.value), blob);
    if (path) say(t("saved", { path }), "ok");
  } catch (e) {
    say(t("saveFailed", { msg: errMsg(e) }), "danger");
  }
}
async function pin() {
  const blob = await toBlob();
  if (!blob) return;
  try {
    const c = await api.saveTemp(blob);
    await api.pin(c.path, c.width, c.height);
    say(t("pinned"), "ok");
  } catch (e) {
    say(t("pinFailed", { msg: errMsg(e) }), "danger");
  }
}
/** Text recognition lives in image.ocr: put the image on the clipboard and open it there. */
async function ocr() {
  const blob = await toBlob();
  if (!blob) return;
  try {
    await copyBlob(blob);
    await router.push("/tool/image.ocr");
  } catch (e) {
    say(t("copyFailed", { msg: errMsg(e) }), "danger");
  }
}
function pickRecent(c: CaptureInfo) {
  void openCapture(c);
}

const boxStyle = computed(() => ({ width: `${W.value * scale.value}px`, height: `${H.value * scale.value}px` }));
const cursor = computed(() => (prefs.value.tool === "text" ? "text" : "crosshair"));
const canCapture = computed(() => inApp && sys.value.supported && !sys.value.needsPermission && !capturing.value);
const hintParts = computed(() => t("shortcutHint", { link: "\u0000" }).split("\u0000"));
const fmtTime = (at: number) => new Date(at).toLocaleTimeString();
</script>

<template>
  <div class="tool-page shot">
    <div class="pane bar">
      <div class="opts-row">
        <button class="btn primary" :disabled="!canCapture" @click="start('region')">{{ t("region") }}</button>
        <button v-if="sys.canWindow" class="btn" :disabled="!canCapture" @click="start('window')">{{ t("window") }}</button>
        <button class="btn" :disabled="!canCapture" @click="start('full')">{{ t("full") }}</button>
        <label class="check" :title="t('delayTip')">
          <input v-model="prefs.delay" type="checkbox" />
          <span>{{ t("delay") }}</span>
        </label>
        <span class="spacer" />
        <template v-if="loaded">
          <button class="btn" :disabled="!canUndo" :title="t('undo')" :aria-label="t('undo')" @click="undo">↶</button>
          <button class="btn" :disabled="!canRedo" :title="t('redo')" :aria-label="t('redo')" @click="redo">↷</button>
          <button class="btn" @click="copy">{{ t("copy") }}</button>
          <button class="btn" @click="ocr">{{ t("ocr") }}</button>
          <button v-if="inApp" class="btn" @click="pin">{{ t("pin") }}</button>
          <button class="btn primary" @click="save">{{ t("save") }}</button>
        </template>
      </div>
      <div v-if="loaded" class="opts-row tools">
        <div class="seg" role="group">
          <button
            v-for="x in TOOLS"
            :key="x.id"
            :class="{ on: prefs.tool === x.id }"
            :title="t(x.id)"
            :aria-label="t(x.id)"
            :aria-pressed="prefs.tool === x.id"
            @click="prefs.tool = x.id"
          >
            {{ x.icon }}
          </button>
        </div>
        <div class="swatches" role="group" :aria-label="t('color')">
          <button
            v-for="c in COLORS"
            :key="c"
            class="sw"
            :class="{ on: prefs.color === c }"
            :style="{ background: c }"
            :aria-label="c"
            @click="prefs.color = c"
          />
          <input v-model="prefs.color" type="color" class="color" :aria-label="t('color')" />
        </div>
        <label class="wd">
          <span class="muted">{{ t("width") }}</span>
          <input v-model.number="prefs.width" type="range" min="1" max="12" />
        </label>
        <template v-if="cropBox">
          <span class="spacer" />
          <button class="btn primary" @click="applyCrop">{{ t("cropApply") }}</button>
          <button class="btn" @click="cropBox = null">{{ t("cropCancel") }}</button>
        </template>
      </div>
    </div>

    <div v-if="sys.needsPermission" class="pane perm">
      <b>{{ t("permTitle") }}</b>
      <p>{{ t("permBody") }}</p>
      <div class="opts-row">
        <button class="btn primary" @click="api.openPermissionSettings()">{{ t("permOpen") }}</button>
        <button class="btn" @click="recheck">{{ t("permRecheck") }}</button>
        <span v-if="permMsg" class="danger">{{ permMsg }}</span>
      </div>
    </div>
    <div v-else-if="!inApp || !sys.supported" class="pane note muted">{{ inApp ? t("unsupported") : t("desktopOnly") }}</div>

    <div class="body">
      <div class="pane stage-pane">
        <div ref="stageEl" class="stage">
          <div v-if="!loaded" class="empty">
            <b>{{ t("emptyTitle") }}</b>
            <p>{{ t("emptyBody") }}</p>
          </div>
          <div v-show="loaded" class="wrap" :style="boxStyle">
            <canvas ref="canvasEl" class="cv" :style="{ cursor }" @pointerdown="down" @pointermove="move" @pointerup="up" @pointercancel="up" />
            <div v-if="cropBox" class="crop" :style="cropStyle" />
            <input
              v-if="editing"
              ref="textEl"
              v-model="editing.value"
              class="txt"
              :style="textStyle"
              :placeholder="t('textPh')"
              @keydown="onTextKey"
              @blur="commitText"
            />
          </div>
        </div>
        <div class="foot">
          <span v-if="status" :class="statusKind">{{ status }}</span>
          <span v-else-if="prefs.tool === 'crop' && loaded" class="muted">{{ t("cropHint") }}</span>
          <span v-else class="muted">
            {{ hintParts[0] }}<RouterLink to="/settings/shortcuts">{{ t("shortcutLink") }}</RouterLink>{{ hintParts[1] }}
          </span>
          <span class="spacer" />
          <span v-if="loaded" class="muted">{{ t("count", { n: shapes.length, w: W.toLocaleString(), h: H.toLocaleString() }) }}</span>
        </div>
      </div>
      <div class="pane recent">
        <div class="pane-head">{{ t("recent") }}</div>
        <div class="list">
          <p v-if="!recent.length" class="muted small">{{ t("recentEmpty") }}</p>
          <button v-for="c in recent" :key="c.path" class="item" :class="{ on: c.path === diskPath }" @click="pickRecent(c)" @contextmenu.prevent="reveal(c.path)">
            <img v-if="thumbs[c.path]" :src="thumbs[c.path]" alt="" />
            <span v-else class="ph" />
            <span class="meta muted">{{ fmtTime(c.at) }} · {{ c.width }}×{{ c.height }}</span>
          </button>
        </div>
      </div>
    </div>
  </div>
</template>

<style scoped>
.tool-page {
  gap: 10px;
}
.bar {
  padding: 8px 10px;
  flex: none;
  display: flex;
  flex-direction: column;
  gap: 8px;
}
.tools {
  gap: 12px;
}
.check {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  font-size: 12px;
}
.seg button {
  min-width: 30px;
  padding: 3px 7px;
}
.swatches {
  display: inline-flex;
  align-items: center;
  gap: 4px;
}
.sw {
  width: 18px;
  height: 18px;
  border-radius: 50%;
  border: 1px solid var(--line);
  padding: 0;
}
.sw.on {
  outline: 2px solid var(--accent);
  outline-offset: 1px;
}
input.color {
  width: 24px;
  height: 22px;
  padding: 0;
  border: 1px solid var(--line);
  border-radius: 4px;
  background: var(--panel);
}
.wd {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  font-size: 12px;
}
.wd input {
  width: 80px;
  accent-color: var(--accent);
}
.perm {
  flex: none;
  padding: 10px 12px;
  border-color: var(--danger);
}
.perm p {
  margin: 4px 0 8px;
  font-size: 12.5px;
  line-height: 1.5;
}
.note {
  flex: none;
  padding: 8px 12px;
  font-size: 12.5px;
}
.body {
  flex: 1;
  min-height: 0;
  display: flex;
  gap: 10px;
}
.stage-pane {
  flex: 1;
  min-width: 0;
  display: flex;
  flex-direction: column;
  padding: 0;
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
  color: var(--muted);
  text-align: center;
  padding: 0 24px;
}
.empty b {
  color: var(--text);
}
.wrap {
  position: relative;
  flex: none;
  box-shadow: 0 0 0 1px var(--line);
}
.cv {
  display: block;
  width: 100%;
  height: 100%;
  touch-action: none;
  user-select: none;
}
.crop {
  position: absolute;
  pointer-events: none;
  border: 1.5px dashed var(--accent);
  box-shadow: 0 0 0 9999px rgb(0 0 0 / 0.35);
}
.txt {
  position: absolute;
  min-width: 120px;
  background: transparent;
  border: 1px dashed var(--accent);
  outline: none;
  font-weight: 600;
  line-height: 1.1;
  padding: 0;
}
.foot {
  display: flex;
  gap: 10px;
  align-items: center;
  padding: 6px 12px;
  border-top: 1px solid var(--line);
  font-size: 12px;
}
.recent {
  width: 168px;
  flex: none;
  display: flex;
  flex-direction: column;
  padding: 0;
  min-height: 0;
}
.recent .pane-head {
  padding: 8px 10px;
  font-size: 12px;
}
.list {
  flex: 1;
  min-height: 0;
  overflow: auto;
  padding: 0 8px 8px;
  display: flex;
  flex-direction: column;
  gap: 8px;
}
.small {
  font-size: 12px;
  margin: 4px 2px;
}
.item {
  display: flex;
  flex-direction: column;
  gap: 4px;
  padding: 4px;
  border: 1px solid var(--line);
  border-radius: 6px;
  background: var(--panel);
  color: inherit;
  font: inherit;
  cursor: pointer;
  text-align: left;
}
.item.on {
  border-color: var(--accent);
}
.item img,
.item .ph {
  width: 100%;
  height: 64px;
  object-fit: cover;
  border-radius: 4px;
  background: var(--soft);
}
.meta {
  font-size: 11px;
}
</style>
