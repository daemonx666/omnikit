<script setup lang="ts">
import { computed, onMounted, reactive, ref } from "vue";
import FileBatch, { type BatchItem } from "../../toolkit/FileBatch.vue";
import NeedProgram from "../../toolkit/NeedProgram.vue";
import { usePersisted } from "../../toolkit/persisted";
import { useToolI18n } from "../../toolkit/i18n";
import { ffmpegInfo, probeMedia } from "../../toolkit/media";
import { isInApp } from "../../../stores/settings";
import { describeMedia } from "./info";
import { formatProblem, videoCaps } from "./caps";
import messages from "./messages";

const ID = "video.compress";
const EXTS = ["mp4", "mov", "mkv", "avi", "webm", "wmv", "flv", "m4v", "ts", "mts", "3gp", "mpg", "mpeg"];
const { t } = useToolI18n(messages);

const o = usePersisted(ID, "opts", {
  mode: "quality" as "quality" | "size",
  quality: 55,
  targetMb: 25 as number | null,
  codec: "h264" as "h264" | "hevc",
  maxHeight: 0,
  audioKbps: 0,
});

const hasFF = ref(false);
const encoders = ref<string[] | null>(null);
onMounted(async () => {
  const info = await ffmpegInfo();
  hasFF.value = !!info;
  encoders.value = info?.encoders ?? null;
});
const caps = computed(() => videoCaps(encoders.value));
const problem = computed(() => formatProblem(caps.value, "mp4", o.value.codec, false));
const targetOk = computed(() => o.value.mode === "quality" || (Number(o.value.targetMb) || 0) > 0);

const options = computed(() => ({
  mode: o.value.mode,
  quality: o.value.quality,
  targetMb: Number(o.value.targetMb) || 0,
  codec: o.value.codec,
  maxHeight: o.value.maxHeight,
  audioKbps: o.value.audioKbps,
}));
const canStart = computed(() => (hasFF.value || !isInApp()) && !problem.value && targetOk.value);
const kept = (x: BatchItem) => (x.result?.data as { keptOriginal?: boolean } | undefined)?.keptOriginal === true;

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
    <FileBatch :tool-id="ID" :exts="EXTS" :options="options" :can-start="canStart" show-saving :start-label="t('start')" @files="onFiles">
      <template #row="{ item }">
        <div v-if="item.status === 'done' && kept(item)" class="fb-detail info">{{ t("keptOriginal") }}</div>
        <div v-else-if="infos[item.path]" class="fb-detail muted info">{{ infos[item.path] === "!" ? t("cantReadFile") : infos[item.path] }}</div>
      </template>
      <template #options>
        <div class="field">
          <span class="label">{{ t("mode") }}</span>
          <div class="seg">
            <button :class="{ on: o.mode === 'quality' }" @click="o.mode = 'quality'">{{ t("byQuality") }}</button>
            <button :class="{ on: o.mode === 'size' }" @click="o.mode = 'size'">{{ t("bySize") }}</button>
          </div>
        </div>
        <div v-if="o.mode === 'quality'" class="field">
          <label for="vp-q">{{ t("quality", { n: o.quality }) }}</label>
          <input id="vp-q" v-model.number="o.quality" type="range" min="1" max="100" />
          <p class="hint">{{ t("qualityHint") }}</p>
        </div>
        <div v-else class="field">
          <label for="vp-s">{{ t("targetSize") }}</label>
          <input id="vp-s" v-model.number="o.targetMb" type="number" min="1" step="1" />
          <div class="chips">
            <button v-for="n in [8, 10, 25, 50, 100]" :key="n" class="btn" :class="{ on: o.targetMb === n }" @click="o.targetMb = n">{{ n }}</button>
          </div>
          <p v-if="!targetOk" class="hint danger">{{ t("needSize") }}</p>
          <p v-else class="hint">{{ t("sizeHint") }}</p>
        </div>
        <div class="field">
          <span class="label">{{ t("codec") }}</span>
          <div class="seg">
            <button :class="{ on: o.codec === 'h264' }" @click="o.codec = 'h264'">H.264</button>
            <button :class="{ on: o.codec === 'hevc' }" @click="o.codec = 'hevc'">HEVC</button>
          </div>
        </div>
        <div class="field">
          <label for="vp-r">{{ t("maxRes") }}</label>
          <select id="vp-r" v-model.number="o.maxHeight">
            <option :value="0">{{ t("keep") }}</option>
            <option :value="1080">1080p</option>
            <option :value="720">720p</option>
            <option :value="480">480p</option>
          </select>
        </div>
        <div class="field">
          <label for="vp-a">{{ t("audioBitrate") }}</label>
          <select id="vp-a" v-model.number="o.audioKbps">
            <option :value="0">{{ t("audioKeep") }}</option>
            <option v-for="n in [64, 96, 128, 192]" :key="n" :value="n">{{ n }} kbps</option>
          </select>
        </div>
        <p v-if="problem" class="hint danger">{{ t(problem === 'noVp9' ? 'noH264' : problem) }}</p>
        <p v-else-if="hasFF && caps.h264Encoder" class="hint">{{ t(caps.hardware ? "encoderHw" : "encoderSw", { name: caps.h264Encoder }) }}</p>
        <p class="hint">{{ t("hint") }}</p>
      </template>
    </FileBatch>
  </div>
</template>

<style scoped>
input[type="range"] {
  width: 100%;
  accent-color: var(--accent);
}
.info {
  font-size: 12px;
}
.field .seg {
  align-self: flex-start;
}
.chips {
  display: flex;
  gap: 4px;
  flex-wrap: wrap;
}
.chips .btn {
  padding: 1px 8px;
}
.chips .btn.on {
  border-color: var(--accent);
  background: var(--accent-soft);
}
</style>
