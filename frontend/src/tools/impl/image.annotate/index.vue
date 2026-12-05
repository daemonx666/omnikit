<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, ref, shallowRef } from "vue";
import { isInApp } from "../../../stores/settings";
import { baseName, onFilesDropped, pickFiles, readFileBytes } from "../../toolkit/files";
import { saveFile } from "../../toolkit/file";
import { useToolI18n } from "../../toolkit/i18n";
import { usePersisted } from "../../toolkit/persisted";
import { annotatedName, History, nextBadge, rectFrom, unitFor, worthKeeping, type Shape, type ToolId } from "./annotate";
import messages from "./messages";
import { render, textSize } from "./render";

const ID = "image.annotate";
const EXTS = ["png", "jpg", "jpeg", "webp", "gif", "bmp", "avif"];
const TOOLS: { id: ToolId; icon: string }[] = [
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
];
const COLORS = ["#e5322d", "#f59e0b", "#facc15", "#22a559", "#2f6fed", "#111111", "#ffffff"];
const { t } = useToolI18n(messages);

const prefs = usePersisted(ID, "opts", { tool: "arrow" as ToolId, color: "#e5322d", width: 4 });

const stageEl = ref<HTMLElement | null>(null);
const canvasEl = ref<HTMLCanvasElement | null>(null);
const textEl = ref<HTMLInputElement | null>(null);
const name = ref("");
const loaded = ref(false);
const W = ref(0);
const H = ref(0);
const scale = ref(1);
const status = ref("");
const statusKind = ref<"ok" | "danger" | "">("");
const shapes = shallowRef<Shape[]>([]);
const hist = new History<Shape[]>([]);
const version = ref(0); // bumps so canUndo / canRedo recompute
let base: HTMLCanvasElement | null = null;
let draft: Shape | null = null;
const editing = ref<{ x: number; y: number; value: string } | null>(null);

function setShapes(next: Shape[], record = true) {
  if (record) hist.push(next);
  shapes.value = next;
  version.value++;
  redraw();
}
function undo() {
  commitText();
  shapes.value = hist.undo();
  version.value++;
  redraw();
}
function redo() {
  shapes.value = hist.redo();
  version.value++;
  redraw();
}
const canUndo = computed(() => (version.value, hist.canUndo));
const canRedo = computed(() => (version.value, hist.canRedo));

function redraw() {
  const c = canvasEl.value;
  if (!c || !base) return;
  const ctx = c.getContext("2d", { willReadFrequently: true });
  if (ctx) render(ctx, base, shapes.value, draft);
}

