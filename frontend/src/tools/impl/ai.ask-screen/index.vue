<script setup lang="ts">
import { computed, nextTick, onMounted, onUnmounted, ref, shallowRef, watch } from "vue";
import AiModelPicker from "../../toolkit/AiModelPicker.vue";
import AiSetup from "../../toolkit/AiSetup.vue";
import CopyButton from "../../toolkit/CopyButton.vue";
import { Browser } from "@wailsio/runtime";
import { aiConfigured, aiErrorText, effectiveModel, fileToDataUrl, needsSetup, useAiRun } from "../../toolkit/ai";
import { formatAccelerator } from "../../toolkit/accelerator";
import { baseName, formatBytes, onFilesDropped, pickFiles, readFileBytes } from "../../toolkit/files";
import { useToolI18n } from "../../toolkit/i18n";
import { isInApp, settings } from "../../../stores/settings";
import { loadMarkdown, type MarkdownLib } from "../text.markdown/render";
import * as api from "./api";
import { MAX_SIDE, prepareImage, type PreparedImage } from "./image";
import { QUICK_KINDS, TOOL_ID, buildRequest, isVisionError, quickPrompt, type QuickKind, type Turn } from "./prompts";
import messages from "./messages";

const { t, locale } = useToolI18n(messages);
const run = useAiRun();

const EXTS = ["png", "jpg", "jpeg", "webp", "gif", "bmp", "avif", "heic", "heif"];
const MIME: Record<string, string> = { png: "image/png", jpg: "image/jpeg", jpeg: "image/jpeg", webp: "image/webp", gif: "image/gif", bmp: "image/bmp", avif: "image/avif" };

const model = computed(() => effectiveModel(TOOL_ID)?.label ?? "");
const accel = computed(() => settings.shortcuts?.["ask-screen"] ?? "");

// ---- image -------------------------------------------------------------------------------
const image = shallowRef<PreparedImage | null>(null);
const preparing = ref(false);
const status = ref("");
const statusKind = ref<"" | "danger">("");
const needsScreenPermission = ref(false);
const capturing = ref(false);
const questionEl = ref<HTMLTextAreaElement>();
const question = ref("");
let loadSeq = 0;

function say(msg: string, kind: "" | "danger" = "") {
  status.value = msg;
  statusKind.value = kind;
}
function resetChat() {
  run.stop();
  turns.value = [];
  run.text.value = "";
  run.error.value = null;
}
async function setImage(dataUrl: string) {
  const seq = ++loadSeq;
  say("");
  needsScreenPermission.value = false;
  preparing.value = true;
  try {
    const prepared = await prepareImage(dataUrl);
    if (seq !== loadSeq) return;
    image.value = prepared;
    resetChat();
    await nextTick();
    questionEl.value?.focus();
  } catch {
    if (seq === loadSeq) say(t("decodeFailed"), "danger");
  } finally {
    if (seq === loadSeq) preparing.value = false;
  }
}
function removeImage() {
  loadSeq++;
  image.value = null;
  resetChat();
  say("");
}

function handleCapture(res: api.AskScreenResult | null) {
  if (!res) return;
  switch (res.status) {
    case "ok":
      if (res.image) void setImage(res.image.dataUrl);
      break;
    case "cancelled":
      say(t("cancelled"));
      break;
    case "permission":
      needsScreenPermission.value = true;
      say("");
      break;
    case "busy":
      break;
    default:
      say(t("captureFailed", { msg: res.error ?? "" }), "danger");
  }
}
async function capture() {
  if (capturing.value) return;
  capturing.value = true;
  say(t("capturing"));
  try {
    handleCapture(await api.capture());
  } catch (e) {
    say(t("captureFailed", { msg: e instanceof Error ? e.message : String(e) }), "danger");
  } finally {
    capturing.value = false;
    if (statusKind.value === "" && status.value === t("capturing")) say("");
  }
}
async function takePending() {
  try {
    handleCapture(await api.takePending());
  } catch {
    /* outside the app */
  }
}

