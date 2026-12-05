<script setup lang="ts">
import { computed } from "vue";
import PageHeader from "../components/PageHeader.vue";
import ToolCard from "../components/ToolCard.vue";
import { isImplemented, toolsIn } from "../tools/registry";
import { CATEGORIES } from "../tools/categories";
import { useI18n, type MessageKey } from "../i18n/i18n";
import type { CategoryId } from "../tools/types";
import AiSetup from "../tools/toolkit/AiSetup.vue";
import { aiConfigured } from "../tools/toolkit/ai";

const props = defineProps<{ id: string }>();
const { t } = useI18n();
const valid = computed(() => CATEGORIES.some((c) => c.id === props.id));
// Ready tools first, then catalog order.
const tools = computed(() =>
  valid.value
    ? [...toolsIn(props.id as CategoryId)].sort((a, b) => Number(isImplemented(b.id)) - Number(isImplemented(a.id)))
    : [],
);
</script>

<template>
  <PageHeader
    :title="valid ? t(`category.${id}` as MessageKey) : id"
    :subtitle="t('category.toolCount', { n: tools.length })"
  />
  <section class="content">
    <AiSetup v-if="id === 'ai' && !aiConfigured" class="ai-guide" />
    <div class="grid"><ToolCard v-for="x in tools" :key="x.id" :tool="x" /></div>
  </section>
</template>

<style scoped>
.ai-guide {
  margin-bottom: 14px;
}
.content {
  flex: 1;
  overflow: auto;
  padding: 16px;
}
</style>
