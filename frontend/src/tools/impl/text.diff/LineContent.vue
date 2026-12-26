<script setup lang="ts">
import { computed } from "vue";
import { clipParts, type InlinePart } from "./presentation";
const props = defineProps<{ text?: string; parts?: InlinePart[] }>();
const visible = computed(() => clipParts(props.parts ?? [{ text: props.text ?? "", changed: false }], 12_000));
</script>
<template>
  <template v-for="(part, i) in visible" :key="i"
    ><mark v-if="part.changed" class="inline-change">{{ part.text }}</mark
    ><span v-else>{{ part.text }}</span></template
  >
</template>
<style scoped>
.inline-change {
  color: inherit;
  background: var(--inline-highlight, var(--accent-soft));
  border-radius: 2px;
  padding: 1px 0;
  box-decoration-break: clone;
  -webkit-box-decoration-break: clone;
}
</style>
