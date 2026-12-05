<script setup lang="ts">
import { computed, ref, watch } from "vue";
import TextPanes from "../../toolkit/TextPanes.vue";
import { useToolI18n } from "../../toolkit/i18n";
import { usePersisted } from "../../toolkit/persisted";
import { takePendingInput } from "../../../stores/handoff";
import messages from "./messages";
import { DIALECTS, formatSql, type Dialect, type KeywordCase, type SqlResult } from "./sql";

const ID = "dev.sql-format";
const { t } = useToolI18n(messages);
const SAMPLE =
  "select u.id,u.name,count(o.id) as orders from users u left join orders o on o.user_id=u.id where u.created_at>='2024-01-01' and u.status in ('active','pending') group by u.id,u.name having count(o.id)>0 order by orders desc limit 10;";

const input = ref(takePendingInput(ID) ?? "");
const dialect = usePersisted<Dialect>(ID, "dialect", "sql");
const keywordCase = usePersisted<KeywordCase>(ID, "keywordCase", "upper");
const indent = usePersisted<number | "tab">(ID, "indent", 2);

const result = ref<SqlResult | null>(null);
let seq = 0;
watch(
  [input, dialect, keywordCase, indent],
  async () => {
    const my = ++seq;
    const r = input.value.trim()
      ? await formatSql(input.value, { dialect: dialect.value, keywordCase: keywordCase.value, indent: indent.value })
      : null;
    if (my === seq) result.value = r;
  },
  { immediate: true },
);

const output = computed(() => (result.value?.ok ? result.value.output : ""));
const status = computed(() => {
  const r = result.value;
  if (!r) return "";
  if (r.ok) return t("done");
  const e = r.error;
  return e.line ? t("errorAt", { line: e.line, column: e.column ?? 1, message: e.message }) : t("error", { message: e.message });
});
const CASES: { v: KeywordCase; key: "upper" | "lower" | "preserve" }[] = [
  { v: "upper", key: "upper" },
  { v: "lower", key: "lower" },
  { v: "preserve", key: "preserve" },
];
const INDENTS: { v: number | "tab"; label: string }[] = [
  { v: 2, label: "2" },
  { v: 4, label: "4" },
  { v: "tab", label: "Tab" },
];
</script>

<template>
  <TextPanes
    v-model="input"
    :output="output"
    :status="status"
    :error="result ? !result.ok : false"
    :sample="SAMPLE"
    :placeholder="t('empty')"
  >
    <template #options>
      <span class="muted">{{ t("dialect") }}</span>
      <select v-model="dialect">
        <option v-for="d in DIALECTS" :key="d.id" :value="d.id">{{ d.id === "sql" ? t("standard") : d.name }}</option>
      </select>
      <span class="muted">{{ t("keywordCase") }}</span>
      <div class="seg">
        <button v-for="c in CASES" :key="c.v" :class="{ on: keywordCase === c.v }" @click="keywordCase = c.v">{{ t(c.key) }}</button>
      </div>
      <span class="muted">{{ t("indent") }}</span>
      <div class="seg">
        <button v-for="o in INDENTS" :key="String(o.v)" :class="{ on: indent === o.v }" @click="indent = o.v">{{ o.label }}</button>
      </div>
    </template>
  </TextPanes>
</template>
