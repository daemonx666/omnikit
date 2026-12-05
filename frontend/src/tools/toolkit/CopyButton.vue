<script setup lang="ts">
import { ref } from "vue";
import { copyText } from "./clipboard";
import { defineMessages, useToolI18n } from "./i18n";

const props = defineProps<{ text: string; label?: string; primary?: boolean }>();
const { t } = useToolI18n(defineMessages({ "zh-CN": { copy: "复制", copied: "已复制" }, en: { copy: "Copy", copied: "Copied" } }));
const done = ref(false);
async function copy() {
  if (!props.text) return;
  await copyText(props.text);
  done.value = true;
  setTimeout(() => (done.value = false), 1200);
}
</script>

<template>
  <button class="btn" :class="{ primary }" :disabled="!text" @click="copy">{{ done ? t("copied") : (label ?? t("copy")) }}</button>
</template>
