<script setup lang="ts">
import { computed, ref, watch } from "vue";
import FileBatch, { type BatchItem } from "../../toolkit/FileBatch.vue";
import CopyButton from "../../toolkit/CopyButton.vue";
import ModelPicker from "../../toolkit/ModelPicker.vue";
import NeedProgram from "../../toolkit/NeedProgram.vue";
import { usePersisted } from "../../toolkit/persisted";
import { useToolI18n } from "../../toolkit/i18n";
import { formatDuration } from "../../toolkit/media";
import messages from "./messages";
import { AUDIO_EXTS, LANGS, VIDEO_EXTS, asSttData, errorCode, languageLabel, promptForLanguage } from "./speech";

const ID = "audio.speech-to-text";
const { t, locale } = useToolI18n(messages);
const FORMATS = [
  { id: "txt", label: "fmtTxt" },
  { id: "srt", label: "fmtSrt" },
  { id: "vtt", label: "fmtVtt" },
  { id: "json", label: "fmtJson" },
  { id: "md", label: "fmtMd" },
] as const;

const model = usePersisted(ID, "model", "");
const language = usePersisted(ID, "language", "auto");
const translate = usePersisted(ID, "translate", false);
const prompt = usePersisted(ID, "prompt", "");
const formats = usePersisted<string[]>(ID, "formats", ["txt", "srt"]);

const whisperOk = ref(false);
const ffmpegOk = ref(false);
const readyModel = ref("");
const modelOk = computed(() => !!model.value && readyModel.value === model.value);

watch(language, (l) => (prompt.value = promptForLanguage(l, prompt.value)));
function toggle(id: string, on: boolean) {
  formats.value = on ? [...new Set([...formats.value, id])] : formats.value.filter((x) => x !== id);
}

const options = computed(() => ({
  model: model.value,
  language: language.value,
  translate: translate.value,
  prompt: prompt.value,
  formats: FORMATS.map((f) => f.id).filter((id) => formats.value.includes(id)),
}));
const canStart = computed(() => whisperOk.value && ffmpegOk.value && modelOk.value && options.value.formats.length > 0);
const items = ref<BatchItem[]>([]);

function friendly(x: BatchItem): string {
  const c = errorCode(x.error);
  return c ? t(`err_${c}`) : "";
}
</script>

<template>
  <FileBatch
    :tool-id="ID"
    :exts="[...AUDIO_EXTS, ...VIDEO_EXTS]"
    :options="options"
    :can-start="canStart"
    :start-label="t('start')"
    @files="items = $event"
    @finished="items = [...$event]"
  >
    <template #list-extra>
      <NeedProgram name="whisper-cli" @ready="whisperOk = true" />
      <NeedProgram name="ffmpeg" @ready="ffmpegOk = true" />
    </template>
    <template #row="{ item }">
      <div v-if="item.status === 'failed' && friendly(item)" class="fb-detail danger st-msg">{{ friendly(item) }}</div>
      <div v-else-if="item.status === 'done' && asSttData(item.result?.data)" class="fb-detail st">
        <div class="st-head">
          <span class="muted st-meta">
            {{
              t("meta", {
                lang: languageLabel(asSttData(item.result?.data)!.language, locale, "—"),
                n: asSttData(item.result?.data)!.segments,
                dur: formatDuration(asSttData(item.result?.data)!.duration),
              })
            }}
          </span>
          <CopyButton :text="asSttData(item.result?.data)!.text" />
        </div>
        <pre class="st-text">{{ asSttData(item.result?.data)!.text || t("emptyText") }}</pre>
      </div>
    </template>
    <template #options>
      <ModelPicker v-model="model" group="whisper" :tool-id="ID" @ready="readyModel = $event" />
      <p v-if="!modelOk" class="hint">{{ t("needModel") }}</p>
      <div class="field">
        <label for="st-lang">{{ t("language") }}</label>
        <select id="st-lang" v-model="language">
          <option v-for="l in LANGS" :key="l" :value="l">{{ languageLabel(l, locale, t("auto")) }}</option>
        </select>
      </div>
      <div class="field">
        <label class="check"><input v-model="translate" type="checkbox" /> {{ t("translate") }}</label>
        <p v-if="translate" class="hint">{{ t("translateHint") }}</p>
      </div>
      <div class="field">
        <label for="st-prompt">{{ t("prompt") }}</label>
        <textarea id="st-prompt" v-model="prompt" class="input" rows="3" maxlength="500" :placeholder="t('promptPh')" />
        <p class="hint">{{ t("promptHint") }}</p>
      </div>
      <div class="field">
        <span class="label">{{ t("formats") }}</span>
        <label v-for="f in FORMATS" :key="f.id" class="check">
          <input type="checkbox" :checked="formats.includes(f.id)" @change="toggle(f.id, ($event.target as HTMLInputElement).checked)" />
          {{ t(f.label) }}
        </label>
        <p v-if="!options.formats.length" class="hint danger">{{ t("pickFormat") }}</p>
      </div>
      <p class="hint">{{ t("hint") }}</p>
    </template>
  </FileBatch>
</template>

<style scoped>
.st-head {
  display: flex;
  align-items: center;
  gap: 8px;
  margin-bottom: 4px;
}
.st-meta {
  flex: 1;
  min-width: 0;
  font-size: 12px;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.st-head :deep(.btn) {
  padding: 0 8px;
  font-size: 12px;
}
.st-text {
  margin: 0;
  max-height: 140px;
  overflow: auto;
  white-space: pre-wrap;
  overflow-wrap: anywhere;
  font: inherit;
  font-size: 13px;
  line-height: 1.55;
  padding: 6px 8px;
  background: var(--soft);
  border: 1px solid var(--line);
  border-radius: 6px;
  user-select: text;
}
.st-msg {
  font-size: 12px;
}
textarea {
  resize: vertical;
}
</style>
