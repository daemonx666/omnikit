<script setup lang="ts">
import { computed, watch, nextTick, ref } from "vue";
import { useRoute } from "vue-router";
import { useI18n } from "../i18n/i18n";
import { settings } from "../stores/settings";
import { update } from "../stores/update";
import { getTool } from "../tools/registry";
import { toolName } from "../lib/search";
import { byKind, lang, reviews } from "../workbench/store";
import { def, pathFor, prefs, visibleSections } from "../workbench/preferences";
import { pinnedTools } from "../workbench/tools/pins";
import mark from "../workbench/mark.svg";
import ToolGlyph from "../workbench/tools/ToolGlyph.vue";
import Icon from "../workbench/Icon.vue";
defineProps<{ isMac: boolean }>();
defineEmits<{ search: [] }>();
const route = useRoute();
const { t, locale } = useI18n();
const pinned = computed(() =>
  pinnedTools.value.flatMap((id) => {
    const v = getTool(id);
    return v ? [v] : [];
  }),
);
const count = (key: string) => (key === "inbox" ? byKind("inbox").length : key === "notes" ? reviews.value.length : 0);
const current = (key: string) =>
  route.path === pathFor(key) ||
  (key === "tools" &&
    (route.name === "category" ||
      (route.name === "tool" &&
        route.params.id !== "utilities.clipboard-history" &&
        !pinnedTools.value.includes(String(route.params.id)))));
const groups = computed(() => [
  ["main", lang("常用", "Main")],
  ["work", lang("我的空间", "Workspace")],
  ["utility", lang("效率", "Productivity")],
  ["extras", lang("更多", "More")],
]);
const nav = ref<HTMLElement>();
const folded = (i: number) => !prefs.collapsed && prefs.folded.includes(groups.value[i][0]);
watch(
  () => route.path,
  async () => {
    await nextTick();
    nav.value?.querySelector(".on")?.scrollIntoView({ block: "nearest" });
  },
  { immediate: true },
);
const currentGroup = (i: number) => visibleSections.value[i]?.some(current);
const themes = computed(() => [
  { id: "system", label: lang("跟随系统", "System"), icon: "monitor" },
  { id: "light", label: lang("浅色", "Light"), icon: "sun" },
  { id: "dark", label: lang("深色", "Dark"), icon: "moon" },
]);
const currentTheme = computed(() => themes.value.find((v) => v.id === settings.theme) ?? themes.value[0]);
const nextTheme = computed(() => themes.value[(themes.value.indexOf(currentTheme.value) + 1) % themes.value.length]);
function toggle(i: number) {
  const id = groups.value[i][0];
  prefs.folded = folded(i) ? prefs.folded.filter((v) => v !== id) : [...prefs.folded, id];
}
</script>
<template>
  <aside class="side" :class="{ compact: prefs.collapsed, mac: isMac }">
    <div class="brand drag"><img :src="mark" alt="" width="31" height="31" /><strong>OmniKit</strong></div>
    <nav ref="nav" :aria-label="lang('主导航', 'Main navigation')">
      <template v-for="(group, k) in visibleSections" :key="groups[k][0]">
        <template v-if="k === 1 && pinned.length">
          <h6>{{ lang("已固定", "Pinned") }}</h6>
          <RouterLink
            v-for="p in pinned"
            :key="p.id"
            :class="{ on: route.params.id === p.id }"
            :to="'/tool/' + p.id"
            :title="toolName(p, locale).primary"
            :aria-label="toolName(p, locale).primary"
          >
            <ToolGlyph :id="p.id" :size="21" /><span class="name">{{ toolName(p, locale).primary }}</span>
          </RouterLink>
        </template>
        <button
          v-if="k && group.length && !prefs.collapsed"
          class="group-toggle"
          @click="toggle(k)"
          :aria-expanded="!folded(k)"
        >
          {{ groups[k][1] }}
          <i v-if="folded(k) && currentGroup(k)" />
          <Icon name="chevron-right" :size="13" />
        </button>
        <div v-if="group.length" class="group" :class="{ folded: folded(k) }" :inert="folded(k) || undefined">
          <div>
            <RouterLink
              v-for="key in group"
              :key="key"
              :to="pathFor(key)"
              :aria-label="def(key).label"
              :aria-current="current(key) ? 'page' : undefined"
              :title="def(key).label"
              :class="{ on: current(key) }"
            >
              <Icon :name="def(key).icon" :size="17" /><span class="name">{{ def(key).label }}</span>
              <span v-if="count(key)" class="n">{{ count(key) }}</span>
            </RouterLink>
          </div>
        </div>
      </template>
    </nav>
    <RouterLink
      v-if="update.latest"
      class="upd"
      to="/settings/about"
      :title="t('update.available', { version: update.latest.version })"
    >
      <i /><span class="name">{{ t("update.available", { version: update.latest.version }) }}</span>
    </RouterLink>
    <div class="controls">
      <button @click="$emit('search')" :title="t('app.searchPlaceholder')"><Icon name="search" :size="16" /></button>
      <button
        :title="t('settings.theme') + ' · ' + currentTheme.label + ' → ' + nextTheme.label"
        @click="settings.theme = nextTheme.id"
      >
        <Transition name="wheel" mode="out-in"
          ><Icon :key="currentTheme.id" :name="currentTheme.icon" :size="16"
        /></Transition>
      </button>
      <button :title="t('settings.language')" @click="settings.language = locale === 'en' ? 'zh-CN' : 'en'">
        {{ locale === "en" ? "中" : "EN" }}
      </button>
      <RouterLink to="/settings" :class="{ on: route.path.startsWith('/settings') }" :title="t('nav.settings')"
        ><Icon name="settings" :size="17"
      /></RouterLink>
    </div>
    <RouterLink to="/workspace/layout" class="user" :title="def('layout').label">
      <span class="avatar">{{ Array.from(prefs.name || "O")[0].toUpperCase() }}</span>
      <span class="name"
        >{{ prefs.name || lang("个人空间", "Personal") }}<small>{{ def("layout").label }}</small></span
      >
      <Icon name="chevrons-up-down" :size="14" />
    </RouterLink>
  </aside>
