<script setup lang="ts">
import { computed, ref } from "vue";
import TextPanes from "../../toolkit/TextPanes.vue";
import { useToolI18n } from "../../toolkit/i18n";
import { usePersisted } from "../../toolkit/persisted";
import { takePendingInput } from "../../../stores/handoff";
import messages from "./messages";
import { format, type Indent } from "./json";

const ID = "dev.json-format";
const { t } = useToolI18n(messages);
const SAMPLE =
  '{"name":"OmniKit","version":"0.1.0","local":true,"id":12345678901234567890,"tools":{"total":657,"firstRelease":98},"categories":["image","pdf","dev"]}';

const input = ref(takePendingInput(ID) ?? "");
const indent = usePersisted<Indent>(ID, "indent", 2);
const sortKeys = usePersisted(ID, "sortKeys", false);

const result = computed(() =>
  input.value.trim() ? format(input.value, { indent: indent.value, sortKeys: sortKeys.value }) : null,
);
const output = computed(() => (result.value?.ok ? result.value.output : ""));
const status = computed(() => {
  const r = result.value;
  if (!r) return "";
  return r.ok ? t("valid") : t("error", { line: r.error.line, column: r.error.column, message: r.error.message });
});
const INDENTS: { v: Indent; label: () => string }[] = [
  { v: 2, label: () => "2" },
  { v: 4, label: () => "4" },
  { v: "tab", label: () => "Tab" },
  { v: 0, label: () => t("minify") },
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
      <span class="muted">{{ t("indent") }}</span>
      <div class="seg">
        <button v-for="o in INDENTS" :key="String(o.v)" :class="{ on: indent === o.v }" @click="indent = o.v">
          {{ o.label() }}
        </button>
      </div>
      <label class="check"><input v-model="sortKeys" type="checkbox" /> {{ t("sortKeys") }}</label>
    </template>
    <template #footer>
      <p class="hint">{{ t("preserveNote") }}</p>
    </template>
  </TextPanes>
</template>
