<script setup lang="ts">
import { computed, ref } from "vue";
import FileBatch from "../../toolkit/FileBatch.vue";
import { usePersisted } from "../../toolkit/persisted";
import { useToolI18n } from "../../toolkit/i18n";
import { parseRanges } from "./ranges";
import messages from "./messages";

const { t } = useToolI18n(messages);
type Mode = "each" | "every" | "ranges" | "extract";
const MODES: Mode[] = ["each", "every", "ranges", "extract"];
const mode = usePersisted<Mode>("pdf.split", "mode", "each");
const every = usePersisted("pdf.split", "every", 2);
const ranges = usePersisted("pdf.split", "ranges", "");
const password = ref("");

const needsRanges = computed(() => mode.value === "ranges" || mode.value === "extract");
const rangeError = computed(() => {
  if (!needsRanges.value) return "";
  const r = parseRanges(ranges.value);
  if (r.ok) return "";
  const key = { empty: "errEmpty", invalid: "errInvalid", zero: "errZero", backwards: "errBackwards", beyond: "errBeyond" } as const;
  return t(key[r.error], { token: r.token });
});
const everyOk = computed(() => mode.value !== "every" || (Number.isInteger(every.value) && every.value >= 1));
const options = computed(() => ({ mode: mode.value, every: Number(every.value) || 1, ranges: ranges.value, password: password.value }));
const canStart = computed(() => !rangeError.value && everyOk.value);
const isPw = (e?: string) => !!e && /PASSWORD_(REQUIRED|WRONG)/.test(e);
</script>

<template>
  <FileBatch tool-id="pdf.split" :exts="['pdf']" :options="options" :can-start="canStart" :start-label="t('start')" :drop-hint="t('dropHint')">
    <template #row="{ item }">
      <div v-if="item.status === 'failed' && isPw(item.error)" class="fb-detail danger">{{ t("pwNeeded") }}</div>
    </template>
    <template #options>
      <div class="field">
        <span class="label">{{ t("mode") }}</span>
        <div class="seg split-seg" role="group">
          <button v-for="m in MODES" :key="m" :class="{ on: mode === m }" @click="mode = m">{{ t(m) }}</button>
        </div>
      </div>
      <div v-if="mode === 'every'" class="field">
        <label for="sp-every">{{ t("everyN") }}</label>
        <input id="sp-every" v-model.number="every" type="number" min="1" step="1" />
      </div>
      <div v-if="needsRanges" class="field">
        <label for="sp-ranges">{{ t("pages") }}</label>
        <input id="sp-ranges" v-model="ranges" type="text" class="mono" :placeholder="t('rangesPh')" spellcheck="false" />
        <p v-if="rangeError" class="hint danger">{{ rangeError }}</p>
        <p v-else class="hint">{{ mode === "ranges" ? t("rangesHint") : t("extractHint") }}</p>
      </div>
      <div class="field">
        <label for="sp-pw">{{ t("password") }}</label>
        <input id="sp-pw" v-model="password" type="password" autocomplete="off" />
      </div>
      <p class="hint">{{ t("outHint") }}</p>
    </template>
  </FileBatch>
</template>

<style scoped>
.split-seg {
  display: grid;
  grid-template-columns: 1fr 1fr;
}
.split-seg button {
  padding: 5px 6px;
  font-size: 12px;
}
.split-seg button:nth-child(odd) {
  border-left: 0;
}
.split-seg button:nth-child(n + 3) {
  border-top: 1px solid var(--line);
}
</style>
