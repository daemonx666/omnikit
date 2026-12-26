<script setup lang="ts">
import { computed, getCurrentInstance, onBeforeUnmount, onMounted, reactive, ref, shallowRef, watch } from "vue";
import Icon from "../../../workbench/Icon.vue";
import { receiveFiles } from "../../../workbench/tools/openFiles";
import { takePendingInput } from "../../../stores/handoff";
import { isInApp } from "../../../stores/settings";
import TextPanes from "../../toolkit/TextPanes.vue";
import { readText } from "../../toolkit/clipboard";
import { baseName, onFilesDropped, pickFiles, readFileBytes } from "../../toolkit/files";
import { useToolI18n } from "../../toolkit/i18n";
import messages from "./messages";
import {
  BatchError,
  decodeFile,
  DEFAULT_OPTIONS,
  delimiterText,
  MAX_INPUT_BYTES,
  PRESETS,
  presetOptions,
  processBatch,
  validateInput,
  type BatchCode,
  type BatchOptions,
  type BatchResult,
  type Preset,
  type SplitMode,
} from "./logic";

const { t, locale } = useToolI18n(messages);
const ID = "text.batch";
const ROOT = `text-batch-${getCurrentInstance()?.uid ?? "workspace"}`;
const root = ref<HTMLElement>();
const picker = ref<HTMLInputElement>();
const input = ref(takePendingInput(ID) ?? "");
const options = reactive<BatchOptions>({ ...DEFAULT_OPTIONS });
const result = shallowRef<BatchResult | null>(null);
const pending = ref(false);
const loading = ref(false);
const error = ref("");
const notice = ref("");
const fileName = ref("");
const fileSource = ref("");
const showDecorate = ref(false);
let worker: Worker | null = null;
let timer: ReturnType<typeof setTimeout> | undefined;
let watchdog: ReturnType<typeof setTimeout> | undefined;
let generation = 0;
let loadGeneration = 0;
let disposed = false;
let offDrop = () => {};
const splitModes: SplitMode[] = ["lines", "comma", "semicolon", "tab", "whitespace", "custom"];
const activePreset = computed(() => PRESETS.find((id) => JSON.stringify(options) === JSON.stringify(presetOptions(id))));
const output = computed(() => result.value?.output ?? "");
const status = computed(() =>
  loading.value
    ? t("loading")
    : pending.value
      ? t("processing")
      : error.value
        ? t("stopped")
        : result.value
          ? t("ready")
          : "",
);
const filename = computed(() =>
  options.format === "json" ? "batch.json" : options.format === "sql" ? "batch.sql" : "batch.txt",
);
const preview = computed(() => {
  const source = output.value;
  let end = Math.min(80_000, source.length);
  let lines = 1;
  for (let i = 0; i < end; i++)
    if (source[i] === "\n" && ++lines > 1000) {
      end = i;
      break;
    }
  if (end && /[\uD800-\uDBFF]/u.test(source[end - 1])) end--;
  return { text: source.slice(0, end), clipped: end < source.length };
});
const sample = computed(() => {
  const separator =
    options.split === "lines"
      ? "\n"
      : options.split === "comma"
        ? ","
        : options.split === "semicolon"
          ? ";"
          : options.split === "tab"
            ? "\t"
            : options.split === "custom"
              ? delimiterText(options.inputDelimiter) || "|"
              : " ";
  return [" 001 ", "API-10", "api-2", "API-10", "", "O'Brien", "9007199254740993"].join(separator);
});
function describe(code: string) {
  const known: (BatchCode | "workerUnavailable" | "timeout" | "failed")[] = [
    "inputLimit",
    "itemLimit",
    "outputLimit",
    "invalidDelimited",
    "invalidDelimiter",
    "invalidOptions",
    "emptySql",
    "invalidUtf8",
    "binary",
    "workerUnavailable",
    "timeout",
    "failed",
  ];
  return t(known.includes(code as BatchCode) ? (code as BatchCode | "workerUnavailable" | "timeout" | "failed") : "failed");
}
function preset(id: Preset) {
  Object.assign(options, presetOptions(id));
  if (id === "number") showDecorate.value = true;
}
function schedule() {
  const request = ++generation;
  clearTimeout(timer);
  clearTimeout(watchdog);
  worker?.terminate();
  worker = null;
  result.value = null;
  error.value = "";
  notice.value = "";
  if (!input.value) {
    pending.value = false;
    return;
  }
  pending.value = true;
  timer = setTimeout(
    () => {
      if (disposed || request !== generation) return;
      const source = input.value;
      const config = { ...options };
      let settled = false;
      const finish = (reply: { result?: BatchResult; error?: string }) => {
        if (disposed || request !== generation || settled) return;
        settled = true;
        clearTimeout(watchdog);
        worker?.terminate();
        worker = null;
        pending.value = false;
        if (reply.error || !reply.result) error.value = describe(reply.error ?? "failed");
        else result.value = reply.result;
      };
      try {
        worker = new Worker(new URL("./batch.worker.ts", import.meta.url), { type: "module" });
        worker.onmessage = (event: MessageEvent<{ result?: BatchResult; error?: string }>) => finish(event.data);
        worker.onerror = () => finish({ error: "failed" });
        watchdog = setTimeout(() => finish({ error: "timeout" }), 5000);
        worker.postMessage({ source, options: config });
      } catch {
        if (source.length > 40_000) {
          finish({ error: "workerUnavailable" });
          return;
        }
        try {
          finish({ result: processBatch(source, config) });
        } catch (failure) {
          finish({ error: failure instanceof BatchError ? failure.code : "failed" });
        }
      }
    },
    input.value.length > 40_000 ? 250 : 70,
  );
}
function checkPaste(event: ClipboardEvent) {
  if (!(event.target instanceof HTMLTextAreaElement)) return;
  const text = event.clipboardData?.getData("text/plain");
  if (text === undefined) return;
  const editor = event.target;
  try {
    validateInput(editor.value.slice(0, editor.selectionStart) + text + editor.value.slice(editor.selectionEnd));
  } catch (failure) {
    event.preventDefault();
    notice.value = describe(failure instanceof BatchError ? failure.code : "failed");
  }
}
async function loadFiles(files: (File | string)[]) {
  if (!files.length) return;
  if (files.length !== 1) {
    notice.value = t("oneFile");
    return;
  }
  const request = ++loadGeneration;
  loading.value = true;
  try {
    const file = files[0];
    if (typeof file !== "string" && file.size > MAX_INPUT_BYTES) throw new BatchError("inputLimit");
    const bytes =
      typeof file === "string" ? await readFileBytes(file, MAX_INPUT_BYTES) : new Uint8Array(await file.arrayBuffer());
    const text = decodeFile(bytes);
    if (disposed || request !== loadGeneration) return;
    fileName.value = typeof file === "string" ? baseName(file) : file.name;
    fileSource.value = text;
    if (/\.csv$/iu.test(fileName.value)) options.split = "comma";
    else if (/\.tsv$/iu.test(fileName.value)) options.split = "tab";
    input.value = text;
    notice.value = "";
  } catch (failure) {
    if (!disposed && request === loadGeneration)
      notice.value =
        failure instanceof BatchError
          ? describe(failure.code)
          : /too large/iu.test(String(failure))
            ? t("inputLimit")
            : t("readFailed");
  } finally {
    if (request === loadGeneration) loading.value = false;
  }
}
async function choose() {
  if (loading.value) return;
  if (!isInApp()) {
    picker.value?.click();
    return;
  }
  try {
    await loadFiles(await pickFiles({ multiple: false, title: t("open") }));
  } catch {
    notice.value = t("readFailed");
  }
}
function browserFiles(event: Event) {
  const element = event.target as HTMLInputElement;
  const files = Array.from(element.files ?? []);
  element.value = "";
  void loadFiles(files);
}
function drop(event: DragEvent) {
  const files = Array.from(event.dataTransfer?.files ?? []);
  if (!files.length) return;
  event.preventDefault();
  event.stopPropagation();
  if (!isInApp()) void loadFiles(files);
}
function drag(event: DragEvent) {
  if (event.dataTransfer?.types.includes("Files")) event.preventDefault();
}
async function paste() {
  const request = ++loadGeneration;
  loading.value = true;
  try {
    if (!isInApp() && !navigator.clipboard?.readText) throw new Error("clipboard");
    const text = await readText();
    if (disposed || request !== loadGeneration) return;
    if (!text) {
      notice.value = t("clipboardEmpty");
      return;
    }
    validateInput(text);
    input.value = text;
    fileName.value = "";
    fileSource.value = "";
  } catch (failure) {
    if (!disposed && request === loadGeneration)
      notice.value = failure instanceof BatchError ? describe(failure.code) : t("clipboardFailed");
  } finally {
    if (request === loadGeneration) loading.value = false;
  }
}
watch([input, options], schedule, { deep: true, immediate: true });
onMounted(() => {
  const incoming = receiveFiles(ID);
  if (incoming.length) void loadFiles(incoming);
  offDrop = onFilesDropped(({ target, paths }) => {
    if (target === ROOT && root.value && !root.value.closest("[inert]")) void loadFiles(paths);
  });
});
onBeforeUnmount(() => {
  disposed = true;
  generation++;
  loadGeneration++;
  clearTimeout(timer);
  clearTimeout(watchdog);
  worker?.terminate();
  offDrop();
});
</script>

