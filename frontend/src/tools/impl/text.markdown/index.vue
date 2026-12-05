<script setup lang="ts">
import { nextTick, onBeforeUnmount, onMounted, ref, shallowRef, watch } from "vue";
import { Browser } from "@wailsio/runtime";
import { useToolI18n } from "../../toolkit/i18n";
import { usePersisted } from "../../toolkit/persisted";
import { pickTextFile, saveFile } from "../../toolkit/file";
import { takePendingInput } from "../../../stores/handoff";
import messages from "./messages";
import { loadMarkdown, type MarkdownLib } from "./render";
import { applyFormat, type FormatAction } from "./format";
import { DRAFT_LIMIT, loadDraft, saveDraft, type SaveResult } from "./draft";
import { baseName, standaloneHtml, titleFromMarkdown } from "./exporthtml";

const ID = "text.markdown";
const { t, locale } = useToolI18n(messages);

const text = ref(takePendingInput(ID) ?? loadDraft() ?? "");
if (!text.value) text.value = t("defaultText");
const view = usePersisted<"edit" | "split" | "preview">(ID, "view", "split");
const remoteImages = usePersisted(ID, "remoteImages", false);
const fileName = ref("");
const message = ref("");
const failed = ref(false);

const lib = shallowRef<MarkdownLib | null>(null);
const html = ref("");
const editor = ref<HTMLTextAreaElement>();
const preview = ref<HTMLElement>();

function renderNow() {
  if (!lib.value) return;
  try {
    html.value = lib.value.render(text.value, { remoteImages: remoteImages.value });
    failed.value = false;
  } catch (e) {
    failed.value = true;
    message.value = t("loadError", { message: e instanceof Error ? e.message : String(e) });
  }
}
let renderTimer: ReturnType<typeof setTimeout> | undefined;
watch([text, remoteImages], () => {
  clearTimeout(renderTimer);
  if (text.value.length < 60000) renderNow();
  else renderTimer = setTimeout(renderNow, 250);
});
onMounted(async () => {
  message.value = t("loading");
  try {
    lib.value = await loadMarkdown();
    message.value = "";
    renderNow();
  } catch (e) {
    failed.value = true;
    message.value = t("loadError", { message: e instanceof Error ? e.message : String(e) });
  }
});

// Draft: saved to localStorage, debounced; documents over ~1 MB are not stored.
const draft = ref<SaveResult>("saved");
let draftTimer: ReturnType<typeof setTimeout> | undefined;
watch(text, () => {
  clearTimeout(draftTimer);
  draftTimer = setTimeout(() => (draft.value = saveDraft(text.value)), 500);
});
onBeforeUnmount(() => {
  clearTimeout(renderTimer);
  clearTimeout(draftTimer);
  clearTimeout(lockTimer);
  if (text.value !== loadDraft()) saveDraft(text.value);
});

// Toolbar
function format(action: FormatAction) {
  const el = editor.value;
  if (!el) return;
  const edit = applyFormat(action, el.value, el.selectionStart, el.selectionEnd, {
    text: t("textPlaceholder"),
    link: t("urlPlaceholder"),
    col: t("colPlaceholder"),
  });
  text.value = edit.value;
  nextTick(() => {
    el.focus();
    el.setSelectionRange(edit.start, edit.end);
  });
}
function onKey(e: KeyboardEvent) {
  if (!(e.metaKey || e.ctrlKey) || e.altKey || e.shiftKey) return;
  const map: Record<string, FormatAction> = { b: "bold", i: "italic", k: "link" };
  const a = map[e.key.toLowerCase()];
  if (a) {
    e.preventDefault();
    format(a);
  }
}
const TOOLS: { a: FormatAction; label: () => string; tip: () => string; cls?: string }[] = [
  { a: "bold", label: () => "B", tip: () => t("bold"), cls: "b" },
  { a: "italic", label: () => "I", tip: () => t("italic"), cls: "i" },
  { a: "heading", label: () => "H", tip: () => t("heading") },
  { a: "link", label: () => t("linkLabel"), tip: () => t("link") },
  { a: "code", label: () => "</>", tip: () => t("code"), cls: "mono" },
  { a: "ul", label: () => t("ulLabel"), tip: () => t("ul") },
  { a: "quote", label: () => t("quoteLabel"), tip: () => t("quote") },
  { a: "table", label: () => t("tableLabel"), tip: () => t("table") },
];

