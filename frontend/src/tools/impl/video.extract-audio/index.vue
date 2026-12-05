<script setup lang="ts">
import { computed, onMounted, reactive, ref } from "vue";
import FileBatch, { type BatchItem } from "../../toolkit/FileBatch.vue";
import NeedProgram from "../../toolkit/NeedProgram.vue";
import { usePersisted } from "../../toolkit/persisted";
import { useToolI18n } from "../../toolkit/i18n";
import { ffmpegInfo, probeMedia } from "../../toolkit/media";
import { isInApp } from "../../../stores/settings";
import { audioFormatAvailable, describeMedia } from "./info";
import { audioTracks, trackChoices, type AudioTrack } from "./info";
import messages from "./messages";

const ID = "video.extract-audio";
const EXTS = ["mp4", "mov", "mkv", "avi", "webm", "wmv", "flv", "m4v", "ts", "mts", "3gp", "mpg", "mpeg"];
const FORMATS = ["auto", "mp3", "aac", "wav", "flac", "opus", "ogg"] as const;
const LABEL: Record<string, string> = { mp3: "MP3", aac: "AAC (M4A)", wav: "WAV", flac: "FLAC", opus: "OPUS", ogg: "OGG" };
const { t } = useToolI18n(messages);

const o = usePersisted(ID, "opts", { format: "auto" as (typeof FORMATS)[number], bitrate: 192 });
const hasFF = ref(false);
const encoders = ref<string[] | null>(null);
onMounted(async () => {
  const info = await ffmpegInfo();
  hasFF.value = !!info;
  encoders.value = info?.encoders ?? null;
});

const files = ref<string[]>([]);
const chosen = reactive<Record<string, number>>({});
const tracks = reactive<Record<string, AudioTrack[]>>({});
const infos = reactive<Record<string, string>>({});
const available = (f: string) => f === "auto" || audioFormatAvailable(encoders.value, f);

const options = computed(() => ({
  format: o.value.format,
  bitrate: o.value.bitrate,
  tracks: trackChoices(chosen, files.value),
}));
const canStart = computed(() => (hasFF.value || !isInApp()) && available(o.value.format));

async function onFiles(items: BatchItem[]) {
  files.value = items.map((x) => x.path);
  if (!isInApp()) return;
  for (const x of items) {
    if (x.path in infos) continue;
    infos[x.path] = "";
    try {
      const p = await probeMedia(x.path);
      if (!p) continue;
      infos[x.path] = describeMedia(p);
      tracks[x.path] = audioTracks(p);
      chosen[x.path] = 0;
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
        <div v-if="infos[item.path]" class="fb-detail info">
          <span class="muted">{{ infos[item.path] === "!" ? t("cantReadFile") : infos[item.path] }}</span>
          <span v-if="tracks[item.path] && !tracks[item.path].length" class="danger"> · {{ t("noAudio") }}</span>
          <label v-else-if="tracks[item.path] && tracks[item.path].length > 1" class="track">
            {{ t("track") }}
            <select v-model.number="chosen[item.path]" :disabled="item.status === 'running'" :aria-label="t('track')">
              <option v-for="tr in tracks[item.path]" :key="tr.ordinal" :value="tr.ordinal">{{ tr.label }}</option>
            </select>
          </label>
        </div>
      </template>
      <template #options>
        <div class="field">
          <label for="ea-f">{{ t("format") }}</label>
          <select id="ea-f" v-model="o.format">
            <option v-for="f in FORMATS" :key="f" :value="f" :disabled="!available(f)">
              {{ f === "auto" ? t("auto") : LABEL[f] }}{{ available(f) ? "" : t("unavailable") }}
            </option>
          </select>
        </div>
        <div v-if="o.format !== 'auto' && o.format !== 'wav' && o.format !== 'flac'" class="field">
          <label for="ea-b">{{ t("bitrate") }}</label>
          <select id="ea-b" v-model.number="o.bitrate">
            <option v-for="b in [96, 128, 160, 192, 256, 320]" :key="b" :value="b">{{ b }} kbps</option>
          </select>
        </div>
        <p class="hint">{{ t("hint") }}</p>
      </template>
    </FileBatch>
  </div>
</template>

<style scoped>
.info {
  font-size: 12px;
}
.track {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  margin-left: 8px;
  color: var(--muted);
}
.track select {
  max-width: 320px;
}
</style>
