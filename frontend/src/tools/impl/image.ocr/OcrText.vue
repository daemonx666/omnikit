<script setup lang="ts">
// The recognized text of one image: selectable, with Copy.
import { computed } from "vue";
import CopyButton from "../../toolkit/CopyButton.vue";
import { useToolI18n } from "../../toolkit/i18n";
import { avgConfidence, textOf, type JoinMode, type OcrResultLike } from "./logic";
import messages from "./messages";

const props = defineProps<{ result: OcrResultLike | null | undefined; join: JoinMode }>();
const { t } = useToolI18n(messages);
const text = computed(() => textOf(props.result, props.join));
const conf = computed(() => avgConfidence(props.result));
</script>

<template>
  <div class="ot">
    <div class="ot-head muted">
      <span>{{ t("lines", { n: result?.lines?.length ?? 0 }) }}</span>
      <span v-if="conf !== null">· {{ t("confidence", { pct: conf }) }}</span>
      <span class="spacer" />
      <CopyButton v-if="text" :text="text" />
    </div>
    <pre v-if="text" class="ot-text">{{ text }}</pre>
    <div v-else class="muted">{{ t("noText") }}</div>
  </div>
</template>

<style scoped>
.ot-head {
  display: flex;
  align-items: center;
  gap: 6px;
  font-size: 12px;
  margin-bottom: 4px;
}
.ot-head :deep(.btn) {
  padding: 0 8px;
  font-size: 12px;
}
.ot-text {
  margin: 0;
  max-height: 170px;
  overflow: auto;
  padding: 8px 10px;
  background: var(--soft);
  border-radius: 6px;
  font: inherit;
  font-size: 13px;
  line-height: 1.5;
  white-space: pre-wrap;
  word-break: break-word;
  user-select: text;
  -webkit-user-select: text;
}
</style>
