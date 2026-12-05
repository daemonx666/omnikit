<script setup lang="ts">
import { computed, ref, shallowRef } from "vue";
import TextPanes from "../../toolkit/TextPanes.vue";
import { useToolI18n } from "../../toolkit/i18n";
import { usePersisted } from "../../toolkit/persisted";
import { saveFile } from "../../toolkit/file";
import { takePendingInput } from "../../../stores/handoff";
import messages from "./messages";
import {
  bytesToBase64,
  bytesToText,
  decodeBase64,
  detectDirection,
  detectImage,
  encodeText,
  EXT,
  toDataUrl,
} from "./base64";

const ID = "dev.base64";
const { t, locale } = useToolI18n(messages);
const MAX_FILE = 32 * 1024 * 1024;
const PREVIEW_CHARS = 200_000;

const input = ref(takePendingInput(ID) ?? "");
const direction = usePersisted<"auto" | "encode" | "decode">(ID, "direction", "auto");
const urlSafe = usePersisted(ID, "urlSafe", false);
const padding = usePersisted(ID, "padding", true);
const asDataUrl = usePersisted(ID, "dataUrl", false);

const file = shallowRef<{ name: string; size: number; bytes: Uint8Array; mime: string } | null>(null);
const fileError = ref("");
const savedPath = ref("");

const fmtSize = (n: number) => (n < 1024 ? `${n} B` : n < 1048576 ? `${(n / 1024).toFixed(1)} KB` : `${(n / 1048576).toFixed(1)} MB`);

function pickFile() {
  const el = document.createElement("input");
  el.type = "file";
  el.onchange = async () => {
    const f = el.files?.[0];
    if (!f) return;
    fileError.value = "";
    savedPath.value = "";
    if (f.size > MAX_FILE) {
      fileError.value = t("fileTooBig", { size: fmtSize(f.size), max: fmtSize(MAX_FILE) });
      return;
    }
    try {
      const bytes = new Uint8Array(await f.arrayBuffer());
      file.value = { name: f.name, size: f.size, bytes, mime: detectImage(bytes) ?? (f.type || "application/octet-stream") };
      input.value = "";
    } catch (e) {
      fileError.value = t("fileReadFailed", { message: e instanceof Error ? e.message : String(e) });
    }
  };
  el.click();
}

const opts = computed(() => ({ urlSafe: urlSafe.value, padding: padding.value }));
const effective = computed<"encode" | "decode">(() =>
  file.value ? "encode" : direction.value === "auto" ? detectDirection(input.value) : direction.value,
);

const encoded = computed(() => {
  if (effective.value !== "encode") return "";
  if (file.value) {
    return asDataUrl.value ? toDataUrl(file.value.bytes, file.value.mime) : bytesToBase64(file.value.bytes, opts.value);
  }
  return encodeText(input.value, opts.value);
});

type DecodedView =
  | { ok: false; reason: "empty" | "chars" | "length" | "padding"; index?: number }
  | { ok: true; bytes: Uint8Array; text: string | null; mime: string | null };
const decoded = computed<DecodedView | null>(() => {
  if (effective.value !== "decode" || !input.value.trim()) return null;
  const d = decodeBase64(input.value);
  if (!d.ok) return d;
  return { ok: true, bytes: d.bytes, text: bytesToText(d.bytes), mime: detectImage(d.bytes) };
});

const output = computed(() => {
  if (effective.value === "encode") return encoded.value;
  const d = decoded.value;
  return d && d.ok && d.text !== null ? d.text : "";
});
const shown = computed(() => (output.value.length > PREVIEW_CHARS ? output.value.slice(0, PREVIEW_CHARS) : output.value));
const imageUrl = computed(() => {
  const d = decoded.value;
  return d && d.ok && d.mime ? toDataUrl(d.bytes, d.mime) : "";
});

const error = computed(() => {
  if (fileError.value) return fileError.value;
  const d = decoded.value;
  if (!d || d.ok) return "";
  if (d.reason === "chars") return t("errChars", { index: (d.index ?? 0) + 1 });
  if (d.reason === "length") return t("errLength");
  if (d.reason === "padding") return t("errPadding");
  return "";
});

