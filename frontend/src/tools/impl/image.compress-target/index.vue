<script setup lang="ts">
import { computed } from "vue";
import FileBatch, { type BatchItem } from "../../toolkit/FileBatch.vue";
import { formatBytes } from "../../toolkit/files";
import { usePersisted } from "../../toolkit/persisted";
import { useToolI18n } from "../../toolkit/i18n";
import messages from "./messages";
import { parseTargetData, targetBytes } from "./target";

const ID = "image.compress-target";
const EXTS = ["jpg", "jpeg", "png", "webp", "gif", "bmp", "tif", "tiff", "avif", "heic", "heif"];
const FORMATS = ["keep", "jpeg", "webp", "avif", "png"] as const;
const LABEL: Record<string, string> = { jpeg: "JPEG", webp: "WebP", avif: "AVIF", png: "PNG" };
const { t, locale } = useToolI18n(messages);

const o = usePersisted(ID, "opts", {
  value: 500 as number | null,
  unit: "KB" as "KB" | "MB",
  format: "keep" as (typeof FORMATS)[number],
  minQuality: 30,
  background: "#ffffff",
});
const bytes = computed(() => targetBytes(o.value.value, o.value.unit));
const options = computed(() => ({
  targetBytes: bytes.value,
  format: o.value.format,
  minQuality: o.value.minQuality,
  background: o.value.background,
}));

function detail(x: BatchItem): string {
  const d = parseTargetData(x.result?.data);
  if (!d) return "";
  if (d.keptOriginal) return t("keptOriginal");
  return t("achieved", {
    size: formatBytes(d.size, locale.value),
    target: formatBytes(d.target, locale.value),
    w: d.width.toLocaleString(locale.value),
    h: d.height.toLocaleString(locale.value),
    q: d.quality > 0 && o.value.format !== "png" ? ` · q${d.quality}` : "",
  });
}
</script>

<template>
  <FileBatch :tool-id="ID" :exts="EXTS" :options="options" thumbs show-saving :can-start="bytes > 0" :start-label="t('start')">
    <template #row="{ item }">
      <div v-if="item.status === 'done' && detail(item)" class="fb-detail muted">{{ detail(item) }}</div>
    </template>
    <template #options>
      <div class="field">
        <label for="ct-v">{{ t("target") }}</label>
        <div class="size-row">
          <input id="ct-v" v-model.number="o.value" type="number" min="1" step="any" />
          <div class="seg">
            <button :class="{ on: o.unit === 'KB' }" @click="o.unit = 'KB'">KB</button>
            <button :class="{ on: o.unit === 'MB' }" @click="o.unit = 'MB'">MB</button>
          </div>
        </div>
        <p v-if="!bytes" class="hint danger">{{ t("invalid") }}</p>
      </div>
      <div class="field">
        <label for="ct-f">{{ t("format") }}</label>
        <select id="ct-f" v-model="o.format">
          <option v-for="f in FORMATS" :key="f" :value="f">{{ f === "keep" ? t("keep") : LABEL[f] }}</option>
        </select>
      </div>
      <div v-if="o.format !== 'png'" class="field">
        <label for="ct-q">{{ t("minQuality", { n: o.minQuality }) }}</label>
        <input id="ct-q" v-model.number="o.minQuality" type="range" min="10" max="90" />
        <p class="hint">{{ t("minQualityHint") }}</p>
      </div>
      <div v-if="o.format === 'jpeg'" class="field">
        <label for="ct-bg">{{ t("background") }}</label>
        <input id="ct-bg" v-model="o.background" type="color" class="color" />
      </div>
      <p class="hint">{{ t("hint") }}</p>
    </template>
  </FileBatch>
</template>

<style scoped>
.size-row {
  display: flex;
  gap: 8px;
  align-items: center;
}
.size-row input {
  flex: 1;
  min-width: 0;
}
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
