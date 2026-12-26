<script setup lang="ts">
import { computed, ref, watch } from "vue";
import { tokens } from "./jsonTokens";
import { locale } from "../../i18n/i18n";
const props = defineProps<{ text: string }>();
const parts = computed(() => tokens(props.text));
const gutter = ref<HTMLElement>(),
  body = ref<HTMLElement>();
const lines = computed(() => {
  if (!parts.value) return "";
  const count = props.text.split("\n").length;
  return Array.from({ length: count }, (_, i) => String(i + 1)).join("\n");
});
function sync() {
  if (gutter.value && body.value) gutter.value.scrollTop = body.value.scrollTop;
}
watch(() => props.text, sync, { flush: "post" });
</script>
<template>
  <div class="formatted">
    <pre ref="gutter" v-if="lines" class="numbers" aria-hidden="true">{{ lines }}</pre>
    <pre
      ref="body"
      class="out selectable"
      tabindex="0"
      :aria-label="locale === 'en' ? 'Formatted JSON' : '格式化结果'"
      @scroll="sync"
    ><template v-if="parts"><span v-for="(part,i) in parts" :key="i" :class="part.type">{{part.text}}</span></template><template v-else>{{text}}</template></pre>
  </div>
</template>
<style scoped>
.formatted {
  display: flex;
  min-width: 0;
  min-height: 0;
  flex: 1;
  font-size: 13px;
}
.formatted pre {
  font: 13px/1.8 var(--mono);
  padding: 14px 15px;
  margin: 0;
  tab-size: 4;
}
.formatted .numbers {
  user-select: none;
  overflow: hidden;
  color: var(--muted);
  font-size: 11px;
  line-height: 23.4px;
  background: var(--bg);
  text-align: right;
  min-width: 38px;
  padding: 14px 10px 36px;
  border-right: 1px solid var(--line);
  flex: none;
  font-variant-numeric: tabular-nums;
}
.formatted .out {
  min-width: 0;
  flex: 1;
  white-space: pre;
  overflow: auto;
}
.out:focus-visible {
  outline: 0;
}
.field {
  color: var(--key, #775096);
  display: inline;
  margin: 0;
  font-weight: 550;
}
.value {
  color: var(--val, #237251);
}
.number {
  color: var(--num, #155f9e);
}
.literal {
  color: var(--lit, #b13d19);
}
.punct {
  color: var(--muted);
}
:global([data-theme="dark"] .formatted) {
  --key: #d4abe7;
  --val: #94d4a8;
  --num: #8dc9fc;
  --lit: #ffac71;
}
</style>