// Synced scrolling (by scroll ratio); `lock` stops the programmatic scroll from echoing back.
let lock: "editor" | "preview" | null = null;
let lockTimer: ReturnType<typeof setTimeout> | undefined;
function sync(from: "editor" | "preview") {
  if (view.value !== "split" || (lock && lock !== from)) return;
  const a = from === "editor" ? editor.value : preview.value;
  const b = from === "editor" ? preview.value : editor.value;
  if (!a || !b) return;
  lock = from;
  clearTimeout(lockTimer);
  lockTimer = setTimeout(() => (lock = null), 100);
  const ratio = a.scrollTop / Math.max(1, a.scrollHeight - a.clientHeight);
  b.scrollTop = ratio * (b.scrollHeight - b.clientHeight);
}

// Links open in the system browser; the app window never navigates.
function openExternal(url: string) {
  Browser.OpenURL(url).catch(() => window.open(url, "_blank", "noopener,noreferrer"));
}
function onPreviewClick(e: MouseEvent) {
  const a = (e.target as HTMLElement | null)?.closest("a");
  if (!a) return;
  e.preventDefault();
  const href = a.getAttribute("href") ?? "";
  if (/^(https?:|mailto:)/i.test(href)) openExternal(href);
}

// Files
async function openFile() {
  const f = await pickTextFile(".md,.markdown,.mdown,.txt");
  if (!f) return;
  text.value = f.text;
  fileName.value = f.name;
}
function flash(msg: string) {
  message.value = msg;
  setTimeout(() => message.value === msg && (message.value = ""), 4000);
}
async function saveMd() {
  const path = await saveFile(`${baseName(fileName.value, t("docName"))}.md`, text.value);
  if (path) flash(t("savedAs", { path }));
}
async function exportHtml() {
  if (!lib.value) return;
  const body = lib.value.render(text.value, { remoteImages: true });
  const doc = standaloneHtml({ title: titleFromMarkdown(text.value, baseName(fileName.value, t("docName"))), body, lang: locale.value });
  const path = await saveFile(`${baseName(fileName.value, t("docName"))}.html`, doc);
  if (path) flash(t("savedAs", { path }));
}
</script>

<template>
  <div class="tool-page">
    <div class="opts-row">
      <div class="tb">
        <button v-for="b in TOOLS" :key="b.a" class="icon-btn" :class="b.cls" :title="b.tip()" :disabled="view === 'preview'" @mousedown.prevent @click="format(b.a)">
          {{ b.label() }}
        </button>
      </div>
      <label class="check" :title="t('remoteImagesTip')"><input v-model="remoteImages" type="checkbox" /> {{ t("remoteImages") }}</label>
      <span class="spacer" />
      <span v-if="message" class="status" :class="failed ? 'danger' : 'muted'" :title="message">{{ message }}</span>
      <div class="seg">
        <button :class="{ on: view === 'edit' }" @click="view = 'edit'">{{ t("viewEdit") }}</button>
        <button :class="{ on: view === 'split' }" @click="view = 'split'">{{ t("viewSplit") }}</button>
        <button :class="{ on: view === 'preview' }" @click="view = 'preview'">{{ t("viewPreview") }}</button>
      </div>
      <button class="btn" @click="openFile">{{ t("open") }}</button>
      <button class="btn" :disabled="!text" @click="saveMd">{{ t("saveMd") }}</button>
      <button class="btn" :disabled="!text || !lib" @click="exportHtml">{{ t("exportHtml") }}</button>
    </div>
    <p v-if="draft !== 'saved'" class="danger hint">{{ draft === "too-large" ? t("draftTooLarge") : t("draftFailed") }}</p>
    <div class="panes" :class="view">
      <div v-show="view !== 'preview'" class="pane">
        <div class="pane-head">{{ t("editor") }}<span class="spacer" /><span class="muted count">{{ text.length.toLocaleString(locale) }} / {{ DRAFT_LIMIT.toLocaleString(locale) }}</span></div>
        <textarea
          ref="editor"
          v-model="text"
          class="mono"
          spellcheck="false"
          autocomplete="off"
          :placeholder="t('placeholder')"
          @scroll.passive="sync('editor')"
          @keydown="onKey"
        />
      </div>
      <div v-show="view !== 'edit'" class="pane">
        <div class="pane-head">{{ t("preview") }}</div>
        <div ref="preview" class="md-preview selectable" @scroll.passive="sync('preview')" @click="onPreviewClick" v-html="html" />
      </div>
    </div>
  </div>
