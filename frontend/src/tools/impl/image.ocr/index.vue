<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref } from "vue";
import FileBatch, { type BatchItem } from "../../toolkit/FileBatch.vue";
import CopyButton from "../../toolkit/CopyButton.vue";
import { isInApp } from "../../../stores/settings";
import { usePersisted } from "../../toolkit/persisted";
import { useToolI18n } from "../../toolkit/i18n";
import * as Vision from "../../../../bindings/github.com/daemonx666/omnikit/internal/tools/visiontools/service";
import type { OcrEngineInfo, OcrOptions, OcrResult } from "../../../../bindings/github.com/daemonx666/omnikit/internal/tools/visiontools/models";
import OcrText from "./OcrText.vue";
import messages from "./messages";
import { blobToBase64, chosenLanguages, combineTexts, languageLabel, sortLanguages, textOf, type JoinMode } from "./logic";

const ID = "image.ocr";
const EXTS = ["jpg", "jpeg", "png", "webp", "gif", "bmp", "tif", "tiff", "avif", "heic", "heif"];
const { t, locale } = useToolI18n(messages);

const o = usePersisted(ID, "opts", {
  level: "accurate" as "accurate" | "fast",
  langMode: "auto" as "auto" | "custom",
  langs: ["zh-Hans", "en-US"] as string[],
  correction: true,
  join: "lines" as JoinMode,
  saveTxt: false,
});

const info = ref<OcrEngineInfo | null>(null);
const supported = computed(() => info.value?.languages ?? []);
const langList = computed(() => sortLanguages(supported.value));
const isApple = computed(() => info.value?.engine === "Apple Vision");
const unsupported = computed(() => info.value !== null && !info.value.supported);
const noChinese = computed(() => !isApple.value && info.value?.supported && !supported.value.some((l) => l.toLowerCase().startsWith("zh")));

const options = computed<OcrOptions>(() => ({
  level: o.value.level,
  languages: chosenLanguages(o.value.langMode, o.value.langs, supported.value),
  correction: o.value.correction,
  join: o.value.saveTxt ? o.value.join : "lines", // display-only otherwise; keeping it out avoids resetting results when toggled
  saveTxt: o.value.saveTxt,
}));
const canStart = computed(() => !unsupported.value && (o.value.langMode === "auto" || options.value.languages!.length > 0));

function toggleLang(tag: string, on: boolean) {
  o.value.langs = on ? [...new Set([...o.value.langs, tag])] : o.value.langs.filter((x) => x !== tag);
}

const items = ref<BatchItem[]>([]);
const done = computed(() => items.value.filter((x) => x.status === "done"));
const resultOf = (x: BatchItem) => x.result?.data as OcrResult | undefined;

// Clipboard images (screenshots): recognized right away, shown below the file list.
interface Pasted {
  id: number;
  thumb: string;
  time: string;
  status: "running" | "done" | "failed";
  result?: OcrResult | null;
  error?: string;
}
const pasted = ref<Pasted[]>([]);
let seq = 0;
const pasteError = ref("");

async function recognizeBlob(blob: Blob) {
  const entry: Pasted = { id: ++seq, thumb: URL.createObjectURL(blob), time: new Date().toLocaleTimeString(locale.value), status: "running" };
  pasted.value.unshift(entry);
  const row = pasted.value[0];
  try {
    row.result = await Vision.OcrImageBytes(await blobToBase64(blob), options.value);
    row.status = "done";
  } catch (e) {
    row.error = String((e as Error)?.message ?? e);
    row.status = "failed";
  }
}
function removePasted(id: number) {
  const i = pasted.value.findIndex((p) => p.id === id);
  if (i >= 0) {
    URL.revokeObjectURL(pasted.value[i].thumb);
    pasted.value.splice(i, 1);
  }
}

function onPaste(e: ClipboardEvent) {
  const files = Array.from(e.clipboardData?.items ?? [])
    .filter((it) => it.kind === "file" && it.type.startsWith("image/"))
    .map((it) => it.getAsFile())
    .filter((f): f is File => !!f);
  if (!files.length || !canStart.value) return;
  e.preventDefault();
  files.forEach((f) => void recognizeBlob(f));
}
async function pasteButton() {
  pasteError.value = "";
  try {
    const clip = await navigator.clipboard.read();
    let found = false;
    for (const c of clip) {
      const type = c.types.find((x) => x.startsWith("image/"));
      if (type) {
        found = true;
        await recognizeBlob(await c.getType(type));
      }
    }
    if (!found) pasteError.value = t("pasteFailed");
  } catch {
    pasteError.value = t("pasteFailed");
  }
}

const allText = computed(() =>
  combineTexts([
    ...done.value.map((x) => ({ name: x.name, text: textOf(resultOf(x), o.value.join) })),
    ...pasted.value.filter((p) => p.status === "done").map((p) => ({ name: t("clipboard"), text: textOf(p.result, o.value.join) })),
  ]),
);

onMounted(async () => {
  window.addEventListener("paste", onPaste);
  if (!isInApp()) return;
  try {
    info.value = await Vision.OcrInfo();
  } catch (e) {
    info.value = { engine: "", supported: false, languages: [], autoDetect: false, error: String((e as Error)?.message ?? e) };
  }
});
onUnmounted(() => {
  window.removeEventListener("paste", onPaste);
  pasted.value.forEach((p) => URL.revokeObjectURL(p.thumb));
});
</script>

