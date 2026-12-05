<script setup lang="ts">
import { computed } from "vue";
import PageHeader from "../components/PageHeader.vue";
import ToolCard from "../components/ToolCard.vue";
import ClipboardSuggest from "../components/ClipboardSuggest.vue";
import { CATEGORIES } from "../tools/categories";
import { getTool, isImplemented, toolsIn } from "../tools/registry";
import { settings } from "../stores/settings";
import { clipboard, dismissClipboard } from "../stores/clipboard";
import { useI18n, type MessageKey } from "../i18n/i18n";
import type { ToolManifest } from "../tools/types";

const { t } = useI18n();
const resolve = (ids: string[] | null) => (ids ?? []).map(getTool).filter((x): x is ToolManifest => !!x);
const favorites = computed(() => resolve(settings.favorites));
const recent = computed(() => resolve(settings.recent).slice(0, 8));
</script>

<template>
  <PageHeader :title="t('nav.home')" />
  <section class="content">
    <ClipboardSuggest
      v-if="clipboard.detection"
      :detection="clipboard.detection"
      :text="clipboard.text"
      @dismiss="dismissClipboard"
    />
    <h2 class="section-title">★ {{ t("home.favorites") }}</h2>
    <div v-if="favorites.length" class="grid"><ToolCard v-for="x in favorites" :key="x.id" :tool="x" /></div>
    <p v-else class="muted">{{ t("home.noFavorites") }}</p>

    <template v-if="recent.length">
      <h2 class="section-title">🕘 {{ t("home.recent") }}</h2>
      <div class="grid"><ToolCard v-for="x in recent" :key="x.id" :tool="x" /></div>
    </template>

    <h2 class="section-title">{{ t("nav.categories") }}</h2>
    <div class="grid">
      <RouterLink v-for="c in CATEGORIES" :key="c.id" class="cat" :to="`/category/${c.id}`">
        <b>{{ c.icon }} {{ t(`category.${c.id}` as MessageKey) }}</b>
        <span>{{
          t("home.categoryCount", {
            ready: toolsIn(c.id).filter((x) => isImplemented(x.id)).length,
            total: toolsIn(c.id).length,
          })
        }}</span>
      </RouterLink>
    </div>
  </section>
</template>

<style scoped>
.content {
  flex: 1;
  overflow: auto;
  padding: 16px;
}
.cat {
  display: flex;
  flex-direction: column;
  padding: 10px 12px;
  border: 1px solid var(--line);
  border-radius: var(--radius);
  background: var(--panel);
  color: inherit;
  text-decoration: none;
}
.cat:hover {
  border-color: var(--accent);
}
.cat span {
  color: var(--muted);
  font-size: 12px;
}
</style>
