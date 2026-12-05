<script setup lang="ts">
import { computed } from "vue";
import FileBatch from "../../toolkit/FileBatch.vue";
import { usePersisted } from "../../toolkit/persisted";
import { useToolI18n } from "../../toolkit/i18n";
import messages from "./messages";

const ID = "image.convert";
const EXTS = ["jpg", "jpeg", "png", "webp", "gif", "bmp", "tif", "tiff", "avif", "heic", "heif"];
const FORMATS = [
  ["jpeg", "JPEG"],
  ["png", "PNG"],
  ["webp", "WebP"],
  ["avif", "AVIF"],
  ["bmp", "BMP"],
  ["tiff", "TIFF"],
  ["gif", "GIF"],
  ["ico", "ICO"],
] as const;
const { t } = useToolI18n(messages);

const o = usePersisted(ID, "opts", { format: "jpeg" as string, quality: 90, background: "#ffffff" });
const options = computed(() => ({ format: o.value.format, quality: o.value.quality, background: o.value.background }));
const lossy = computed(() => ["jpeg", "webp", "avif"].includes(o.value.format));
const needsBg = computed(() => ["jpeg", "bmp", "gif"].includes(o.value.format));
</script>

<template>
  <FileBatch :tool-id="ID" :exts="EXTS" :options="options" thumbs :start-label="t('start')">
    <template #options>
      <div class="field">
        <label for="cv-f">{{ t("format") }}</label>
        <select id="cv-f" v-model="o.format">
          <option v-for="[v, l] in FORMATS" :key="v" :value="v">{{ l }}</option>
        </select>
      </div>
      <div v-if="lossy" class="field">
        <label for="cv-q">{{ t("quality", { n: o.quality }) }}</label>
        <input id="cv-q" v-model.number="o.quality" type="range" min="1" max="100" />
      </div>
      <div v-if="needsBg" class="field">
        <label for="cv-bg">{{ t("background") }}</label>
        <input id="cv-bg" v-model="o.background" type="color" class="color" />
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
