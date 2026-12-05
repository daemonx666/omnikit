<script setup lang="ts">
import { useRouter } from "vue-router";
import { useI18n } from "../i18n/i18n";

defineProps<{ title: string; subtitle?: string; back?: boolean }>();
const router = useRouter();
const { t } = useI18n();
const goBack = () => (window.history.length > 1 ? router.back() : router.push("/"));
</script>

<template>
  <header class="head drag">
    <button v-if="back" class="icon-btn no-drag" :title="t('nav.back')" @click="goBack">←</button>
    <h1>{{ title }}</h1>
    <span v-if="subtitle" class="muted">{{ subtitle }}</span>
    <span class="spacer" />
    <div class="actions no-drag"><slot /></div>
  </header>
</template>

<style scoped>
.head {
  height: var(--titlebar);
  flex: none;
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 0 12px 0 16px;
  border-bottom: 1px solid var(--line);
  background: var(--panel);
}
h1 {
  font-size: 14px;
  font-weight: 600;
  margin: 0;
}
.actions {
  display: flex;
  gap: 4px;
}
</style>
