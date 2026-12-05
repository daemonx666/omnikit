<script setup lang="ts">
import { computed } from "vue";
import FileBatch from "../../toolkit/FileBatch.vue";
import { usePersisted } from "../../toolkit/persisted";
import { useToolI18n } from "../../toolkit/i18n";
import messages from "./messages";

const { t } = useToolI18n(messages);
const EXTS = ["jpg", "jpeg", "png", "webp", "gif", "bmp", "tif", "tiff", "heic", "heif", "avif"];
const SIZES = ["fit", "a4", "letter"] as const;
const ORIENTS = ["auto", "portrait", "landscape"] as const;
const name = usePersisted("pdf.from-images", "name", "images.pdf");
const pageSize = usePersisted<(typeof SIZES)[number]>("pdf.from-images", "pageSize", "a4");
const orientation = usePersisted<(typeof ORIENTS)[number]>("pdf.from-images", "orientation", "auto");
const margin = usePersisted("pdf.from-images", "margin", 10);
const dpi = usePersisted("pdf.from-images", "dpi", 150);

const marginOk = computed(() => Number.isFinite(margin.value) && margin.value >= 0 && margin.value <= 100);
const options = computed(() => ({
  name: name.value.trim() || "images.pdf",
  pageSize: pageSize.value,
  orientation: orientation.value,
  margin: Number(margin.value) || 0,
  dpi: Number(dpi.value) || 150,
}));
</script>

<template>
  <FileBatch
    tool-id="pdf.from-images"
    mode="combine"
    :exts="EXTS"
    thumbs
    reorder
    :options="options"
    :can-start="marginOk"
    :start-label="t('start')"
    :drop-hint="t('dropHint')"
  >
    <template #options>
      <div class="field">
        <label for="fi-name">{{ t("name") }}</label>
        <input id="fi-name" v-model="name" type="text" :placeholder="t('namePh')" />
      </div>
      <div class="field">
        <span class="label">{{ t("pageSize") }}</span>
        <div class="seg" role="group">
          <button v-for="s in SIZES" :key="s" :class="{ on: pageSize === s }" @click="pageSize = s">{{ t(s) }}</button>
        </div>
      </div>
      <div v-if="pageSize !== 'fit'" class="field">
        <span class="label">{{ t("orientation") }}</span>
        <div class="seg" role="group">
          <button v-for="o in ORIENTS" :key="o" :class="{ on: orientation === o }" @click="orientation = o">{{ t(o) }}</button>
        </div>
      </div>
      <div v-else class="field">
        <label for="fi-dpi">{{ t("dpi") }}</label>
        <select id="fi-dpi" v-model.number="dpi">
          <option v-for="d in [72, 96, 150, 200, 300]" :key="d" :value="d">{{ d }} DPI</option>
        </select>
        <p class="hint">{{ t("dpiHint") }}</p>
      </div>
      <div class="field">
        <label for="fi-margin">{{ t("margin") }}</label>
        <input id="fi-margin" v-model.number="margin" type="number" min="0" max="100" step="1" />
      </div>
      <p class="hint">{{ t("hint") }}</p>
    </template>
  </FileBatch>
</template>
