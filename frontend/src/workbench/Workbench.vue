<script setup lang="ts">
import { computed, defineAsyncComponent, ref, watch, type Component } from "vue";
import { useRoute, useRouter } from "vue-router";
import { def, prefs } from "./preferences";
import { dialog, lang, noticeCount } from "./store";
import { paletteOpen } from "../stores/ui";
import Icon from "./Icon.vue";
import OpenFiles from "./tools/OpenFiles.vue";
import Home from "./Home.vue";
import Resume from "./Resume.vue";
import Brief from "./Brief.vue";
const route = useRoute(),
  router = useRouter();
const root = ref<HTMLElement>();
const name = computed(() => String(route.params.section || "home"));
const pageMap: Record<string, Component> = {
  home: Home,
  ai: defineAsyncComponent(() => import("./ai/Assistant.vue")),
  services: defineAsyncComponent(() => import("./ai/AIServices.vue")),
  tasks: defineAsyncComponent(() => import("./Tasks.vue")),
  inbox: defineAsyncComponent(() => import("./Inbox.vue")),
  notifications: defineAsyncComponent(() => import("./Inbox.vue")),
  notes: defineAsyncComponent(() => import("./knowledge/Knowledge.vue")),
  calendar: defineAsyncComponent(() => import("./calendar/Calendar.vue")),
  focus: defineAsyncComponent(() => import("./wellness/Focus.vue")),
  habits: defineAsyncComponent(() => import("./wellness/Habits.vue")),
  news: defineAsyncComponent(() => import("./insights/News.vue")),
  markets: defineAsyncComponent(() => import("./Life.vue")),
  tools: defineAsyncComponent(() => import("./tools/ToolCenter.vue")),
  automation: defineAsyncComponent(() => import("./automation/Automation.vue")),
  sync: defineAsyncComponent(() => import("./portability/Sync.vue")),
  layout: defineAsyncComponent(() => import("./Layout.vue")),
  resume: Resume,
  summary: Brief,
};
const compact = ["home", "ai", "tasks", "inbox", "notifications", "resume", "services", "layout", "summary"];
// Reset only after the previous view has captured its own scroll position.
watch(name, () => root.value?.scrollTo({ top: 0 }),{flush:"post"});
const key = navigator.platform.startsWith("Mac") ? "⌘ K" : "Ctrl K";
const historyState = ref(window.history.state);
watch(
  () => route.fullPath,
  () => (historyState.value = window.history.state),
  { flush: "post" },
);
</script>
<template>
  <div
    class="wb"
    :class="{ 'is-today': name === 'home' }"
    :data-file-drop-target="name === 'home' || name === 'tools' ? '' : undefined"
    id="workspace-surface"
  >
    <header class="wb-bar drag">
      <button
        class="wb-iconbtn no-drag"
        :title="lang('切换侧栏', 'Toggle sidebar')"
        @click="prefs.collapsed = !prefs.collapsed"
      >
        <Icon :name="prefs.collapsed ? 'panel-left-open' : 'panel-left-close'" :size="18" />
      </button>
      <div class="steps no-drag" v-if="name === 'home' || name === 'tools'">
        <button class="wb-iconbtn" :title="lang('后退', 'Back')" :disabled="!historyState?.back" @click="router.back()">
          <Icon name="chevron-left" :size="17" />
        </button>
        <button
          class="wb-iconbtn"
          :title="lang('前进', 'Forward')"
          :disabled="!historyState?.forward"
          @click="router.forward()"
        >
          <Icon name="chevron-right" :size="17" />
        </button>
      </div>
      <b v-if="name !== 'home'">{{ def(name).label }}</b>
      <div class="wb-grow" />
      <template v-if="name === 'home'">
        <RouterLink
          class="wb-iconbtn no-drag"
          to="/workspace/layout"
          :title="lang('调整布局与外观', 'Layout and appearance')"
        >
          <Icon name="sliders-horizontal" :size="17" />
        </RouterLink>
      </template>
      <template v-else>
        <OpenFiles v-if="name === 'tools'" />
        <button class="wb-iconbtn no-drag" :title="lang('全局搜索', 'Search') + ' · ' + key" @click="paletteOpen = true">
          <Icon name="search" :size="17" />
        </button>
      </template>
      <button
        class="wb-iconbtn no-drag notification"
        :title="def('notifications').label"
        @click="router.push('/workspace/notifications')"
      >
        <Icon name="bell" :size="19" /><i v-if="noticeCount" />
      </button>
      <button class="btn create no-drag" @click="dialog = 'new'">
        <Icon name="plus" :size="16" />{{ lang("新建", "New") }}
      </button>
    </header>
    <div ref="root" class="wb-body" :class="{ 'wb-page': !compact.includes(name), 'chat-body': name === 'ai' }">
      <component :is="pageMap[name] ?? Home" :key="name" />
    </div>
  </div>
</template>
<style scoped>
.is-today {
  background: var(--panel);
}
.wb-bar {
  height: var(--titlebar);
  display: flex;
  flex: none;
  gap: 8px;
  align-items: center;
  padding: 0 var(--wb-pad);
  background: var(--panel);
  border-bottom: 1px solid var(--line);
}
.is-today .wb-bar {
  border-color: transparent;
}
.wb-bar b {
  font-size: 14px;
  letter-spacing: -0.15px;
  font-weight: 600;
  margin-left: 5px;
}
.wb-bar > button:first-child {
  margin-left: -6px;
}
.steps {
  display: flex;
  gap: 0;
  padding-left: 8px;
  margin-left: 3px;
  position: relative;
}
.steps:before {
  content: "";
  width: 1px;
  height: 15px;
  position: absolute;
  background: var(--line);
  left: 0;
  top: 8px;
}
.steps .wb-iconbtn {
  width: 26px;
}
.steps .wb-iconbtn:disabled {
  opacity: 0.36;
}
.steps .wb-iconbtn:disabled:hover {
  color: var(--muted);
  background: none;
}
.wb .wb-bar .create {
  color: var(--action-ink);
  background: var(--action);
  font-weight: 550;
  font-size: 12.5px;
  border: 0;
  min-height: 31px;
  padding: 5px 13px 5px 10px;
  margin-left: 7px;
  border-radius: 9px;
  box-shadow:
    0 1px 2px #24190620,
    inset 0 1px #ffffff19;
}
.wb .wb-bar .create:hover {
  background: color-mix(in srgb, var(--action) 85%, var(--muted));
}
.notification {
  position: relative;
}
.notification i {
  position: absolute;
  top: 4px;
  right: 5px;
  width: 8px;
  height: 8px;
  border-radius: 50%;
  background: var(--brand);
  border: 1px solid var(--panel);
}
.chat-body {
  overflow: hidden;
  background: var(--panel);
}
.wb-page > :deep(*) {
  flex-shrink: 0;
}
@media (max-height: 690px) {
  .wb-bar {
    height: 46px;
  }
}
</style>
