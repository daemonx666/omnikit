<script setup lang="ts">
import { computed, onMounted, reactive, ref } from "vue";
import FileBatch, { type BatchItem } from "../../toolkit/FileBatch.vue";
import NeedProgram from "../../toolkit/NeedProgram.vue";
import { usePersisted } from "../../toolkit/persisted";
import { useToolI18n } from "../../toolkit/i18n";
import { ffmpegInfo, probeMedia } from "../../toolkit/media";
import { isInApp } from "../../../stores/settings";
import { describeMedia } from "./info";
import { QUALITY_PRESETS, formatProblem, presetOf, videoCaps, type QualityPreset } from "./caps";
import messages from "./messages";

const ID = "video.convert";
const EXTS = ["mp4", "mov", "mkv", "avi", "webm", "wmv", "flv", "m4v", "ts", "mts", "3gp", "mpg", "mpeg"];
const FORMATS = ["mp4", "mov", "mkv", "webm", "gif"] as const;
const LABEL: Record<string, string> = { mp4: "MP4", mov: "MOV", mkv: "MKV", webm: "WebM", gif: "GIF" };
const { t } = useToolI18n(messages);

const o = usePersisted(ID, "opts", {
  format: "mp4" as (typeof FORMATS)[number],
  remux: false,
  codec: "h264" as "h264" | "hevc",
  maxHeight: 0,
  fps: 0,
  quality: 65,
  gifFps: 12,
  gifWidth: 480,
});

const hasFF = ref(false);
const encoders = ref<string[] | null>(null);
onMounted(async () => {
  const info = await ffmpegInfo();
  hasFF.value = !!info;
  encoders.value = info?.encoders ?? null;
});
const caps = computed(() => videoCaps(encoders.value));
const isGif = computed(() => o.value.format === "gif");
const encoding = computed(() => !o.value.remux && !isGif.value);
const usesCodec = computed(() => encoding.value && o.value.format !== "webm");
const problem = computed(() => formatProblem(caps.value, o.value.format, o.value.codec, o.value.remux));
const preset = computed({
  get: () => presetOf(o.value.quality),
  set: (p: QualityPreset) => (o.value.quality = QUALITY_PRESETS[p]),
});

const options = computed(() => ({
  format: o.value.format,
  remux: o.value.remux && !isGif.value,
  codec: o.value.codec,
  maxHeight: o.value.maxHeight,
  fps: o.value.fps,
  quality: o.value.quality,
  gifFps: o.value.gifFps,
  gifWidth: o.value.gifWidth,
}));
const canStart = computed(() => (hasFF.value || !isInApp()) && !problem.value);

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
          <label for="vc-f">{{ t("format") }}</label>
          <select id="vc-f" v-model="o.format">
            <option v-for="f in FORMATS" :key="f" :value="f">{{ LABEL[f] }}</option>
          </select>
        </div>
        <div v-if="!isGif" class="field">
          <span class="label">{{ t("method") }}</span>
          <div class="seg">
            <button :class="{ on: !o.remux }" @click="o.remux = false">{{ t("reencode") }}</button>
            <button :class="{ on: o.remux }" @click="o.remux = true">{{ t("remux") }}</button>
          </div>
          <p v-if="o.remux" class="hint">{{ t("remuxHint") }}</p>
        </div>
        <div v-if="usesCodec" class="field">
          <span class="label">{{ t("codec") }}</span>
          <div class="seg">
            <button :class="{ on: o.codec === 'h264' }" @click="o.codec = 'h264'">H.264</button>
            <button :class="{ on: o.codec === 'hevc' }" @click="o.codec = 'hevc'">HEVC</button>
          </div>
        </div>
        <div v-if="encoding" class="field">
          <span class="label">{{ t("quality") }}</span>
          <div class="seg">
            <button :class="{ on: preset === 'high' }" @click="preset = 'high'">{{ t("qHigh") }}</button>
            <button :class="{ on: preset === 'standard' }" @click="preset = 'standard'">{{ t("qStandard") }}</button>
            <button :class="{ on: preset === 'small' }" @click="preset = 'small'">{{ t("qSmall") }}</button>
          </div>
        </div>
        <template v-if="encoding">
          <div class="field">
            <label for="vc-r">{{ t("resolution") }}</label>
            <select id="vc-r" v-model.number="o.maxHeight">
              <option :value="0">{{ t("keep") }}</option>
              <option :value="1080">1080p</option>
              <option :value="720">720p</option>
              <option :value="480">480p</option>
            </select>
          </div>
          <div class="field">
            <label for="vc-fps">{{ t("fps") }}</label>
            <select id="vc-fps" v-model.number="o.fps">
              <option :value="0">{{ t("keep") }}</option>
              <option :value="30">30</option>
              <option :value="60">60</option>
            </select>
          </div>
        </template>
        <template v-if="isGif">
          <div class="field">
            <label for="vc-gf">{{ t("gifFps") }}</label>
            <select id="vc-gf" v-model.number="o.gifFps">
              <option v-for="n in [8, 10, 12, 15, 20]" :key="n" :value="n">{{ n }}</option>
            </select>
          </div>
          <div class="field">
            <label for="vc-gw">{{ t("gifWidth") }}</label>
            <select id="vc-gw" v-model.number="o.gifWidth">
              <option :value="0">{{ t("keep") }}</option>
              <option v-for="n in [320, 480, 640, 800]" :key="n" :value="n">{{ n }} px</option>
            </select>
          </div>
        </template>
        <p v-if="problem" class="hint danger">{{ t(problem) }}</p>
        <p v-else-if="encoding && hasFF && caps.h264Encoder && o.format !== 'webm'" class="hint">
          {{ t(caps.hardware ? "encoderHw" : "encoderSw", { name: caps.h264Encoder }) }}
        </p>
        <p class="hint">{{ t("hint") }}</p>
      </template>
    </FileBatch>
  </div>
</template>

<style scoped>
.info {
  font-size: 12px;
}
.field .seg {
  align-self: flex-start;
}
</style>