</template>
<style scoped>
.side {
  display: flex;
  flex-direction: column;
  min-height: 0;
  min-width: 0;
  gap: 6px;
  padding: 0 clamp(11px, 1vw, 16px) 4px;
  color: var(--wb-ink);
  overflow: hidden;
}
.brand,
.user,
a,
button {
  display: flex;
  align-items: center;
}
.brand {
  padding: 0 10px;
  height: clamp(55px, 8.4vh, 78px);
  gap: 9px;
  flex: none;
}
.brand strong {
  font-weight: 700;
  font-size: 20px;
  color: var(--text);
  letter-spacing: -0.76px;
}
.brand img {
  flex: none;
  filter: drop-shadow(0 1px 1px #a5401617);
}
.mac .brand {
  height: clamp(72px, 10vh, 92px);
  padding-top: 24px;
}
nav {
  padding-inline: 2px;
  flex: 1;
  min-height: 0;
  overflow: auto;
  scrollbar-width: none;
  scroll-padding: 10px;
}
a,
button {
  border: none;
  background: none;
  text-decoration: none;
  color: inherit;
  min-width: 0;
  border-radius: 9px;
  gap: 11px;
  white-space: nowrap;
  font-size: 14px;
  text-align: left;
}
nav a,
.upd {
  margin: 2px 0;
  padding: 0 12px;
  min-height: clamp(30px, 4.35vh, 40px);
  font-weight: 480;
}
nav a .wb-icon,
.controls,
.user .wb-icon {
  color: var(--muted);
}
a:hover,
button:hover {
  color: var(--text);
  background: color-mix(in srgb, var(--muted) 9%, transparent);
}
a.on {
  background: var(--panel);
  box-shadow:
    0 1px 3px #15120b0a,
    0 0 0 1px #6456380a;
  color: var(--text);
  font-weight: 630;
}
a.on .wb-icon {
  color: var(--accent);
}
a.on .wb-icon :deep(svg) {
  stroke-width: 2.05;
}
.group {
  display: grid;
  grid-template-rows: 1fr;
  transition:
    grid-template-rows 0.23s var(--ease),
    opacity 0.2s;
}
.group > div {
  overflow: hidden;
}
.group.folded {
  grid-template-rows: 0fr;
  opacity: 0;
}
.group-toggle,
h6 {
  width: 100%;
  padding: 0 11px;
  margin: clamp(10px, 1.75vh, 20px) 0 3px;
  height: 24px;
  font-weight: 550;
  font-size: 11.5px;
  letter-spacing: 0.01em;
  color: var(--muted);
}
.group-toggle .wb-icon {
  margin-left: auto;
  transition: transform 0.23s var(--ease);
  opacity: 0.8;
}
.group-toggle[aria-expanded="true"] .wb-icon {
  transform: rotate(90deg);
}
.name {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.n {
  margin-left: auto;
  font: 500 11px var(--mono);
  border-radius: 6px;
  background: var(--accent-soft);
  padding: 3px 5px;
  color: var(--accent);
}
.controls {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 3px;
  padding: 3px;
  flex: none;
}
.controls > * {
  justify-content: center;
  width: 33px;
  height: 30px;
  font-size: 11.5px;
  font-weight: 580;
  letter-spacing: 0.3px;
  padding: 0;
}
.user {
  padding: 13px 8px 3px;
  gap: 10px;
  border-radius: 0;
  border-top: 1px solid var(--line);
  font-size: 13px;
  font-weight: 600;
  flex: none;
}
.user:hover {
  background: none;
  color: var(--accent);
}
.user .name {
  flex: 1;
}
.user small {
  display: block;
  font-weight: 400;
  color: var(--muted);
  font-size: 11px;
  margin-top: 1px;
}
.avatar {
  width: 32px;
  height: 32px;
  border-radius: 50%;
  display: grid;
  place-items: center;
  flex: none;
  color: var(--action-ink);
  background: linear-gradient(135deg, color-mix(in srgb, var(--action) 73%, var(--muted)), var(--action));
  font-weight: 590;
  font-size: 14px;
  box-shadow: inset 0 1px 1px #ffffff26;
}
.upd {
  color: var(--accent);
  font-size: 12px;
}
.upd i,
.group-toggle i {
  width: 6px;
  height: 6px;
  background: var(--brand);
  border-radius: 50%;
  flex: none;
}
.compact .brand strong,
.compact .name,
.compact .n,
.compact .user > .wb-icon,
.compact .controls > *:nth-child(2),
.compact .controls > *:nth-child(3) {
  display: none;
}
.compact .brand,
.compact a {
  justify-content: center;
  padding-inline: 0;
}
.compact .controls {
  flex-direction: column;
}
.compact h6,
.compact .group + .group {
  font-size: 0;
  border-top: 1px solid var(--line);
  margin-top: 7px;
  padding-top: 5px;
}
.compact h6 {
  height: 0;
}
.wheel-enter-active,
.wheel-leave-active {
  transition:
    transform 0.14s var(--ease),
    opacity 0.12s;
}
.wheel-enter-from {
  transform: rotate(-35deg) scale(0.65);
  opacity: 0;
}
.wheel-leave-to {
  transform: rotate(35deg) scale(0.65);
  opacity: 0;
}
@media (max-height: 725px) {
  .side {
    gap: 2px;
  }
  .user {
    padding-top: 7px;
  }
  .group-toggle,
  h6 {
    height: 21px;
    margin-top: 7px;
  }
  .brand {
    height: 48px;
  }
  .mac .brand {
    height: 65px;
  }
  nav a {
    min-height: 29px;
    font-size: 13px;
    margin: 1px 0;
  }
}
@media (max-height: 635px) {
  .side:not(.compact) nav a {
    min-height: 26px;
  }
  .group-toggle,
  h6 {
    margin-top: 5px;
  }
}
</style>
