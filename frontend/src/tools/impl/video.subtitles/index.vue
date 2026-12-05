<script setup lang="ts">
import { computed, onMounted, ref, watch } from "vue";
import FileBatch, { type BatchItem } from "../../toolkit/FileBatch.vue";
import ModelPicker from "../../toolkit/ModelPicker.vue";
import NeedProgram from "../../toolkit/NeedProgram.vue";
import { usePersisted } from "../../toolkit/persisted";
import { useToolI18n } from "../../toolkit/i18n";
import { ffmpegInfo } from "../../toolkit/media";
import messages from "./messages";
import { LANGS, VIDEO_EXTS, asSubData, canBurn, clock, errorCode, languageLabel, promptForLanguage } from "../audio.speech-to-text/speech";

const ID = "video.subtitles";
const { t, locale } = useToolI18n(messages);
const LINE_LENS = [0, 14, 20, 28, 36, 42, 56, 80];

const model = usePersisted(ID, "model", "");
const language = usePersisted(ID, "language", "auto");
const translate = usePersisted(ID, "translate", false);
const prompt = usePersisted(ID, "prompt", "");
const srt = usePersisted(ID, "srt", true);
const vtt = usePersisted(ID, "vtt", false);
const maxChars = usePersisted(ID, "maxChars", 0);
const maxLines = usePersisted(ID, "maxLines", 2);
const mux = usePersisted(ID, "mux", "");
const burn = usePersisted(ID, "burn", false);

const whisperOk = ref(false);
const ffmpegOk = ref(false);
const burnAvailable = ref(false);
const readyModel = ref("");
const modelOk = computed(() => !!model.value && readyModel.value === model.value);

watch(language, (l) => (prompt.value = promptForLanguage(l, prompt.value)));
watch(ffmpegOk, async (ok) => {
  if (!ok) return;
  const info = await ffmpegInfo();
  burnAvailable.value = canBurn(info?.filters, info?.encoders);
});
onMounted(async () => {
  const info = await ffmpegInfo();
  burnAvailable.value = canBurn(info?.filters, info?.encoders);
});

const options = computed(() => ({
  model: model.value,
  language: language.value,
  translate: translate.value,
  prompt: prompt.value,
  formats: [srt.value && "srt", vtt.value && "vtt"].filter(Boolean),
  maxChars: maxChars.value,
  maxLines: maxLines.value,
  mux: mux.value,
  burn: burnAvailable.value && burn.value,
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
    :exts="VIDEO_EXTS"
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
      <div v-if="item.status === 'failed' && friendly(item)" class="fb-detail danger sb-msg">{{ friendly(item) }}</div>
      <div v-else-if="item.status === 'done' && asSubData(item.result?.data)" class="fb-detail">
        <div class="muted sb-meta">
          {{ t("preview", { n: asSubData(item.result?.data)!.preview.length, total: asSubData(item.result?.data)!.cues }) }}
        </div>
        <ol class="sb-cues">
          <li v-for="(c, i) in asSubData(item.result?.data)!.preview" :key="i">
            <span class="mono muted">{{ clock(c.start) }}</span>
            <span class="sb-text">{{ c.text }}</span>
          </li>
        </ol>
      </div>
    </template>
    <template #options>
      <ModelPicker v-model="model" group="whisper" :tool-id="ID" @ready="readyModel = $event" />
      <p v-if="!modelOk" class="hint">{{ t("needModel") }}</p>
      <div class="field">
        <label for="sb-lang">{{ t("language") }}</label>
        <select id="sb-lang" v-model="language">
          <option v-for="l in LANGS" :key="l" :value="l">{{ languageLabel(l, locale, t("auto")) }}</option>
        </select>
        <label class="check"><input v-model="translate" type="checkbox" /> {{ t("translate") }}</label>
      </div>
      <div class="field">
        <label for="sb-prompt">{{ t("prompt") }}</label>
        <textarea id="sb-prompt" v-model="prompt" class="input" rows="2" maxlength="500" :placeholder="t('promptPh')" />
      </div>
      <div class="field">
        <span class="label">{{ t("formats") }}</span>
        <span class="sb-row">
          <label class="check"><input v-model="srt" type="checkbox" /> SRT</label>
          <label class="check"><input v-model="vtt" type="checkbox" /> VTT</label>
        </span>
        <p v-if="!options.formats.length" class="hint danger">{{ t("pickFormat") }}</p>
        <p v-else class="hint">{{ t("sameName") }}</p>
      </div>
      <div class="field">
        <label for="sb-len">{{ t("lineLen") }}</label>
        <select id="sb-len" v-model.number="maxChars">
          <option v-for="n in LINE_LENS" :key="n" :value="n">{{ n ? t("lineN", { n }) : t("lineAuto") }}</option>
        </select>
      </div>
      <div class="field">
        <label for="sb-lines">{{ t("lines") }}</label>
        <select id="sb-lines" v-model.number="maxLines">
          <option :value="1">{{ t("lines1") }}</option>
          <option :value="2">{{ t("lines2") }}</option>
        </select>
      </div>
      <div class="field">
        <label for="sb-mux">{{ t("mux") }}</label>
        <select id="sb-mux" v-model="mux">
          <option value="">{{ t("muxNone") }}</option>
          <option value="mp4">{{ t("muxMp4") }}</option>
          <option value="mkv">{{ t("muxMkv") }}</option>
        </select>
        <p v-if="mux" class="hint">{{ t("muxHint") }}</p>
      </div>
      <div v-if="burnAvailable" class="field">
        <label class="check"><input v-model="burn" type="checkbox" /> {{ t("burn") }}</label>
        <p v-if="burn" class="hint">{{ t("burnHint") }}</p>
      </div>
      <p class="hint">{{ t("hint") }}</p>
    </template>
  </FileBatch>
</template>

<style scoped>
.sb-row {
  display: flex;
  gap: 14px;
}
.sb-meta {
  font-size: 12px;
  margin-bottom: 4px;
}
.sb-cues {
  list-style: none;
  margin: 0;
  padding: 0;
  max-height: 150px;
  overflow: auto;
  background: var(--soft);
  border: 1px solid var(--line);
  border-radius: 6px;
}
.sb-cues li {
  display: flex;
  gap: 10px;
  padding: 3px 8px;
  font-size: 13px;
  line-height: 1.5;
  align-items: baseline;
}
.sb-cues .mono {
  flex: none;
  font-size: 11px;
}
.sb-text {
  white-space: pre-line;
  overflow-wrap: anywhere;
  user-select: text;
  min-width: 0;
}
.sb-msg {
  font-size: 12px;
}
textarea {
  resize: vertical;
}
</style>
