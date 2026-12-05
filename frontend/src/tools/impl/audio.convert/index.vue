<script setup lang="ts">
import { computed, onMounted, reactive, ref } from "vue";
import FileBatch, { type BatchItem } from "../../toolkit/FileBatch.vue";
import NeedProgram from "../../toolkit/NeedProgram.vue";
import { usePersisted } from "../../toolkit/persisted";
import { useToolI18n } from "../../toolkit/i18n";
import { ffmpegInfo, probeMedia } from "../../toolkit/media";
import { isInApp } from "../../../stores/settings";
import { audioFormatAvailable, describeMedia, parseTime } from "./info";
import messages from "./messages";

const ID = "audio.convert";
const EXTS = ["mp3", "m4a", "aac", "wav", "flac", "ogg", "opus", "aiff", "aif", "wma", "amr"];
const FORMATS = ["mp3", "aac", "wav", "flac", "ogg", "opus", "aiff"] as const;
const LABEL: Record<string, string> = { mp3: "MP3", aac: "AAC (M4A)", wav: "WAV", flac: "FLAC", ogg: "OGG", opus: "OPUS", aiff: "AIFF" };
const LOSSLESS = ["wav", "flac", "aiff"];
const BITRATES = [64, 96, 128, 160, 192, 256, 320];
const RATES = [0, 48000, 44100, 32000, 22050, 16000, 8000];
const VBR_KEYS = ["vbrBest", "vbrHigh", "vbrMedium", "vbrLow", "vbrSmall"] as const;
const { t } = useToolI18n(messages);

const o = usePersisted(ID, "opts", {
  format: "mp3" as (typeof FORMATS)[number],
  mode: "bitrate" as "bitrate" | "vbr",
  bitrate: 192,
  vbr: 1,
  sampleRate: 0,
  channels: "keep" as "keep" | "mono" | "stereo",
  normalize: false,
});
const startText = ref("");
const endText = ref("");

const encoders = ref<string[] | null>(null);
const hasFF = ref(false);
onMounted(async () => {
  const info = await ffmpegInfo();
  hasFF.value = !!info;
  encoders.value = info?.encoders ?? null;
});

const start = computed(() => parseTime(startText.value));
const end = computed(() => parseTime(endText.value));
const trimError = computed(() => {
  if (Number.isNaN(start.value) || Number.isNaN(end.value)) return t("trimBad");
  if (end.value > 0 && end.value <= start.value) return t("trimOrder");
  return "";
});
const lossless = computed(() => LOSSLESS.includes(o.value.format));
const available = (f: string) => audioFormatAvailable(encoders.value, f);

const options = computed(() => ({
  format: o.value.format,
  mode: o.value.mode,
  bitrate: o.value.bitrate,
  vbr: o.value.vbr,
  sampleRate: o.value.sampleRate,
  channels: o.value.channels,
  normalize: o.value.normalize,
  start: trimError.value ? 0 : start.value,
  end: trimError.value ? 0 : end.value,
}));
const canStart = computed(() => (hasFF.value || !isInApp()) && !trimError.value && available(o.value.format));

// Duration and codec of each file, shown under its row.
const infos = reactive<Record<string, string>>({});
async function onFiles(items: BatchItem[]) {
  if (!isInApp()) return;
  for (const x of items) {
    if (x.path in infos) continue;
    infos[x.path] = "";
    try {
      const p = await probeMedia(x.path);
      infos[x.path] = p ? describeMedia(p) : "";
    } catch {
      infos[x.path] = "!";
    }
  }
}
</script>

<template>
  <div class="tool-page">
    <NeedProgram name="ffmpeg" @ready="hasFF = true" />
    <FileBatch :tool-id="ID" :exts="EXTS" :options="options" :can-start="canStart" :start-label="t('start')" @files="onFiles">
      <template #row="{ item }">
        <div v-if="infos[item.path]" class="fb-detail muted info">{{ infos[item.path] === "!" ? t("cantReadFile") : infos[item.path] }}</div>
      </template>
      <template #options>
        <div class="field">
          <label for="ac-f">{{ t("format") }}</label>
          <select id="ac-f" v-model="o.format">
            <option v-for="f in FORMATS" :key="f" :value="f" :disabled="!available(f)">{{ LABEL[f] }}{{ available(f) ? "" : t("unavailable") }}</option>
          </select>
          <p v-if="o.format === 'ogg'" class="hint">{{ t("oggNote") }}</p>
        </div>
        <div class="field">
          <span class="label">{{ t("quality") }}</span>
          <template v-if="lossless"><p class="hint">{{ t("lossless") }}</p></template>
          <template v-else>
            <div class="seg">
              <button :class="{ on: o.mode === 'bitrate' }" @click="o.mode = 'bitrate'">{{ t("qBitrate") }}</button>
              <button :class="{ on: o.mode === 'vbr' }" @click="o.mode = 'vbr'">{{ t("qVbr") }}</button>
            </div>
            <select v-if="o.mode === 'bitrate'" v-model.number="o.bitrate" :aria-label="t('bitrate')">
              <option v-for="b in BITRATES" :key="b" :value="b">{{ b }} kbps</option>
            </select>
            <select v-else v-model.number="o.vbr" :aria-label="t('qVbr')">
              <option v-for="(k, i) in VBR_KEYS" :key="k" :value="i">{{ t(k) }}</option>
            </select>
          </template>
        </div>
        <div class="field">
          <label for="ac-sr">{{ t("sampleRate") }}</label>
          <select id="ac-sr" v-model.number="o.sampleRate">
            <option v-for="r in RATES" :key="r" :value="r">{{ r ? `${r / 1000} kHz` : t("keep") }}</option>
          </select>
        </div>
        <div class="field">
          <span class="label">{{ t("channels") }}</span>
          <div class="seg">
            <button :class="{ on: o.channels === 'keep' }" @click="o.channels = 'keep'">{{ t("keep") }}</button>
            <button :class="{ on: o.channels === 'mono' }" @click="o.channels = 'mono'">{{ t("mono") }}</button>
            <button :class="{ on: o.channels === 'stereo' }" @click="o.channels = 'stereo'">{{ t("stereo") }}</button>
          </div>
        </div>
        <div class="field">
          <label class="check"><input v-model="o.normalize" type="checkbox" /> {{ t("normalize") }}</label>
        </div>
        <div class="field">
          <span class="label">{{ t("trim") }}</span>
          <div class="trim">
            <input v-model="startText" type="text" :placeholder="t('trimStart') + ' ' + t('trimPh')" :aria-label="t('trimStart')" />
            <input v-model="endText" type="text" :placeholder="t('trimEnd') + ' ' + t('trimPh')" :aria-label="t('trimEnd')" />
          </div>
          <p v-if="trimError" class="hint danger">{{ trimError }}</p>
        </div>
        <p class="hint">{{ t("hint") }}</p>
      </template>
    </FileBatch>
  </div>
</template>

<style scoped>
.trim {
  display: flex;
  gap: 6px;
}
.trim input {
  min-width: 0;
  flex: 1;
}
.info {
  font-size: 12px;
}
.field .seg {
  align-self: flex-start;
}
</style>
