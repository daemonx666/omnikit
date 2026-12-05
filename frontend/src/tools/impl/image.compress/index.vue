<script setup lang="ts">
import { computed } from "vue";
import FileBatch, { type BatchItem } from "../../toolkit/FileBatch.vue";
import { usePersisted } from "../../toolkit/persisted";
import { useToolI18n } from "../../toolkit/i18n";
import messages from "./messages";

const ID = "image.compress";
const EXTS = ["jpg", "jpeg", "png", "webp", "gif", "bmp", "tif", "tiff", "avif", "heic", "heif"];
const FORMATS = ["keep", "jpeg", "webp", "avif", "png"] as const;
const LABEL: Record<string, string> = { jpeg: "JPEG", webp: "WebP", avif: "AVIF", png: "PNG" };
const { t } = useToolI18n(messages);

const o = usePersisted(ID, "opts", {
  quality: 75,
  format: "keep" as (typeof FORMATS)[number],
  maxDim: null as number | null,
  reduceColors: false,
  colors: 256,
  strip: true,
  background: "#ffffff",
});

const options = computed(() => ({
  quality: o.value.quality,
  format: o.value.format,
  maxDim: Math.max(0, Math.floor(Number(o.value.maxDim) || 0)),
  reduceColors: o.value.reduceColors,
  colors: o.value.colors,
  stripMetadata: o.value.strip,
  background: o.value.background,
}));
const lossy = computed(() => o.value.format !== "png");
const showPng = computed(() => o.value.format === "keep" || o.value.format === "png");
const showBg = computed(() => o.value.format === "jpeg");
const kept = (x: BatchItem) => (x.result?.data as { keptOriginal?: boolean } | undefined)?.keptOriginal === true;
</script>

<template>
  <FileBatch :tool-id="ID" :exts="EXTS" :options="options" thumbs show-saving :start-label="t('start')">
    <template #row="{ item }">
      <div v-if="item.status === 'done' && kept(item)" class="fb-detail muted">{{ t("keptOriginal") }}</div>
    </template>
    <template #options>
      <div class="field">
        <label for="ic-q">{{ t("quality") }}: {{ o.quality }}</label>
        <input id="ic-q" v-model.number="o.quality" type="range" min="1" max="100" :disabled="!lossy" />
      </div>
      <div class="field">
        <label for="ic-f">{{ t("format") }}</label>
        <select id="ic-f" v-model="o.format">
          <option v-for="f in FORMATS" :key="f" :value="f">{{ f === "keep" ? t("keep") : LABEL[f] }}</option>
        </select>
      </div>
      <div class="field">
        <label for="ic-m">{{ t("maxDim") }}</label>
        <input id="ic-m" v-model.number="o.maxDim" type="number" min="0" step="100" :placeholder="t('maxDimPh')" />
      </div>
      <div v-if="showPng" class="field">
        <label class="check"><input v-model="o.reduceColors" type="checkbox" /> {{ t("reduceColors") }}</label>
        <select v-if="o.reduceColors" v-model.number="o.colors" :aria-label="t('colors')">
          <option v-for="n in [256, 128, 64, 32, 16]" :key="n" :value="n">{{ t("colors") }}: {{ n }}</option>
        </select>
      </div>
      <div v-if="showBg" class="field">
        <label for="ic-bg">{{ t("background") }}</label>
        <input id="ic-bg" v-model="o.background" type="color" class="color" />
      </div>
      <div class="field">
        <label class="check"><input v-model="o.strip" type="checkbox" /> {{ t("strip") }}</label>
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
input.color {
  width: 56px;
  height: 28px;
  padding: 0;
  border: 1px solid var(--line);
  border-radius: 6px;
  background: var(--panel);
}
</style>