async function loadBlob(blob: Blob) {
  if (!blob.type.startsWith("image/")) return say(t("notImage"), "danger");
  try {
    await setImage(await fileToDataUrl(blob));
  } catch (e) {
    say(t("loadFailed", { msg: e instanceof Error ? e.message : String(e) }), "danger");
  }
}
async function openPath(path: string) {
  const ext = path.split(".").pop()?.toLowerCase() ?? "";
  if (!EXTS.includes(ext)) return say(t("notImage"), "danger");
  try {
    const bytes = await readFileBytes(path);
    await loadBlob(new Blob([bytes as BlobPart], { type: MIME[ext] ?? "image/png" }));
  } catch (e) {
    say(t("loadFailed", { msg: `${baseName(path)}: ${e instanceof Error ? e.message : String(e)}` }), "danger");
  }
}
const fileInput = ref<HTMLInputElement>();
async function choose() {
  if (isInApp()) {
    const [p] = await pickFiles({ exts: EXTS, multiple: false, filterName: t("chooseFilter") });
    if (p) await openPath(p);
  } else fileInput.value?.click();
}
async function onInput(e: Event) {
  const f = (e.target as HTMLInputElement).files?.[0];
  (e.target as HTMLInputElement).value = "";
  if (f) await loadBlob(f);
}
function onDomDrop(e: DragEvent) {
  const f = e.dataTransfer?.files?.[0];
  if (f && !isInApp()) void loadBlob(f);
}
function onPaste(e: ClipboardEvent) {
  const item = Array.from(e.clipboardData?.items ?? []).find((i) => i.type.startsWith("image/"));
  const f = item?.getAsFile();
  if (f) {
    e.preventDefault();
    void loadBlob(f);
  }
}

const sendInfo = computed(() => {
  const im = image.value;
  if (!im) return "";
  const fmt = im.mime === "image/jpeg" ? "JPEG" : im.mime === "image/png" ? "PNG" : im.mime.replace("image/", "").toUpperCase();
  return t("willSend", { w: im.width, h: im.height, fmt, size: formatBytes(im.bytes, locale.value) });
});
const changeInfo = computed(() => {
  const im = image.value;
  if (!im || !im.reencoded) return "";
  const p = { w: im.source.width, h: im.source.height, size: formatBytes(im.source.bytes, locale.value), max: MAX_SIDE };
  return im.resized ? t("downscaled", p) : t("reencoded", p);
});

// ---- conversation -----------------------------------------------------------------------------
const turns = ref<Turn[]>([]);
const md = shallowRef<MarkdownLib | null>(null);
const threadEl = ref<HTMLElement>();
const render = (text: string) => (md.value ? md.value.render(text, { remoteImages: false }) : "");
const visionHint = computed(() => !!run.error.value && isVisionError(run.error.value.code, run.error.value.message));
const canAsk = computed(() => !!image.value && !preparing.value && aiConfigured.value && !run.running.value && !!question.value.trim());

async function ask(text = question.value) {
  const q = text.trim();
  if (!q || !image.value || run.running.value || !aiConfigured.value) return;
  question.value = "";
  turns.value.push({ role: "user", text: q });
  await scrollDown();
  const result = await run.run(buildRequest(turns.value, image.value.dataUrl));
  const cancelled = run.error.value?.code === "AI_CANCELLED";
  if (result || (cancelled && run.text.value)) {
    // Keep a stopped answer so the follow-up has the context.
    turns.value.push({ role: "assistant", text: run.text.value });
    run.text.value = "";
    run.error.value = null;
  } else {
    // Failed: take the question back so it can be sent again.
    turns.value.pop();
    question.value = q;
  }
  await scrollDown();
}
function quick(kind: QuickKind) {
  void ask(quickPrompt(kind, locale.value));
}
function onKey(e: KeyboardEvent) {
  if (e.key === "Enter" && !e.shiftKey && !e.isComposing && e.keyCode !== 229) {
    e.preventDefault();
    if (canAsk.value) void ask();
  }
}
async function scrollDown() {
  await nextTick();
  const el = threadEl.value;
  if (el) el.scrollTop = el.scrollHeight;
}
watch(() => run.text.value, scrollDown);
const QUICK_LABEL: Record<QuickKind, "quickExplain" | "quickExtract" | "quickTranslate" | "quickError"> = {
  explain: "quickExplain",
  extract: "quickExtract",
  translate: "quickTranslate",
  error: "quickError",
};

