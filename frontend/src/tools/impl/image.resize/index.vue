<script setup lang="ts">
import { computed } from "vue";
import FileBatch from "../../toolkit/FileBatch.vue";
import { usePersisted } from "../../toolkit/persisted";
import { useToolI18n } from "../../toolkit/i18n";
import messages from "./messages";

const ID = "image.resize";
const EXTS = ["jpg", "jpeg", "png", "webp", "gif", "bmp", "tif", "tiff", "avif", "heic", "heif"];
const MODES = [
  ["width", "byWidth"],
  ["height", "byHeight"],
  ["fit", "fit"],
  ["fill", "fill"],
  ["stretch", "stretch"],
  ["percent", "byPercent"],
] as const;
const { t } = useToolI18n(messages);

const o = usePersisted(ID, "opts", {
  mode: "width" as (typeof MODES)[number][0],
  width: 1280 as number | null,
  height: 720 as number | null,
  percent: 50 as number | null,
  noUpscale: true,
  quality: 92,
});
const pos = (v: number | null) => Number.isFinite(Number(v)) && Number(v) > 0;
const needW = computed(() => ["width", "fit", "fill", "stretch"].includes(o.value.mode));
const needH = computed(() => ["height", "fit", "fill", "stretch"].includes(o.value.mode));
const valid = computed(
  () => (!needW.value || pos(o.value.width)) && (!needH.value || pos(o.value.height)) && (o.value.mode !== "percent" || pos(o.value.percent)),
);
const options = computed(() => ({
  mode: o.value.mode,
  width: Math.round(Number(o.value.width) || 0),
  height: Math.round(Number(o.value.height) || 0),
  percent: Number(o.value.percent) || 0,
  noUpscale: o.value.noUpscale,
  quality: o.value.quality,
}));
</script>

<template>
  <FileBatch :tool-id="ID" :exts="EXTS" :options="options" thumbs :can-start="valid" :start-label="t('start')">
    <template #options>
      <div class="field">
        <label for="rs-m">{{ t("mode") }}</label>
        <select id="rs-m" v-model="o.mode">
          <option v-for="[v, k] in MODES" :key="v" :value="v">{{ t(k) }}</option>
        </select>
      </div>
      <div v-if="needW" class="field">
        <label for="rs-w">{{ t("width") }}</label>
        <input id="rs-w" v-model.number="o.width" type="number" min="1" step="1" />
      </div>
      <div v-if="needH" class="field">
        <label for="rs-h">{{ t("height") }}</label>
        <input id="rs-h" v-model.number="o.height" type="number" min="1" step="1" />
      </div>
      <div v-if="o.mode === 'percent'" class="field">
        <label for="rs-p">{{ t("percent") }}</label>
        <input id="rs-p" v-model.number="o.percent" type="number" min="1" step="1" />
      </div>
      <p v-if="!valid" class="hint danger">{{ t("invalid") }}</p>
      <div class="field">
        <label class="check"><input v-model="o.noUpscale" type="checkbox" /> {{ t("noUpscale") }}</label>
      </div>
      <div class="field">
        <label for="rs-q">{{ t("quality", { n: o.quality }) }}</label>
        <input id="rs-q" v-model.number="o.quality" type="range" min="1" max="100" />
      </div>
      <p class="hint">{{ t("hint") }}</p>
    </template>
  </FileBatch>
</template>

<style scoped>
input[type="range"] {
  width: 100%;
  accent-color: var(--accent);
}
</style>