const status = computed(() => {
  if (error.value) return error.value;
  if (savedPath.value) return t("saved", { path: savedPath.value });
  const auto = direction.value === "auto" && !file.value;
  if (effective.value === "encode") {
    if (!file.value && !input.value) return "";
    const n = output.value.length.toLocaleString(locale.value);
    return file.value ? t("encodedFile", { n }) : t(auto ? "encodedAuto" : "encoded", { n });
  }
  const d = decoded.value;
  if (!d || !d.ok) return "";
  return t(auto ? "decodedAuto" : "decoded", { n: d.bytes.length.toLocaleString(locale.value) });
});

const hasBytes = computed(() => !!decoded.value?.ok);
async function save() {
  const d = decoded.value;
  if (!d || !d.ok) return;
  const name = d.mime ? `decoded.${EXT[d.mime] ?? "bin"}` : d.text !== null ? "decoded.txt" : "decoded.bin";
  const p = await saveFile(name, d.bytes);
  if (p) savedPath.value = p;
}
function onInput(v: string) {
  input.value = v;
  savedPath.value = "";
}
const DIRS = [
  { v: "auto", key: "auto" },
  { v: "encode", key: "encode" },
  { v: "decode", key: "decode" },
] as const;
</script>

<template>
  <TextPanes
    :model-value="input"
    :output="output"
    :status="status"
    :error="!!error"
    :swap="!file"
    :placeholder="t('empty')"
    @update:model-value="onInput"
  >
    <template #options>
      <div class="seg">
        <button
          v-for="d in DIRS"
          :key="d.v"
          :class="{ on: (file ? 'encode' : direction) === d.v }"
          :disabled="!!file && d.v !== 'encode'"
          @click="direction = d.v"
        >
          {{ t(d.key) }}
        </button>
      </div>
      <label class="check"><input v-model="urlSafe" type="checkbox" /> {{ t("urlSafe") }}</label>
      <label class="check"><input v-model="padding" type="checkbox" /> {{ t("padding") }}</label>
      <label v-if="file" class="check"><input v-model="asDataUrl" type="checkbox" /> {{ t("dataUrl") }}</label>
    </template>
    <template #input-actions>
      <span v-if="file" class="muted file-chip" :title="file.name">{{ t("fileInfo", { name: file.name, size: fmtSize(file.size) }) }}</span>
      <button v-if="file" class="icon-btn" @click="file = null">{{ t("removeFile") }}</button>
      <button class="icon-btn" @click="pickFile">{{ t("pickFile") }}</button>
    </template>
    <template #output-actions>
      <button v-if="hasBytes" class="icon-btn" @click="save">{{ t("saveFile") }}</button>
    </template>
    <template #output>
      <div class="out-body">
        <div v-if="imageUrl && decoded && decoded.ok" class="preview">
          <img :src="imageUrl" alt="" />
          <small class="muted">{{ t("image", { mime: decoded.mime ?? '', n: decoded.bytes.length.toLocaleString(locale) }) }}</small>
        </div>
        <p v-else-if="decoded && decoded.ok && decoded.text === null" class="muted notice">
          {{ t("binary", { n: decoded.bytes.length.toLocaleString(locale) }) }}
        </p>
        <pre v-else class="out selectable mono wrap">{{ shown }}</pre>
        <p v-if="output.length > PREVIEW_CHARS" class="hint notice">{{ t("truncated", { n: PREVIEW_CHARS.toLocaleString(locale) }) }}</p>
      </div>
    </template>
    <template #footer>
      <p class="hint">{{ t("note") }}</p>
    </template>
  </TextPanes>
</template>

<style scoped>
.file-chip {
  max-width: 220px;
  overflow: hidden;
  white-space: nowrap;
  text-overflow: ellipsis;
}
.out-body {
  flex: 1;
  min-height: 0;
  display: flex;
  flex-direction: column;
  overflow: auto;
}
.out {
  flex: 1;
  margin: 0;
  padding: 10px 12px;
  font: 12.5px/1.55 var(--mono);
  white-space: pre-wrap;
  word-break: break-all;
}
.notice {
  padding: 10px 12px;
  margin: 0;
}
.preview {
  flex: 1;
  min-height: 0;
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 6px;
  padding: 10px;
}
.preview img {
  max-width: 100%;
  max-height: 100%;
  min-height: 0;
  object-fit: contain;
  background: var(--soft);
  border-radius: 6px;
}
</style>
