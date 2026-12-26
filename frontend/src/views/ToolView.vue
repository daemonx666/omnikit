<script setup lang="ts">
import { computed, watch, provide, shallowRef } from "vue";
import { activeEditorKey, workingDocument, type WorkingDocument } from "../workbench/tools/workingDocument";
import ToolGlyph from "../workbench/tools/ToolGlyph.vue";
import { togglePinned, pinnedTools } from "../workbench/tools/pins";
import { prefs } from "../workbench/preferences";
import { paletteOpen } from "../stores/ui";
import { lang } from "../workbench/store";
import Icon from "../workbench/Icon.vue";
import PageHeader from "../components/PageHeader.vue";
import ToolActions from "../workbench/tools/ToolActions.vue";
import { getTool, toolComponent } from "../tools/registry";
import { isFavorite, markRecent, toggleFavorite } from "../stores/settings";
import { toolName } from "../lib/search";
import { useI18n, type MessageKey } from "../i18n/i18n";

import { outputChannel } from "../stores/handoff";
const props = withDefaults(defineProps<{ id: string; active?: boolean; session?: WorkingDocument }>(), { active: true });
provide(
  activeEditorKey,
  computed(() => props.active),
);
if (props.session) provide(workingDocument, props.session);
provide(outputChannel, shallowRef<(() => string) | null>(null));
const { t, locale } = useI18n();
const tool = computed(() => getTool(props.id));
const comp = computed(() => toolComponent(props.id));
const names = computed(() => (tool.value ? toolName(tool.value, locale.value) : null));
watch(
  () => (props.active ? props.id : ""),
  (id) => id && tool.value && markRecent(id),
  { immediate: true },
);
</script>

<template>
  <template v-if="tool && names">
    <PageHeader
      back
      :title="`${tool.icon ? tool.icon + ' ' : ''}${names.primary}`"
      :subtitle="t(`category.${tool.category}` as MessageKey)"
    >
      <template #leading><ToolGlyph :id="id" :size="30" /></template>
      <slot />
      <button class="icon-btn" :title="lang('切换侧栏', 'Toggle sidebar')" @click="prefs.collapsed = !prefs.collapsed">
        <Icon name="panel-left" :size="17" />
      </button>
      <button class="icon-btn" :title="t('app.searchPlaceholder')" @click="paletteOpen = true">
        <Icon name="search" :size="17" />
      </button>
      <i />
      <button
        class="icon-btn"
        :title="pinnedTools.includes(id) ? lang('取消固定', 'Unpin') : lang('固定到侧栏', 'Pin to sidebar')"
        :aria-pressed="pinnedTools.includes(id)"
        @click="togglePinned(id)"
      >
        <Icon name="pin" :size="16" />
      </button>
      <button
        class="icon-btn favorite"
        :aria-pressed="isFavorite(tool.id)"
        :title="isFavorite(tool.id) ? t('tool.unfavorite') : t('tool.favorite')"
        @click="toggleFavorite(tool.id)"
      >
        <Icon name="star" :size="17" />
      </button>
      <ToolActions v-if="active" :key="tool.id" :tool-id="tool.id" />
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
.icon-btn {
  display: flex;
  align-items: center;
  justify-content: center;
  width: 30px;
  height: 30px;
}
.icon-btn[aria-pressed="true"] {
  color: var(--accent);
  background: var(--accent-soft);
}
.favorite[aria-pressed="true"] {
  color: #cf7d09;
  background: none;
}
.favorite[aria-pressed="true"] :deep(svg) {
  fill: #ffc658;
}
i {
  height: 16px;
  width: 1px;
  background: var(--line);
  margin-inline: 3px;
}
.tool-body {
  padding: 16px clamp(14px, 1.6vw, 26px);
  min-width: 0;
}
</style>
