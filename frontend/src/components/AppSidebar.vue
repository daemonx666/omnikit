<script setup lang="ts">
import { useRoute } from "vue-router";
import { computed } from "vue";
import { CATEGORIES } from "../tools/categories";
import { toolsIn } from "../tools/registry";
import { useI18n, type MessageKey } from "../i18n/i18n";
import { settings } from "../stores/settings";

defineProps<{ isMac: boolean }>();
const emit = defineEmits<{ search: [] }>();
const route = useRoute();
const { t, locale } = useI18n();
const shortcutLabel = computed(() => (navigator.platform.startsWith("Mac") ? "⌘K" : "Ctrl+K"));
const nextLang = computed(() => (locale.value === "en" ? "zh-CN" : "en"));
function toggleTheme() {
  settings.theme = document.documentElement.dataset.theme === "dark" ? "light" : "dark";
}
const isOn = (path: string) => route.path === path || (path !== "/" && route.path.startsWith(path));
</script>

<template>
  <aside class="side">
    <div class="side-top drag" :class="{ mac: isMac }">
      <div class="brand"><span class="logo">O</span>OmniKit</div>
    </div>
    <button class="search no-drag" @click="emit('search')">
      <span aria-hidden="true">⌕</span>
      <span>{{ t("app.searchPlaceholder") }}</span>
      <kbd>{{ shortcutLabel }}</kbd>
    </button>
    <nav class="nav">
      <RouterLink to="/" :class="{ on: route.path === '/' }"><span class="ic">⌂</span>{{ t("nav.home") }}</RouterLink>
      <h6>{{ t("nav.categories") }}</h6>
      <RouterLink
        v-for="c in CATEGORIES"
        :key="c.id"
        :to="`/category/${c.id}`"
        :class="{ on: isOn(`/category/${c.id}`) || (route.name === 'tool' && String(route.params.id).startsWith(c.id + '.')) }"
      >
        <span class="ic">{{ c.icon }}</span>{{ t(`category.${c.id}` as MessageKey) }}
        <span class="n">{{ toolsIn(c.id).length }}</span>
      </RouterLink>
    </nav>
    <div class="foot">
      <button class="btn" :title="t('settings.language')" @click="settings.language = nextLang">
        {{ nextLang === "en" ? "EN" : "中文" }}
      </button>
      <button class="btn" :title="t('settings.theme')" @click="toggleTheme">◐</button>
      <RouterLink class="btn" to="/settings" :class="{ on: isOn('/settings') }">{{ t("nav.settings") }}</RouterLink>
    </div>
  </aside>
</template>

<style scoped>
.side {
  background: var(--side);
  border-right: 1px solid var(--line);
  display: flex;
  flex-direction: column;
  min-height: 0;
}
.side-top {
  height: var(--titlebar);
  display: flex;
  align-items: center;
  padding: 0 14px;
  flex: none;
}
.side-top.mac {
  padding-left: 82px; /* traffic lights */
}
.brand {
  display: flex;
  align-items: center;
  gap: 8px;
  font-weight: 650;
  font-size: 14px;
}
.logo {
  width: 22px;
  height: 22px;
  border-radius: 6px;
  background: linear-gradient(135deg, var(--accent), #8a5cff);
  color: #fff;
  display: grid;
  place-items: center;
  font-size: 12px;
}
.search {
  margin: 4px 10px 6px;
  display: flex;
  align-items: center;
  gap: 6px;
  background: var(--panel);
  border: 1px solid var(--line);
  border-radius: 8px;
  padding: 5px 8px;
  color: var(--muted);
  text-align: left;
}
.search kbd {
  margin-left: auto;
  font: 11px var(--mono);
  border: 1px solid var(--line);
  border-radius: 4px;
  padding: 0 4px;
}
.nav {
  flex: 1;
  overflow: auto;
  padding: 2px 6px 10px;
}
.nav h6 {
  margin: 12px 8px 4px;
  font-size: 11px;
  font-weight: 600;
  color: var(--muted);
}
.nav a {
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 4px 8px;
  border-radius: 6px;
  color: inherit;
  text-decoration: none;
}
.nav a:hover {
  background: var(--soft);
}
.nav a.on {
  background: var(--panel);
  box-shadow: 0 0 0 1px var(--line);
  font-weight: 600;
}
.ic {
  width: 18px;
  text-align: center;
}
.n {
  margin-left: auto;
  color: var(--muted);
  font-size: 11px;
  font-weight: 400;
}
.foot {
  border-top: 1px solid var(--line);
  padding: 8px 10px;
  display: flex;
  gap: 6px;
}
.foot a {
  color: inherit;
  text-decoration: none;
}
.foot a.on {
  border-color: var(--accent);
}
</style>