// ---- loading ------------------------------------------------------------------
async function loadBlob(blob: Blob, fileName: string) {
  status.value = "";
  try {
    const bmp = await createImageBitmap(blob);
    const b = document.createElement("canvas");
    b.width = bmp.width;
    b.height = bmp.height;
    b.getContext("2d")!.drawImage(bmp, 0, 0);
    bmp.close?.();
    base = b;
    name.value = fileName;
    W.value = b.width;
    H.value = b.height;
    loaded.value = true;
    editing.value = null;
    hist.reset([]);
    shapes.value = [];
    version.value++;
    await nextTick();
    if (canvasEl.value) {
      canvasEl.value.width = b.width;
      canvasEl.value.height = b.height;
    }
    refit();
    redraw();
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
const fileInput = ref<HTMLInputElement | null>(null);
async function choose() {
  if (isInApp()) {
    const [p] = await pickFiles({ exts: EXTS, multiple: false, filterName: "Images" });
    if (p) await openPath(p);
  } else fileInput.value?.click();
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
function onPasteEvent(e: ClipboardEvent) {
  if (editing.value) return;
  const item = Array.from(e.clipboardData?.items ?? []).find((i) => i.type.startsWith("image/"));
  const f = item?.getAsFile();
  if (f) {
    e.preventDefault();
    void loadBlob(f, `screenshot-${stamp()}.png`);
  }
}
const stamp = () => new Date().toISOString().replace(/[-:T]/g, "").slice(0, 14);
async function pasteButton() {
  try {
    const items = await navigator.clipboard.read();
    for (const it of items) {
      const type = it.types.find((x) => x.startsWith("image/"));
      if (type) {
        await loadBlob(await it.getType(type), `screenshot-${stamp()}.png`);
        return;
      }
    }
    status.value = t("pasteEmpty");
    statusKind.value = "danger";
  } catch (e) {
    status.value = t("pasteFailed", { msg: e instanceof Error ? e.message : String(e) });
    statusKind.value = "danger";
  }
}

// ---- layout ---------------------------------------------------------------------
function refit() {
  const s = stageEl.value;
  if (!s || !W.value) return;
  const k = Math.min((s.clientWidth - 24) / W.value, (s.clientHeight - 24) / H.value, 2);
  scale.value = Math.max(0.02, k);
}
let ro: ResizeObserver | null = null;
let unDrop: () => void = () => {};
onMounted(() => {
  ro = new ResizeObserver(refit);
  if (stageEl.value) ro.observe(stageEl.value);
  window.addEventListener("paste", onPasteEvent);
  window.addEventListener("keydown", onKey);
  unDrop = onFilesDropped((p) => {
    if (p.target === "annotate-stage" && p.paths[0]) void openPath(p.paths[0]);
  });
});
onBeforeUnmount(() => {
  ro?.disconnect();
  window.removeEventListener("paste", onPasteEvent);
  window.removeEventListener("keydown", onKey);
  unDrop();
});
function onKey(e: KeyboardEvent) {
  const tag = (e.target as HTMLElement | null)?.tagName;
  if (tag === "INPUT" || tag === "TEXTAREA" || tag === "SELECT") return;
  if ((e.metaKey || e.ctrlKey) && e.key.toLowerCase() === "z") {
    e.preventDefault();
    if (e.shiftKey) redo();
    else undo();
  } else if ((e.metaKey || e.ctrlKey) && e.key.toLowerCase() === "y") {
    e.preventDefault();
    redo();
  }
}

// ---- drawing interaction -----------------------------------------------------------
function point(e: PointerEvent): [number, number] {
  const r = canvasEl.value!.getBoundingClientRect();
  return [((e.clientX - r.left) / r.width) * W.value, ((e.clientY - r.top) / r.height) * H.value];
}
let start: [number, number] = [0, 0];
function down(e: PointerEvent) {
  if (!loaded.value || e.button !== 0) return;
  const [x, y] = point(e);
  const { tool, color, width } = prefs.value;
  if (editing.value) commitText();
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
  (e.currentTarget as HTMLElement).setPointerCapture(e.pointerId);
  start = [x, y];
  if (tool === "pen") draft = { kind: "pen", points: [[x, y]], color, width };
  else if (tool === "arrow" || tool === "line") draft = { kind: tool, x1: x, y1: y, x2: x, y2: y, color, width };
  else draft = { kind: tool, x, y, w: 0, h: 0, color, width };
  redraw();
}
function move(e: PointerEvent) {
  if (!draft) return;
  const [x, y] = point(e);
  if (draft.kind === "pen") draft = { ...draft, points: [...draft.points, [x, y]] };
  else if (draft.kind === "arrow" || draft.kind === "line") draft = { ...draft, x2: x, y2: y };
  else if (draft.kind === "rect" || draft.kind === "ellipse" || draft.kind === "mosaic" || draft.kind === "blur" || draft.kind === "highlight") {
    draft = { ...draft, ...rectFrom(start[0], start[1], x, y) };
  }
  redraw();
}
function up() {
  if (!draft) return;
  const d = draft;
  draft = null;
  if (worthKeeping(d)) setShapes([...shapes.value, d]);
  else redraw();
}

// ---- text -----------------------------------------------------------------------------
function commitText() {
  const ed = editing.value;
  editing.value = null;
  if (!ed) return;
  const s: Shape = { kind: "text", x: ed.x, y: ed.y, text: ed.value, color: prefs.value.color, width: prefs.value.width };
  if (worthKeeping(s)) setShapes([...shapes.value, s]);
}
function onTextKey(e: KeyboardEvent) {
  if (e.isComposing || e.keyCode === 229) return; // an IME is still composing: Enter belongs to it
  if (e.key === "Enter" || e.key === "Return" || e.code === "Enter" || e.code === "NumpadEnter") {
    e.preventDefault();
    commitText();
  } else if (e.key === "Escape" || e.key === "Esc") {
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

// ---- output ------------------------------------------------------------------------------
function toBlob(): Promise<Blob | null> {
  commitText();
  const c = canvasEl.value;
  return new Promise((res) => (c ? c.toBlob(res, "image/png") : res(null)));
}
async function copy() {
  const blob = await toBlob();
  if (!blob) return;
  try {
    await navigator.clipboard.write([new ClipboardItem({ "image/png": blob })]);
    status.value = t("copied");
    statusKind.value = "ok";
  } catch (e) {
    status.value = t("copyFailed", { msg: e instanceof Error ? e.message : String(e) });
    statusKind.value = "danger";
  }
}
async function save() {
  const blob = await toBlob();
  if (!blob) return;
  try {
    const path = await saveFile(annotatedName(name.value), blob);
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
const cursor = computed(() => (prefs.value.tool === "text" ? "text" : "crosshair"));
</script>

<template>
  <div class="tool-page">
    <div class="pane bar">
      <div class="opts-row">
        <button class="btn" @click="choose">{{ t("open") }}</button>
        <button class="btn" @click="pasteButton">{{ t("paste") }}</button>
        <input ref="fileInput" type="file" hidden :accept="EXTS.map((e) => '.' + e).join(',')" @change="onInput" />
        <span class="sep" />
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
        <span class="sep" />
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
        <span class="spacer" />
        <button class="btn" :disabled="!canUndo" :title="t('undo')" :aria-label="t('undo')" @click="undo">↶</button>
        <button class="btn" :disabled="!canRedo" :title="t('redo')" :aria-label="t('redo')" @click="redo">↷</button>
        <button class="btn" :disabled="!loaded" @click="copy">{{ t("copy") }}</button>
        <button class="btn primary" :disabled="!loaded" @click="save">{{ t("save") }}</button>
      </div>
    </div>
    <div class="pane stage-pane">
      <div id="annotate-stage" ref="stageEl" class="stage" data-file-drop-target @dragover.prevent @drop.prevent="onDomDrop">
        <div v-if="!loaded" class="empty">
          <p>{{ t("dropHere") }}</p>
        </div>
        <div v-show="loaded" class="wrap" :style="boxStyle">
          <canvas
            ref="canvasEl"
            class="cv"
            :style="{ cursor }"
            @pointerdown="down"
            @pointermove="move"
            @pointerup="up"
            @pointercancel="up"
          />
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
        <span v-else class="muted">{{ t("hint") }}</span>
        <span class="spacer" />
        <span v-if="loaded" class="muted">{{ t("count", { n: shapes.length, w: W.toLocaleString(), h: H.toLocaleString() }) }}</span>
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
}
.sep {
  width: 1px;
  height: 20px;
  background: var(--line);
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
.stage-pane {
  flex: 1;
  min-height: 0;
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
</style>
