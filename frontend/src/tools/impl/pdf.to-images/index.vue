<script setup lang="ts">
import { computed, ref } from "vue";
import FileBatch, { type BatchItem } from "../../toolkit/FileBatch.vue";
import { usePersisted } from "../../toolkit/persisted";
import { useToolI18n } from "../../toolkit/i18n";
import { parseRanges } from "../pdf.split/ranges";
import messages from "./messages";

const { t } = useToolI18n(messages);
const FORMATS = ["png", "jpeg", "webp"] as const;
const format = usePersisted<(typeof FORMATS)[number]>("pdf.to-images", "format", "png");
const dpi = usePersisted("pdf.to-images", "dpi", 150);
const quality = usePersisted("pdf.to-images", "quality", 85);
const pages = usePersisted("pdf.to-images", "pages", "");
const password = ref("");

const dpiOk = computed(() => Number.isInteger(dpi.value) && dpi.value >= 72 && dpi.value <= 600);
const pagesError = computed(() => {
  if (!pages.value.trim()) return "";
  const r = parseRanges(pages.value);
  if (r.ok) return "";
  const key = { empty: "errEmpty", invalid: "errInvalid", zero: "errZero", backwards: "errBackwards", beyond: "errBeyond" } as const;
  return t(key[r.error], { token: r.token });
});
const options = computed(() => ({
  format: format.value,
  dpi: Number(dpi.value),
  quality: Number(quality.value),
  pages: pages.value.trim(),
  password: password.value,
}));
const canStart = computed(() => dpiOk.value && !pagesError.value);
const isPw = (e?: string) => !!e && /PASSWORD_(REQUIRED|WRONG)/.test(e);
const count = (x: BatchItem) => (x.result?.data as { images?: number } | undefined)?.images ?? 0;
</script>

<template>
  <FileBatch tool-id="pdf.to-images" :exts="['pdf']" :options="options" :can-start="canStart" :start-label="t('start')" :drop-hint="t('dropHint')">
    <template #row="{ item }">
      <div v-if="item.status === 'failed' && isPw(item.error)" class="fb-detail danger">{{ t("pwNeeded") }}</div>
      <div v-else-if="item.status === 'done' && count(item)" class="fb-detail muted">{{ t("images", { n: count(item) }) }}</div>
    </template>
    <template #options>
      <div class="field">
        <span class="label">{{ t("format") }}</span>
        <div class="seg" role="group">
          <button v-for="f in FORMATS" :key="f" :class="{ on: format === f }" @click="format = f">{{ f.toUpperCase() }}</button>
        </div>
      </div>
      <div class="field">
        <label for="ti-dpi">{{ t("dpi") }}</label>
        <input id="ti-dpi" v-model.number="dpi" type="number" min="72" max="600" step="1" list="ti-dpis" />
        <datalist id="ti-dpis"><option v-for="d in [72, 96, 150, 200, 300, 600]" :key="d" :value="d" /></datalist>
        <p class="hint" :class="{ danger: !dpiOk }">{{ t("dpiHint") }}</p>
      </div>
      <div v-if="format !== 'png'" class="field">
        <label for="ti-q">{{ t("quality", { q: quality }) }}</label>
        <input id="ti-q" v-model.number="quality" type="range" min="30" max="100" step="1" />
      </div>
      <div class="field">
        <label for="ti-pages">{{ t("pages") }}</label>
        <input id="ti-pages" v-model="pages" type="text" class="mono" :placeholder="t('pagesPh')" spellcheck="false" />
        <p v-if="pagesError" class="hint danger">{{ pagesError }}</p>
      </div>
      <div class="field">
        <label for="ti-pw">{{ t("password") }}</label>
        <input id="ti-pw" v-model="password" type="password" autocomplete="off" />
      </div>
      <p class="hint">{{ t("outHint") }}</p>
    </template>
  </FileBatch>
</template>
