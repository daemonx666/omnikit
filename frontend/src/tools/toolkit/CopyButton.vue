<script setup lang="ts">
import { ref, onBeforeUnmount } from "vue";
import { copyText } from "./clipboard";
import { defineMessages, useToolI18n } from "./i18n";

const props = defineProps<{ text: string; label?: string; primary?: boolean }>();
const { t } = useToolI18n(
  defineMessages({
    "zh-CN": { copy: "复制", copied: "已复制", failed: "复制失败" },
    en: { copy: "Copy", copied: "Copied", failed: "Copy failed" },
  }),
);
const state = ref<"" | "failed" | "copied">("");
let timer: ReturnType<typeof setTimeout> | undefined;
onBeforeUnmount(() => clearTimeout(timer));
async function copy() {
  if (!props.text) return;
  clearTimeout(timer);
  try {
    await copyText(props.text);
    state.value = "copied";
  } catch {
    state.value = "failed";
  }
  timer = setTimeout(() => (state.value = ""), 1600);
}
</script>

<template>
  <button class="btn" aria-live="polite" :class="{ primary, danger: state === 'failed' }" :disabled="!text" @click="copy">
    {{ state ? t(state) : (label ?? t("copy")) }}
  </button>
</template>
