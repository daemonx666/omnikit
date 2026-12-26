<script setup lang="ts">
import Icon from "../workbench/Icon.vue";
import { useRouter } from "vue-router";
import { useI18n } from "../i18n/i18n";

defineProps<{ title: string; subtitle?: string; back?: boolean }>();
const router = useRouter();
const { t } = useI18n();
const goBack = () => (window.history.state?.back ? router.back() : router.push("/"));
</script>

<template>
  <header class="head drag">
    <button v-if="back" class="icon-btn no-drag" :title="t('nav.back')" @click="goBack">
      <Icon name="arrow-left" :size="18" />
    </button>
    <slot name="leading" />
    <h1 :title="title">{{ title }}</h1>
    <span v-if="subtitle" class="muted wb-clip">{{ subtitle }}</span>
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
h1 {
  font-size: 15px;
  letter-spacing: -0.25px;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.head {
  gap: 10px;
  padding-inline: 14px 18px;
}
.head > button,
.actions {
  display: flex;
  align-items: center;
  flex: none;
}
.head > button {
  padding-inline: 5px;
}
.head > .muted {
  font-size: 12px;
  max-width: 35%;
}
.actions {
  gap: 6px;
}
@media (max-width: 1050px) {
  .head > .muted {
    display: none;
  }
}
</style>
