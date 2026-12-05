<script setup lang="ts">
import { computed, ref, watch } from "vue";
import FileBatch, { type BatchItem } from "../../toolkit/FileBatch.vue";
import { usePersisted } from "../../toolkit/persisted";
import { useToolI18n } from "../../toolkit/i18n";
import { isInApp } from "../../../stores/settings";
import * as OfficeService from "../../../../bindings/github.com/daemonx666/omnikit/internal/tools/officetools/service";
import messages from "./messages";

const ID = "data.convert";
const { t } = useToolI18n(messages);
const FORMATS = [
  { id: "csv", label: "CSV" },
  { id: "tsv", label: "TSV" },
  { id: "xlsx", label: "XLSX" },
  { id: "json", label: "JSON" },
  { id: "jsonl", label: "JSONL" },
  { id: "md", label: "Markdown" },
  { id: "html", label: "HTML" },
  { id: "sql", label: "SQL" },
];
const to = usePersisted(ID, "to", "csv");
const sheet = usePersisted(ID, "sheet", "first");
const infer = usePersisted(ID, "infer", true);
const header = usePersisted(ID, "header", true);
const bom = usePersisted(ID, "bom", true);
const tableName = ref("");
const items = ref<BatchItem[]>([]);
const sheetNames = ref<string[]>([]);

const workbooks = computed(() => items.value.filter((x) => /^(xlsx|xlsm|xltx|xltm)$/i.test(x.ext)));
const xls = computed(() => items.value.some((x) => x.ext.toLowerCase() === "xls"));
watch(
  workbooks,
  async (w) => {
    if (!isInApp() || !w.length) {
      sheetNames.value = [];
      return;
    }
    const names = new Set<string>();
    for (const x of w.slice(0, 8)) {
      try {
        for (const n of (await OfficeService.ConvertSheets(x.path)) ?? []) names.add(n);
      } catch {
        /* the row shows the error when it runs */
      }
    }
    sheetNames.value = [...names];
    if (sheet.value !== "first" && sheet.value !== "all" && !names.has(sheet.value)) sheet.value = "first";
  },
  { immediate: true },
);

const options = computed(() => ({
  to: to.value,
  sheet: sheet.value,
  infer: infer.value,
  header: header.value,
  tableName: tableName.value.trim(),
  bom: bom.value,
}));
</script>

<template>
  <FileBatch
    :tool-id="ID"
    :exts="['csv', 'tsv', 'txt', 'xlsx', 'xlsm', 'xls', 'json', 'jsonl', 'ndjson']"
    :options="options"
    :start-label="t('start')"
    :drop-hint="t('dropHint')"
    @files="items = $event"
    @finished="items = [...$event]"
  >
    <template #options>
      <div class="field">
        <span class="label">{{ t("to") }}</span>
        <div class="formats">
          <button v-for="f in FORMATS" :key="f.id" class="btn" :class="{ primary: to === f.id }" @click="to = f.id">{{ f.label }}</button>
        </div>
      </div>
      <div v-if="workbooks.length" class="field">
        <label for="dc-sheet">{{ t("sheet") }}</label>
        <select id="dc-sheet" v-model="sheet">
          <option value="first">{{ t("first") }}</option>
          <option value="all">{{ t("all") }}</option>
          <option v-for="n in sheetNames" :key="n" :value="n">{{ n }}</option>
        </select>
      </div>
      <label class="check opt"><input v-model="header" type="checkbox" /> {{ t("header") }}</label>
      <template v-if="to === 'json' || to === 'jsonl' || to === 'sql' || to === 'xlsx'">
        <label class="check opt"><input v-model="infer" type="checkbox" /> {{ t("infer") }}</label>
        <p class="hint small">{{ t("inferHint") }}</p>
      </template>
      <label v-if="to === 'csv' || to === 'tsv'" class="check opt"><input v-model="bom" type="checkbox" /> {{ t("bom") }}</label>
      <div v-if="to === 'sql'" class="field">
        <label for="dc-table">{{ t("tableName") }}</label>
        <input id="dc-table" v-model="tableName" type="text" />
      </div>
      <p v-if="xls" class="hint danger">{{ t("xlsNote") }}</p>
      <p class="hint" style="margin-top: 10px">{{ t("hint") }}</p>
    </template>
  </FileBatch>
</template>

<style scoped>
.formats {
  display: grid;
  grid-template-columns: repeat(4, 1fr);
  gap: 6px;
}
.formats .btn {
  padding: 3px 4px;
  text-align: center;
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
.small {
  font-size: 12px;
  margin: -2px 0 10px 20px;
}
</style>
