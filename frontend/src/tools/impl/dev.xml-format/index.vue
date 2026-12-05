<script setup lang="ts">
import { computed, ref, watch } from "vue";
import TextPanes from "../../toolkit/TextPanes.vue";
import { useToolI18n } from "../../toolkit/i18n";
import { usePersisted } from "../../toolkit/persisted";
import { takePendingInput } from "../../../stores/handoff";
import messages from "./messages";
import { formatXml, type Indent, type XmlResult } from "./xml";

const ID = "dev.xml-format";
const { t } = useToolI18n(messages);
const SAMPLE =
  '<?xml version="1.0" encoding="UTF-8"?><catalog><!-- books --><book id="b1" lang="zh"><title>三体</title><price currency="CNY">39.50</price><note><![CDATA[a < b & c]]></note></book><book id="b2"/></catalog>';

const input = ref(takePendingInput(ID) ?? "");
const indent = usePersisted<Indent | 0>(ID, "indent", 2);
const result = ref<XmlResult | null>(null);
let seq = 0;
watch(
  [input, indent],
  async () => {
    const my = ++seq;
    const r = input.value.trim() ? await formatXml(input.value, indent.value) : null;
    if (my === seq) result.value = r;
  },
  { immediate: true },
);

const output = computed(() => (result.value?.ok ? result.value.output : ""));
const status = computed(() => {
  const r = result.value;
  if (!r) return "";
  return r.ok ? t("valid") : t("error", { line: r.error.line, column: r.error.column, message: r.error.message });
});
const INDENTS: { v: Indent | 0; label: () => string }[] = [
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
    </template>
    <template #footer>
      <p class="hint">{{ t("note") }}</p>
    </template>
  </TextPanes>
</template>