</template>

<style scoped>
.tb {
  display: flex;
  gap: 2px;
}
.tb .b {
  font-weight: 700;
}
.tb .i {
  font-style: italic;
}
.status {
  max-width: 40%;
  overflow: hidden;
  white-space: nowrap;
  text-overflow: ellipsis;
}
.count {
  font-size: 11px;
  font-variant-numeric: tabular-nums;
}
.panes {
  flex: 1;
  min-height: 0;
  display: grid;
  grid-template-columns: 1fr 1fr;
  gap: 12px;
}
.panes.edit,
.panes.preview {
  grid-template-columns: 1fr;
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
  overflow: auto;
  font: 13px/1.65 var(--mono);
  white-space: pre-wrap;
  word-break: break-word;
}
.md-preview {
  flex: 1;
  min-height: 0;
  overflow: auto;
  padding: 12px 18px;
  font-size: 14px;
  line-height: 1.75;
  word-break: break-word;
}
.md-preview :deep(> :first-child) {
  margin-top: 0;
}
.md-preview :deep(h1),
.md-preview :deep(h2),
.md-preview :deep(h3),
.md-preview :deep(h4) {
  line-height: 1.3;
  margin: 1.4em 0 0.5em;
}
.md-preview :deep(h1) {
  font-size: 1.7em;
  padding-bottom: 0.25em;
  border-bottom: 1px solid var(--line);
}
.md-preview :deep(h2) {
  font-size: 1.4em;
  padding-bottom: 0.2em;
  border-bottom: 1px solid var(--line);
}
.md-preview :deep(h3) {
  font-size: 1.15em;
}
.md-preview :deep(p),
.md-preview :deep(ul),
.md-preview :deep(ol),
.md-preview :deep(blockquote),
.md-preview :deep(pre),
.md-preview :deep(table) {
  margin: 0 0 0.9em;
}
.md-preview :deep(a) {
  color: var(--accent);
  cursor: pointer;
}
.md-preview :deep(img) {
  max-width: 100%;
}
.md-preview :deep(img.blocked-img) {
  display: inline-block;
  min-width: 90px;
  min-height: 28px;
  border: 1px dashed var(--line);
  border-radius: 4px;
}
.md-preview :deep(blockquote) {
  margin-left: 0;
  padding: 0 1em;
  color: var(--muted);
  border-left: 3px solid var(--line);
}
.md-preview :deep(code) {
  font: 0.88em var(--mono);
  background: var(--soft);
  padding: 0.15em 0.4em;
  border-radius: 4px;
}
.md-preview :deep(pre) {
  background: var(--soft);
  padding: 10px 14px;
  border-radius: 8px;
  overflow: auto;
  line-height: 1.5;
}
.md-preview :deep(pre code) {
  background: none;
  padding: 0;
}
.md-preview :deep(table) {
  border-collapse: collapse;
  display: block;
  overflow: auto;
}
.md-preview :deep(th),
.md-preview :deep(td) {
  border: 1px solid var(--line);
  padding: 5px 12px;
}
.md-preview :deep(th) {
  background: var(--soft);
}
.md-preview :deep(hr) {
  border: 0;
  border-top: 1px solid var(--line);
}
.md-preview :deep(ul.task-list) {
  list-style: none;
  padding-left: 1.2em;
}
</style>