function onLink(e: MouseEvent) {
  const a = (e.target as HTMLElement).closest("a");
  if (!a) return;
  e.preventDefault();
  const href = a.getAttribute("href") ?? "";
  if (/^https?:\/\//i.test(href)) void Browser.OpenURL(href).catch(() => window.open(href, "_blank", "noopener"));
}

let offDrop = () => {};
let offCaptured = () => {};
onMounted(async () => {
  window.addEventListener("paste", onPaste);
  offDrop = onFilesDropped((p) => {
    if (p.target === "ask-drop" && p.paths[0]) void openPath(p.paths[0]);
  });
  offCaptured = api.onCaptured(() => void takePending());
  void takePending();
  md.value = await loadMarkdown();
});
onUnmounted(() => {
  window.removeEventListener("paste", onPaste);
  offDrop();
  offCaptured();
});
</script>

<template>
  <div class="tool-page as">
    <div class="opts-row as-bar">
      <AiModelPicker :tool-id="TOOL_ID" />
      <span class="spacer" />
      <small v-if="accel" class="muted">{{ t("shortcut", { key: formatAccelerator(accel) }) }}</small>
      <RouterLink v-else to="/settings/shortcuts" class="muted as-link">{{ t("shortcutSet") }}</RouterLink>
    </div>

    <AiSetup v-if="!aiConfigured" compact />

    <div class="as-main">
      <!-- image -->
      <div class="pane as-left">
        <div id="ask-drop" class="as-stage" data-file-drop-target @dragover.prevent @drop.prevent="onDomDrop">
          <img v-if="image" :src="image.dataUrl" alt="" draggable="false" />
          <div v-else class="as-empty">
            <b>{{ preparing ? t("preparing") : t("emptyTitle") }}</b>
            <p class="muted">{{ t("pasteHint") }}</p>
          </div>
        </div>
        <div class="as-info">
          <template v-if="image">
            <span class="mono">{{ sendInfo }}</span>
            <small v-if="changeInfo" class="muted">{{ changeInfo }}</small>
          </template>
          <p v-if="needsScreenPermission" class="danger as-msg">
            {{ t("permission") }}
            <button class="btn" @click="api.openScreenRecordingSettings()">{{ t("openPermission") }}</button>
          </p>
          <p v-if="status" class="as-msg" :class="statusKind">{{ status }}</p>
        </div>
        <div class="opts-row as-actions">
          <button class="btn primary" :disabled="capturing" @click="capture">{{ t("capture") }}</button>
          <button class="btn" @click="choose">{{ t("choose") }}</button>
          <input ref="fileInput" type="file" accept="image/*" hidden @change="onInput" />
          <span class="spacer" />
          <button v-if="image" class="btn" @click="removeImage">{{ t("remove") }}</button>
        </div>
      </div>

      <!-- conversation -->
      <div class="pane as-right">
        <div ref="threadEl" class="as-thread selectable" @click="onLink">
          <p v-if="!turns.length && !run.running.value" class="muted as-hint">{{ image ? "" : t("needImage") }}</p>
          <template v-for="(turn, i) in turns" :key="i">
            <div v-if="turn.role === 'user'" class="as-q">
              <small class="muted">{{ t("you") }}</small>
              <p>{{ turn.text }}</p>
            </div>
            <div v-else class="as-a">
              <div class="md-body" v-html="render(turn.text)" />
              <div class="as-a-bar"><CopyButton :text="turn.text" :label="t('copyAnswer')" /></div>
            </div>
          </template>
          <div v-if="run.running.value || run.text.value || run.error.value" class="as-a">
            <p v-if="run.running.value && !run.text.value" class="muted">{{ t("thinking") }}</p>
            <div v-else-if="run.text.value" class="md-body" v-html="render(run.text.value)" />
            <p v-if="run.error.value" class="danger">
              {{ aiErrorText(run.error.value) }}
              <RouterLink v-if="needsSetup(run.error.value)" to="/settings/ai">{{ t("setup") }}</RouterLink>
            </p>
            <p v-if="visionHint" class="as-vision">{{ t("visionHint") }}</p>
          </div>
        </div>

        <div class="as-compose">
          <div class="opts-row as-quick">
            <span class="muted">{{ t("quick") }}</span>
            <button v-for="k in QUICK_KINDS" :key="k" class="btn" :disabled="!image || preparing || run.running.value || !aiConfigured" @click="quick(k)">
              {{ t(QUICK_LABEL[k]) }}
            </button>
            <span class="spacer" />
            <button v-if="turns.length" class="btn" :disabled="run.running.value" @click="resetChat">{{ t("newChat") }}</button>
          </div>
          <div class="as-input">
            <textarea
              ref="questionEl"
              v-model="question"
              :placeholder="turns.length ? t('placeholderFollow') : t('placeholder')"
              :disabled="!image"
              rows="2"
              @keydown="onKey"
            />
            <button v-if="run.running.value" class="btn" @click="run.stop()">{{ t("stop") }}</button>
            <button v-else class="btn primary" :disabled="!canAsk" @click="ask()">{{ t("ask") }}</button>
          </div>
          <small v-if="image && aiConfigured" class="muted">{{ t("sendNote", { model }) }}</small>
        </div>
      </div>
    </div>
  </div>
</template>

<style scoped>
.as {
  gap: 10px;
  padding: 12px;
  min-height: 0;
}
.as-bar {
  align-items: center;
}
.as-link {
  font-size: 12px;
}
.as-main {
  flex: 1;
  min-height: 0;
  display: grid;
  grid-template-columns: 360px minmax(0, 1fr);
  gap: 12px;
}
.as-left,
.as-right {
  min-height: 0;
  min-width: 0;
  display: flex;
  flex-direction: column;
}
.as-stage {
  flex: 1;
  min-height: 0;
  display: flex;
  align-items: center;
  justify-content: center;
  padding: 10px;
  overflow: hidden;
  background: var(--soft);
}
.as-stage img {
  max-width: 100%;
  max-height: 100%;
  object-fit: contain;
  border: 1px solid var(--line);
}
.as-empty {
  text-align: center;
  padding: 16px;
}
.as-empty p {
  margin: 6px 0 0;
  font-size: 12px;
  line-height: 1.5;
}
.as-info {
  display: flex;
  flex-direction: column;
  gap: 2px;
  padding: 8px 12px 0;
  font-size: 12px;
}
.as-msg {
  margin: 4px 0 0;
}
.as-actions {
  padding: 8px 12px 10px;
}
.as-thread {
  flex: 1;
  min-height: 0;
  overflow: auto;
  padding: 12px 14px;
  display: flex;
  flex-direction: column;
  gap: 12px;
}
.as-hint {
  margin: 0;
}
.as-q {
  align-self: flex-end;
  max-width: 85%;
  padding: 8px 12px;
  border-radius: 10px;
  background: var(--accent-soft);
}
.as-q p {
  margin: 2px 0 0;
  white-space: pre-wrap;
  word-break: break-word;
}
.as-a {
  line-height: 1.6;
}
.as-a p {
  margin: 0;
}
.as-a-bar {
  display: flex;
  margin-top: 4px;
}
.as-vision {
  margin-top: 6px !important;
  padding: 6px 10px;
  border-radius: 6px;
  background: var(--soft);
  font-size: 12px;
}
.as-compose {
  border-top: 1px solid var(--line);
  padding: 8px 12px 10px;
  display: flex;
  flex-direction: column;
  gap: 6px;
}
.as-quick {
  align-items: center;
  flex-wrap: wrap;
}
.as-input {
  display: flex;
  gap: 8px;
  align-items: flex-end;
}
.as-input textarea {
  flex: 1;
  resize: none;
  min-height: 46px;
}
</style>
