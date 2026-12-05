<script setup lang="ts">
import { computed, ref } from "vue";
import FileBatch, { type BatchItem } from "../../toolkit/FileBatch.vue";
import { usePersisted } from "../../toolkit/persisted";
import { useToolI18n } from "../../toolkit/i18n";
import messages from "./messages";

const ID = "office.merge-sheets";
const { t } = useToolI18n(messages);
const mode = usePersisted<"single" | "sheets">(ID, "mode", "single");
const sheets = usePersisted<"first" | "all">(ID, "sheets", "first");
const header = usePersisted(ID, "header", true);
const sourceColumn = usePersisted(ID, "sourceColumn", false);
const numbers = usePersisted(ID, "numbers", true);
const items = ref<BatchItem[]>([]);

const options = computed(() => ({
  mode: mode.value,
  sheets: sheets.value,
  header: header.value,
  sourceColumn: sourceColumn.value,
  sourceLabel: t("sourceLabel"),
  numbers: numbers.value,
}));
const xls = computed(() => items.value.filter((x) => x.ext.toLowerCase() === "xls").map((x) => x.name));
</script>

<template>
  <FileBatch
    :tool-id="ID"
    mode="combine"
    reorder
    :min-files="2"
    :exts="['xlsx', 'xlsm', 'xls', 'csv', 'tsv']"
    :options="options"
    :can-start="!xls.length"
    :start-label="t('start')"
    :drop-hint="t('dropHint')"
    @files="items = $event"
    @finished="items = [...$event]"
  >
    <template #options>
      <div class="field">
        <span class="label">{{ t("mode") }}</span>
        <div class="seg stack">
          <button :class="{ on: mode === 'single' }" @click="mode = 'single'">{{ t("single") }}</button>
          <button :class="{ on: mode === 'sheets' }" @click="mode = 'sheets'">{{ t("sheets") }}</button>
        </div>
      </div>
      <div class="field">
        <span class="label">{{ t("which") }}</span>
        <div class="seg">
          <button :class="{ on: sheets === 'first' }" @click="sheets = 'first'">{{ t("first") }}</button>
          <button :class="{ on: sheets === 'all' }" @click="sheets = 'all'">{{ t("all") }}</button>
        </div>
      </div>
      <label v-if="mode === 'single'" class="check opt"><input v-model="header" type="checkbox" /> {{ t("header") }}</label>
      <label v-if="mode === 'single'" class="check opt"><input v-model="sourceColumn" type="checkbox" /> {{ t("sourceCol") }}</label>
      <label class="check opt"><input v-model="numbers" type="checkbox" /> {{ t("numbers") }}</label>
      <p v-if="xls.length" class="hint danger">{{ t("xlsWarn", { names: xls.join(", ") }) }}</p>
      <p class="hint" style="margin-top: 12px">{{ t("hint") }}</p>
    </template>
  </FileBatch>
</template>

<style scoped>
.seg.stack {
  display: flex;
  flex-direction: column;
}
.seg.stack button {
  text-align: left;
}
.seg.stack button + button {
  border-left: 0;
  border-top: 1px solid var(--line);
}
.opt {
  display: flex;
  align-items: flex-start;
  margin-bottom: 8px;
  line-height: 1.35;
}
.opt input {
  margin-top: 3px;
}
</style>