<template>
  <section
    :id="ROOT"
    ref="root"
    class="batch-page tool-page"
    data-file-drop-target
    @dragover="drag"
    @drop="drop"
    @paste.capture="checkPaste"
  >
    <input ref="picker" class="file-input" type="file" @change="browserFiles" />
    <span class="sr" role="status">{{
      loading ? t("loading") : pending ? t("processing") : error ? t("stopped") : ""
    }}</span>
    <nav class="presets" :aria-label="t('presets')">
      <button v-for="id in PRESETS" :key="id" :aria-pressed="activePreset === id" @click="preset(id)">{{ t(id) }}</button
      ><span class="spacer" /><span class="local"><Icon name="shield-check" :size="12" />{{ t("local") }}</span>
    </nav>
    <section class="settings pane">
      <div class="settings-row">
        <label class="control"
          ><span>{{ t("split") }}</span
          ><select v-model="options.split">
            <option v-for="mode in splitModes" :key="mode" :value="mode">{{ t(mode) }}</option>
          </select></label
        >
        <input
          v-if="options.split === 'custom'"
          v-model="options.inputDelimiter"
          class="custom-delimiter"
          :aria-label="t('delimiter')"
          :title="t('delimiterHint')"
          placeholder="|"
          spellcheck="false"
        />
        <span class="flow"><Icon name="arrow-right" :size="13" /></span>
        <label class="control"
          ><span>{{ t("format") }}</span
          ><select v-model="options.format">
            <option value="lines">{{ t("formatLines") }}</option>
            <option value="join">{{ t("join") }}</option>
            <option value="json">{{ t("formatJson") }}</option>
            <option value="sql">{{ t("formatSql") }}</option>
          </select></label
        >
        <input
          v-if="options.format === 'join'"
          v-model="options.outputDelimiter"
          class="custom-delimiter"
          :aria-label="t('outputDelimiter')"
          :title="t('escapeHint')"
          placeholder=", "
          spellcheck="false"
        />
        <span class="spacer" /><button
          class="decorate-toggle"
          :class="{ active: showDecorate || options.numbered || options.prefix || options.suffix }"
          :aria-expanded="showDecorate"
          @click="showDecorate = !showDecorate"
        >
          <Icon name="text-cursor" :size="13" />{{ t("decorate") }}
        </button>
      </div>
      <div class="settings-row cleaning">
        <label class="check"><input v-model="options.trim" type="checkbox" />{{ t("trim") }}</label
        ><label class="check"><input v-model="options.removeBlank" type="checkbox" />{{ t("removeBlank") }}</label
        ><label class="check"><input v-model="options.deduplicate" type="checkbox" />{{ t("deduplicate") }}</label
        ><label class="check" :title="t('ignoreCaseHint')"
          ><input
            v-model="options.ignoreCase"
            type="checkbox"
            :disabled="!options.deduplicate && options.sort === 'keep'"
          />{{ t("ignoreCase") }}</label
        >
        <span class="spacer" /><select v-model="options.sort" :aria-label="t('sort')">
          <option value="keep">{{ t("keep") }}</option>
          <option value="asc">{{ t("asc") }}</option>
          <option value="desc">{{ t("desc") }}</option>
        </select>
      </div>
      <div v-if="showDecorate" class="decorations settings-row">
        <label class="control affix"
          ><span>{{ t("prefix") }}</span
          ><input v-model="options.prefix" spellcheck="false" /></label
        ><label class="control affix"
          ><span>{{ t("suffix") }}</span
          ><input v-model="options.suffix" spellcheck="false"
        /></label>
        <label class="check" :title="t('numberHint')"
          ><input v-model="options.numbered" type="checkbox" />{{ t("numbered") }}</label
        >
        <template v-if="options.numbered"
          ><label class="control number-control"
            ><span>{{ t("numberStart") }}</span
            ><input v-model.number="options.numberStart" type="number" min="0" step="1" /></label
          ><label class="control number-control"
            ><span>{{ t("numberWidth") }}</span
            ><input v-model.number="options.numberWidth" type="number" min="0" max="16" step="1" /></label
          ><input
            v-model="options.numberSeparator"
            class="number-separator"
            :aria-label="t('numberSeparator')"
            :title="t('numberSeparator')"
            spellcheck="false"
        /></template>
      </div>
    </section>
    <p v-if="error || notice" class="notice" role="alert"><Icon name="circle-alert" :size="14" />{{ error || notice }}</p>
    <TextPanes
      v-model="input"
      :output="output"
      :status="status"
      :error="!!error"
      :sample="sample"
      :placeholder="t('placeholder')"
      :input-label="t('input')"
      :output-label="t('output')"
      :filename="filename"
      :swap="!result || result.outputBytes <= MAX_INPUT_BYTES"
      :inert="loading || undefined"
    >
      <template #options
        ><span
          v-if="result"
          class="counts"
          :title="t('removed', { blank: result.blankRemoved, duplicate: result.duplicatesRemoved })"
          >{{
            t("count", {
              before: result.inputCount.toLocaleString(locale),
              after: result.outputCount.toLocaleString(locale),
            })
          }}</span
        ><span v-if="result && (result.blankRemoved || result.duplicatesRemoved)" class="removed">{{
          t("removed", { blank: result.blankRemoved, duplicate: result.duplicatesRemoved })
        }}</span></template
      >
      <template #input-actions
        ><span v-if="fileName" class="filename" :title="fileName">{{ fileName }}{{ input !== fileSource ? " •" : "" }}</span
        ><button class="icon-btn" :disabled="loading" :title="t('paste')" :aria-label="t('paste')" @click="paste">
          <Icon name="clipboard-copy" :size="14" /></button
        ><button class="icon-btn" :disabled="loading" :title="t('open')" :aria-label="t('open')" @click="choose">
          <Icon name="folder-open" :size="14" /></button
      ></template>
      <template #output>
        <pre v-if="output" class="batch-output selectable">{{ preview.text }}{{ preview.clipped ? "\n…" : "" }}</pre>
        <div v-else class="output-empty">
          <Icon name="list-filter" :size="24" /><span>{{ result ? t("emptyResult") : t("outputReady") }}</span
          ><button v-if="!input" class="btn" @click="input = sample">{{ t("trySample") }}</button>
        </div></template
      >
      <template #footer
        ><div class="footer">
          <span v-if="preview.clipped" class="preview-note">{{ t("preview") }}</span
          ><span v-else-if="options.format === 'sql'">{{ t("sqlHint") }}</span
          ><span v-else-if="options.format === 'json'">{{ t("jsonHint") }}</span
          ><span v-else-if="options.format === 'join'">{{ t("joinHint") }}</span
          ><span v-else>{{ t("limits") }}</span>
        </div></template
      >
    </TextPanes>
  </section>
