<script setup lang="ts">
// The palette itself (search box, results, key hints). Used inside the in-app
// overlay (CommandPalette) and by the floating palette window (/float/palette).
import { computed, nextTick, ref, watch } from "vue";
import { getTool, isImplemented, searchIndex } from "../tools/registry";
import { search, toolName } from "../lib/search";
import { CATEGORIES } from "../tools/categories";
import { settings } from "../stores/settings";
import { useI18n } from "../i18n/i18n";
import type { ToolManifest } from "../tools/types";

const emit = defineEmits<{ pick: [tool: ToolManifest]; close: [] }>();
const { t, locale } = useI18n();
const query = ref("");
const selected = ref(0);
const input = ref<HTMLInputElement>();
const list = ref<HTMLElement>();

const results = computed<ToolManifest[]>(() => {
  if (query.value.trim()) return search(searchIndex.value, query.value, { recent: settings.recent ?? [] });
  const ids = [...(settings.recent ?? []), ...(settings.favorites ?? [])];
  return [...new Set(ids)].map(getTool).filter((x): x is ToolManifest => !!x).slice(0, 10);
});
const icon = (tool: ToolManifest) => tool.icon ?? CATEGORIES.find((c) => c.id === tool.category)?.icon;
watch(query, () => (selected.value = 0));

/** Clear the query and focus the search box. */
async function reset() {
  query.value = "";
  selected.value = 0;
  await nextTick();
  input.value?.focus();
}
function go(tool?: ToolManifest) {
  if (tool) emit("pick", tool);
}
function move(d: number) {
  const n = results.value.length;
  if (!n) return;
  selected.value = (selected.value + d + n) % n;
  nextTick(() => list.value?.children[selected.value]?.scrollIntoView({ block: "nearest" }));
}
defineExpose({ reset });
</script>

<template>
  <div class="palette" role="dialog" :aria-label="t('app.searchPlaceholder')">
    <input
      ref="input"
      v-model="query"
      :placeholder="t('palette.placeholder')"
      spellcheck="false"
      autocomplete="off"
      @keydown.down.prevent="move(1)"
      @keydown.up.prevent="move(-1)"
      @keydown.enter.prevent="go(results[selected])"
      @keydown.esc.prevent="emit('close')"
    />
    <slot name="top" />
    <ul ref="list">
      <li
        v-for="(r, i) in results"
        :key="r.id"
        :class="{ on: i === selected }"
        @mousemove="selected = i"
        @click="go(r)"
      >
        <span class="ic">{{ icon(r) }}</span>
        <span>{{ toolName(r, locale).primary }}</span>
        <span v-if="toolName(r, locale).secondary !== toolName(r, locale).primary" class="muted">{{ toolName(r, locale).secondary }}</span>
        <small>{{ isImplemented(r.id) ? t("tool.ready") : t("tool.planned") }}</small>
      </li>
      <li v-if="!results.length" class="empty">{{ t("palette.empty") }}</li>
    </ul>
    <div class="hint">
      <span>↑↓ {{ t("palette.move") }}</span><span>↵ {{ t("palette.open") }}</span><span>esc {{ t("palette.close") }}</span>
    </div>
  </div>
</template>

<style scoped>
.palette {
  display: flex;
  flex-direction: column;
  width: min(580px, 90vw);
  background: var(--panel);
  border: 1px solid var(--line);
  border-radius: 12px;
  box-shadow: 0 20px 60px rgba(0, 0, 0, 0.25);
  overflow: hidden;
}
input {
  width: 100%;
  border: 0;
  border-bottom: 1px solid var(--line);
  background: transparent;
  padding: 14px 16px;
  font-size: 15px;
  outline: none;
}
ul {
  list-style: none;
  margin: 0;
  padding: 6px;
  max-height: min(340px, 50vh);
  overflow: auto;
}
li {
  display: flex;
  align-items: center;
  gap: 10px;
  padding: 7px 10px;
  border-radius: 6px;
  cursor: pointer;
}
li.on {
  background: var(--accent-soft);
}
li small {
  margin-left: auto;
  color: var(--muted);
}
li.empty {
  color: var(--muted);
  cursor: default;
}
.ic {
  width: 18px;
  text-align: center;
}
.hint {
  display: flex;
  gap: 14px;
  border-top: 1px solid var(--line);
  padding: 6px 12px;
  font-size: 11px;
  color: var(--muted);
}
</style>