<template>
  <FileBatch :tool-id="ID" :exts="EXTS" :options="options" thumbs :can-start="canStart" :start-label="t('start')" @files="items = $event" @finished="items = [...$event]">
    <template #row="{ item }">
      <div v-if="item.status === 'done'" class="fb-detail">
        <OcrText :result="resultOf(item)" :join="o.join" />
      </div>
    </template>

    <template #list-extra>
      <template v-for="p in pasted" :key="p.id">
        <div class="pr-row">
          <span class="pr-thumb" :style="{ backgroundImage: `url(${p.thumb})` }" />
          <span class="pr-name">{{ t("pasted", { time: p.time }) }}</span>
          <span v-if="p.status === 'running'" class="muted">{{ t("recognizing") }}</span>
          <span v-else-if="p.status === 'failed'" class="danger pr-err" :title="p.error">{{ p.error }}</span>
          <span class="spacer" />
          <button class="icon-btn" :title="t('remove')" @click="removePasted(p.id)">×</button>
        </div>
        <div v-if="p.status === 'done'" class="pr-detail"><OcrText :result="p.result" :join="o.join" /></div>
      </template>
    </template>

    <template #options>
      <p v-if="info?.supported" class="engine"><span class="muted">{{ t("engine") }}</span><br /><b>{{ info.engine }}</b></p>
      <p v-if="unsupported" class="hint danger">{{ t("engineUnsupported", { error: info?.error ?? "" }) }}</p>

      <div v-if="isApple" class="field">
        <span class="label">{{ t("level") }}</span>
        <div class="seg">
          <button :class="{ on: o.level === 'accurate' }" @click="o.level = 'accurate'">{{ t("accurate") }}</button>
          <button :class="{ on: o.level === 'fast' }" @click="o.level = 'fast'">{{ t("fast") }}</button>
        </div>
        <p v-if="o.level === 'fast'" class="hint">{{ t("fastNote") }}</p>
      </div>

      <div class="field">
        <span class="label">{{ t("languages") }}</span>
        <label class="check"><input v-model="o.langMode" type="radio" value="auto" /> {{ isApple ? t("langAuto") : t("langAutoWin") }}</label>
        <label class="check"><input v-model="o.langMode" type="radio" value="custom" /> {{ t("langCustom") }}</label>
        <div v-if="o.langMode === 'custom'" class="langs">
          <label v-for="l in langList" :key="l" class="check">
            <input type="checkbox" :checked="o.langs.includes(l)" @change="toggleLang(l, ($event.target as HTMLInputElement).checked)" />
            {{ languageLabel(l, locale) }}
          </label>
        </div>
        <p v-if="o.langMode === 'custom' && !isApple" class="hint">{{ t("langWinNote") }}</p>
        <p v-if="noChinese" class="hint">{{ t("winAddLang") }}</p>
      </div>

      <label v-if="isApple" class="check opt"><input v-model="o.correction" type="checkbox" /> {{ t("correction") }}</label>

      <div class="field">
        <span class="label">{{ t("join") }}</span>
        <div class="seg">
          <button :class="{ on: o.join === 'lines' }" @click="o.join = 'lines'">{{ t("joinLines") }}</button>
          <button :class="{ on: o.join === 'paragraphs' }" @click="o.join = 'paragraphs'">{{ t("joinParagraphs") }}</button>
        </div>
      </div>

      <label class="check opt"><input v-model="o.saveTxt" type="checkbox" /> {{ t("saveTxt") }}</label>

      <div class="actions">
        <button class="btn" :disabled="!canStart" @click="pasteButton">{{ t("paste") }}</button>
        <CopyButton :text="allText" :label="t('copyAll')" />
      </div>
      <p v-if="pasteError" class="hint danger">{{ pasteError }}</p>
      <p class="hint">{{ t("pasteHint") }}</p>
      <p class="hint">{{ t("hint") }}</p>
    </template>
  </FileBatch>
</template>

<style scoped>
.engine {
  margin: 0 0 12px;
  font-size: 13px;
}
.langs {
  display: flex;
  flex-direction: column;
  gap: 3px;
  max-height: 120px;
  overflow: auto;
  padding: 6px 8px;
  border: 1px solid var(--line);
  border-radius: 6px;
  background: var(--panel);
  margin-top: 2px;
}
.opt {
  display: flex;
  margin-bottom: 12px;
}
.actions {
  display: flex;
  flex-direction: column;
  gap: 6px;
  margin-bottom: 8px;
}
.pr-row {
  display: flex;
  align-items: center;
  gap: 10px;
  padding: 6px 10px;
  border-bottom: 1px solid var(--line);
  min-height: 40px;
}
.pr-thumb {
  width: 36px;
  height: 28px;
  flex: none;
  border-radius: 4px;
  background: var(--soft) center / cover no-repeat;
}
.pr-name {
  white-space: nowrap;
}
.pr-err {
  font-size: 12px;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.pr-detail {
  padding: 6px 10px 8px 56px;
  border-bottom: 1px solid var(--line);
}
</style>