</template>

<style scoped>
.batch-page {
  gap: 10px;
  min-width: 0;
  container-type: inline-size;
  overflow: auto;
}
.file-input {
  display: none;
}
.sr {
  position: absolute;
  width: 1px;
  height: 1px;
  overflow: hidden;
  clip-path: inset(50%);
}
.presets {
  display: flex;
  align-items: center;
  gap: 4px;
  flex-wrap: wrap;
  flex-shrink: 0;
}
.presets button {
  padding: 5px 10px;
  min-height: 29px;
  border: 1px solid transparent;
  border-radius: 7px;
  background: transparent;
  color: var(--muted);
  font-size: 11px;
  transition:
    background-color 140ms,
    color 140ms;
}
.presets button:hover {
  color: var(--text);
  background: var(--soft);
}
.presets button[aria-pressed="true"] {
  color: var(--accent);
  background: var(--accent-soft);
}
.local {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  color: var(--muted);
  font-size: 10px;
  white-space: nowrap;
}
.settings {
  flex: none;
  border-radius: 10px;
  padding: 9px 11px;
  gap: 8px;
}
.settings-row {
  display: flex;
  align-items: center;
  gap: 9px 13px;
  flex-wrap: wrap;
  min-height: 28px;
}
.control {
  display: inline-flex;
  align-items: center;
  gap: 7px;
  color: var(--muted);
  font-size: 10px;
}
.batch-page input:not([type="checkbox"]),
.batch-page select {
  min-width: 0;
  min-height: 28px;
  padding: 4px 7px;
  border: 1px solid var(--line);
  border-radius: 6px;
  background: var(--panel);
  color: var(--text);
  font-size: 11px;
}
.batch-page select {
  max-width: 175px;
}
.check {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  color: var(--muted);
  font-size: 11px;
  white-space: nowrap;
}
.check input {
  width: 12px;
  height: 12px;
  margin: 0;
  accent-color: var(--accent);
}
.check:has(input:disabled) {
  opacity: 0.5;
}
.flow {
  display: inline-flex;
  align-items: center;
  color: var(--muted);
}
.custom-delimiter {
  width: 82px;
  font-family: var(--mono);
}
.decorate-toggle {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  min-height: 27px;
  padding: 4px 7px;
  border: 0;
  border-radius: 6px;
  color: var(--muted);
  background: transparent;
  font-size: 11px;
}
.decorate-toggle:hover,
.decorate-toggle.active {
  color: var(--accent);
  background: var(--accent-soft);
}
.decorations {
  padding-top: 8px;
  border-top: 1px solid var(--line);
  gap: 8px 11px;
}
.affix {
  flex: 1;
  min-width: 130px;
}
.affix input {
  width: 100%;
  max-width: 160px;
  flex: 1;
  font-family: var(--mono);
}
.number-control input {
  width: 63px;
  font-family: var(--mono);
}
.number-separator {
  width: 45px;
  font-family: var(--mono);
}
.notice {
  display: flex;
  gap: 7px;
  align-items: flex-start;
  margin: 0;
  padding: 7px 10px;
  border: 1px solid color-mix(in srgb, var(--danger) 18%, var(--line));
  border-radius: 7px;
  background: color-mix(in srgb, var(--danger) 5%, var(--panel));
  color: var(--danger);
  font-size: 11px;
  line-height: 1.6;
}
.batch-page :deep(.text-panes) {
  min-height: 235px;
}
.batch-page :deep(.pane) {
  border-radius: 10px;
}
.batch-page :deep(.opts-row) {
  min-height: 27px;
  gap: 6px 10px;
}
.batch-page :deep(.compare) {
  font-size: 10px;
}
.batch-page :deep(.status) {
  font-size: 10px;
  color: var(--muted);
}
.batch-page :deep(.status.danger) {
  color: var(--danger);
}
.batch-page :deep(.pane-head) {
  min-height: 36px;
  padding: 5px 8px 5px 12px;
  font-size: 11px;
}
.batch-page :deep(.out:empty) {
  background: transparent;
}
.batch-page :deep(textarea) {
  padding: 12px 14px;
  font: 12px/1.7 var(--mono);
}
.counts {
  color: var(--text);
  font: 11px var(--mono);
  font-variant-numeric: tabular-nums;
}
.removed {
  color: var(--muted);
  font-size: 10px;
}
.filename {
  color: var(--muted);
  font: 9px var(--mono);
  max-width: 100px;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.batch-output {
  flex: 1;
  min-height: 0;
  margin: 0;
  padding: 12px 14px;
  overflow: auto;
  font: 12px/1.7 var(--mono);
  white-space: pre-wrap;
  overflow-wrap: anywhere;
  tab-size: 2;
  scrollbar-width: thin;
}
.output-empty {
  flex: 1;
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: 12px;
  padding: 20px;
  color: var(--muted);
  font-size: 11px;
  text-align: center;
}
.output-empty > .wb-icon {
  color: var(--accent);
  opacity: 0.75;
}
.output-empty .btn {
  font-size: 11px;
}
.footer {
  min-height: 16px;
  color: var(--muted);
  font-size: 10px;
  line-height: 1.5;
}
.preview-note {
  color: var(--accent);
}
.batch-page button:focus-visible,
.batch-page input:focus-visible,
.batch-page select:focus-visible {
  outline: 2px solid var(--accent);
  outline-offset: 1px;
}
.batch-page.file-drop-target-active .settings {
  outline: 2px solid var(--accent);
  outline-offset: -2px;
  background: var(--accent-soft);
}
@container (max-width: 750px) {
  .removed,
  .local {
    display: none;
  }
  .presets button {
    padding-inline: 8px;
    font-size: 10px;
  }
  .settings-row {
    gap: 7px 9px;
  }
  .check {
    font-size: 10px;
  }
  .batch-page select {
    max-width: 150px;
  }
  .filename {
    max-width: 75px;
  }
}
@container (max-width: 500px) {
  .settings {
    padding: 8px;
  }
  .settings-row {
    gap: 7px;
  }
  .control {
    gap: 5px;
  }
  .cleaning .spacer {
    display: none;
  }
  .cleaning select {
    margin-left: auto;
  }
  .affix {
    flex: 1 1 40%;
    min-width: 110px;
  }
  .decorations {
    gap: 7px;
  }
  .footer {
    font-size: 9px;
  }
}
@media (max-height: 680px) {
  .batch-page {
    gap: 8px;
  }
  .settings {
    padding-block: 7px;
    gap: 6px;
  }
  .presets button {
    min-height: 26px;
    padding-block: 4px;
  }
}
@media (prefers-reduced-motion: reduce) {
  .batch-page *,
  .batch-page :deep(*) {
    transition: none !important;
    animation: none !important;
    scroll-behavior: auto !important;
  }
}
</style>
