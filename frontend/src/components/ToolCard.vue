<script setup lang="ts">
import { computed } from "vue";
import type { ToolManifest } from "../tools/types";
import { isImplemented } from "../tools/registry";
import { toolName } from "../lib/search";
import { useI18n } from "../i18n/i18n";

const props = defineProps<{ tool: ToolManifest }>();
const { t, locale } = useI18n();
const names = computed(() => toolName(props.tool, locale.value));
const ready = computed(() => isImplemented(props.tool.id));
</script>

<template>
  <RouterLink class="card" :class="{ planned: !ready }" :to="`/tool/${tool.id}`">
    <b><span v-if="tool.icon" class="ic">{{ tool.icon }}</span>{{ names.primary }}</b>
    <span class="row">
      <span class="sub">{{ names.secondary !== names.primary ? names.secondary : tool.description?.[locale] ?? "" }}</span>
      <i v-if="!ready" class="tag">{{ t("tool.planned") }}</i>
    </span>
  </RouterLink>
</template>

<style scoped>
.card {
  display: flex;
  flex-direction: column;
  gap: 1px;
  min-height: 58px;
  padding: 10px 12px;
  border: 1px solid var(--line);
  border-radius: var(--radius);
  background: var(--panel);
  color: inherit;
  text-decoration: none;
}
.card:hover {
  border-color: var(--accent);
}
.card b {
  font-weight: 600;
}
.ic {
  margin-right: 5px;
}
.row {
  display: flex;
  align-items: center;
  gap: 6px;
  min-width: 0;
}
.sub {
  color: var(--muted);
  font-size: 12px;
  min-width: 0;
  overflow: hidden;
  white-space: nowrap;
  text-overflow: ellipsis;
}
.card.planned b,
.card.planned .sub {
  opacity: 0.7;
}
.tag {
  margin-left: auto;
  flex: none;
  font-style: normal;
  font-size: 10px;
  padding: 0 5px;
  border-radius: 4px;
  background: var(--soft);
  color: var(--muted);
}
</style>
