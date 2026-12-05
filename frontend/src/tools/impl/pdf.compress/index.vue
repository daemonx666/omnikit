<script setup lang="ts">
import { computed, ref } from "vue";
import FileBatch, { type BatchItem } from "../../toolkit/FileBatch.vue";
import { usePersisted } from "../../toolkit/persisted";
import { useToolI18n } from "../../toolkit/i18n";
import messages from "./messages";

const { t } = useToolI18n(messages);
type Level = "lossless" | "balanced" | "strong";
const LEVELS: Level[] = ["lossless", "balanced", "strong"];
const PRESETS = { balanced: { quality: 78, dpi: 200 }, strong: { quality: 55, dpi: 130 } } as const;
const level = usePersisted<Level>("pdf.compress", "level", "balanced");
const quality = usePersisted("pdf.compress", "quality", 78);
const dpi = usePersisted("pdf.compress", "dpi", 200); // 0 = do not resize
const password = ref("");

function setLevel(l: Level) {
  level.value = l;
  if (l !== "lossless") {
    quality.value = PRESETS[l].quality;
    dpi.value = PRESETS[l].dpi;
  }
}

const options = computed(() => ({
  level: level.value === "lossless" ? "lossless" : "images",
  quality: Math.min(100, Math.max(1, Math.round(quality.value) || 75)),
  maxDpi: dpi.value > 0 ? Math.round(dpi.value) : 0,
  password: password.value,
}));
const isPw = (e?: string) => !!e && /PASSWORD_(REQUIRED|WRONG)/.test(e);

interface Stats {
  images: number;
  recoded: number;
  resized: number;
  keptInput: boolean;
}
const stats = (x: BatchItem) => x.result?.data as Stats | undefined;
</script>

<template>
  <FileBatch tool-id="pdf.compress" :exts="['pdf']" show-saving :options="options" :start-label="t('start')" :drop-hint="t('dropHint')">
    <template #row="{ item }">
      <div v-if="item.status === 'failed' && isPw(item.error)" class="fb-detail danger">{{ t("pwNeeded") }}</div>
      <div v-else-if="item.status === 'done' && stats(item)" class="fb-detail muted">
        <template v-if="stats(item)!.keptInput">{{ t("kept") }}</template>
        <template v-else-if="options.level === 'images'">
          {{ stats(item)!.images ? t("images", { done: stats(item)!.recoded, total: stats(item)!.images }) : t("noImages") }}
          <template v-if="stats(item)!.resized"> · {{ t("resized", { n: stats(item)!.resized }) }}</template>
        </template>
      </div>
    </template>
    <template #options>
      <div class="field">
        <span class="label">{{ t("level") }}</span>
        <div class="seg" role="group">
          <button v-for="l in LEVELS" :key="l" :class="{ on: level === l }" @click="setLevel(l)">{{ t(l) }}</button>
        </div>
        <p class="hint">{{ level === "lossless" ? t("losslessHint") : t("imagesHint") }}</p>
      </div>
      <template v-if="level !== 'lossless'">
        <div class="field">
          <label for="cp-q">{{ t("quality") }}: {{ quality }}</label>
          <input id="cp-q" v-model.number="quality" type="range" min="30" max="95" step="1" />
        </div>
        <div class="field">
          <label for="cp-dpi">{{ t("dpi") }}</label>
          <select id="cp-dpi" v-model.number="dpi">
            <option :value="0">{{ t("dpiNone") }}</option>
            <option v-for="d in [96, 110, 130, 150, 200, 300]" :key="d" :value="d">{{ d }} DPI</option>
          </select>
        </div>
      </template>
      <div class="field">
        <label for="cp-pw">{{ t("password") }}</label>
        <input id="cp-pw" v-model="password" type="password" autocomplete="off" />
      </div>
      <p class="hint">{{ t("limits") }}</p>
    </template>
  </FileBatch>
</template>
