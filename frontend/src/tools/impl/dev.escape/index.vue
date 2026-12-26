<script setup lang="ts">
import { ref, computed } from "vue";
import TextPanes from "../../toolkit/TextPanes.vue";
import { takePendingInput } from "../../../stores/handoff";
import { useToolI18n } from "../../toolkit/i18n";
import { convert, formats, type Format } from "./escape";
import messages from "./messages";
const { t } = useToolI18n(messages);
const input = ref(takePendingInput("dev.escape") ?? ""),
  mode = ref<Format>("json"),
  decode = ref(false);
const sample = computed(() => {
  const value = 'OmniKit · 文本示例\n<a title="R&D">Hello 👋</a>';
  return decode.value ? convert(value, mode.value, false) : value;
});
const result = computed(() => {
  if (!input.value) return { output: "", status: "", error: false };
  try {
    const output = convert(input.value, mode.value, decode.value);
    return { output, status: t("complete", { n: output.length }), error: false };
  } catch (err) {
    return { output: "", status: t(err instanceof Error && err.message === "size" ? "size" : "invalid"), error: true };
  }
});
</script>
<template>
  <TextPanes v-model="input" v-bind="result" :sample="sample" :placeholder="t('start')" wrap-output>
    <template #options>
      <div class="seg">
        <button
          v-for="key in formats"
          :key="key"
          :class="{ on: key === mode }"
          :aria-pressed="mode === key"
          @click="mode = key"
        >
          {{ t(key) }}
        </button>
      </div>
      <select v-model="decode" :aria-label="t('format')">
        <option :value="false">{{ t("encode") }}</option>
        <option :value="true">{{ t("decode") }}</option>
      </select>
    </template>
    <template #footer
      ><p class="muted">{{ t(mode === "json" ? "jsonHint" : mode === "unicode" ? "unicodeHint" : "htmlHint") }}</p></template
    >
  </TextPanes>
</template>
<style scoped>
p {
  margin: 0;
  font-size: 12px;
}
</style>
