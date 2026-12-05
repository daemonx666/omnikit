<script setup lang="ts">
import { computed, watch } from "vue";
import PageHeader from "../components/PageHeader.vue";
import { getTool, toolComponent } from "../tools/registry";
import { isFavorite, markRecent, toggleFavorite } from "../stores/settings";
import { toolName } from "../lib/search";
import { useI18n, type MessageKey } from "../i18n/i18n";

const props = defineProps<{ id: string }>();
const { t, locale } = useI18n();
const tool = computed(() => getTool(props.id));
const comp = computed(() => toolComponent(props.id));
const names = computed(() => (tool.value ? toolName(tool.value, locale.value) : null));
watch(
  () => props.id,
  (id) => tool.value && markRecent(id),
  { immediate: true },
);
</script>

<template>
  <template v-if="tool && names">
    <PageHeader
      back
      :title="`${tool.icon ? tool.icon + ' ' : ''}${names.primary}`"
      :subtitle="names.secondary !== names.primary ? `${t(`category.${tool.category}` as MessageKey)} · ${names.secondary}` : t(`category.${tool.category}` as MessageKey)"
    >
      <button
        class="icon-btn"
        :title="isFavorite(tool.id) ? t('tool.unfavorite') : t('tool.favorite')"
        @click="toggleFavorite(tool.id)"
      >
        {{ isFavorite(tool.id) ? "★" : "☆" }}
      </button>
    </PageHeader>
    <section class="tool-body">
      <component :is="comp" v-if="comp" :key="tool.id" />
      <div v-else class="planned">
        <div class="big">🧩</div>
        <h2>{{ t("tool.comingSoon") }}</h2>
        <p class="muted">{{ t("tool.comingSoonSub") }}</p>
      </div>
    </section>
  </template>
  <template v-else>
    <PageHeader back :title="id" />
  </template>
</template>

<style scoped>
.tool-body {
  flex: 1;
  min-height: 0;
  display: flex;
  flex-direction: column;
  padding: 12px 16px 16px;
}
.planned {
  margin: 12vh auto 0;
  max-width: 440px;
  text-align: center;
}
.big {
  font-size: 34px;
}
h2 {
  font-size: 16px;
  margin: 6px 0;
}
</style>
