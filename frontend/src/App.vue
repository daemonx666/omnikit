<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, watch, ref } from "vue";
import { useRoute, useRouter } from "vue-router";
import { System } from "@wailsio/runtime";
import {
  startWorkspace,
  clock,
  toast,
  storageError,
  editEntry,
  closeWorkspaceDialogForNavigation,
  item,
  dialog,
  say,
  lang,
  byKind,
  hm,
} from "./workbench/store";
import { prefs, pathFor, sections } from "./workbench/preferences";
import SystemBar from "./workbench/insights/SystemBar.vue";
import WorkspaceDialog from "./workbench/WorkspaceDialog.vue";
import ConfirmationHost from "./components/ConfirmationHost.vue";
import { question } from "./components/confirmation";
import "./workbench/workbench.css";
import "./workbench/surface.css";
import ToolDeck from "./workbench/tools/ToolDeck.vue";
import AppSidebar from "./components/AppSidebar.vue";
import CommandPalette from "./components/CommandPalette.vue";
import { checkClipboard } from "./stores/clipboard";
import { paletteOpen } from "./stores/ui";
import { isInApp, settings } from "./stores/settings";
import { sendToTool } from "./stores/handoff";
import { locale } from "./i18n/i18n";
import { onNavigate, setDesktopLocale } from "./tools/toolkit/desktop";

const route = useRoute();
const changing = ref(false);
const resizing = ref(false);
const temporary = ref(0),
  handle = ref<HTMLDivElement>();
const width = computed(() => temporary.value || prefs.sideWidth || 0);
function clampSide(value: number) {
  return Math.max(178, Math.min(300, window.innerWidth - 752, Math.round(value)));
}
function beginResize(e: PointerEvent) {
  if (e.button !== 0 || prefs.collapsed || !handle.value) return;
  e.preventDefault();
  resizing.value = true;
  handle.value.setPointerCapture(e.pointerId);
}
function adjustSide(e: PointerEvent) {
  if (!resizing.value || !handle.value?.hasPointerCapture(e.pointerId)) return;
  temporary.value = clampSide(e.clientX);
}
function finishResize() {
  if (!resizing.value) return;
  if (temporary.value) prefs.sideWidth = temporary.value;
  temporary.value = 0;
  resizing.value = false;
}
function arrowSide(e: KeyboardEvent) {
  if (e.key === "Home") {
    e.preventDefault();
    prefs.sideWidth = 0;
    return;
  }
  if (e.key !== "ArrowLeft" && e.key !== "ArrowRight") return;
  e.preventDefault();
  const x = (handle.value?.getBoundingClientRect().left ?? 196) + 4;
  prefs.sideWidth = clampSide(x + (e.key === "ArrowLeft" ? -12 : 12));
}
let themeTimer: ReturnType<typeof setTimeout> | undefined;
watch(
  () => prefs.pigment,
  (value) => {
    document.documentElement.dataset.pigment = value;
  },
  { immediate: true },
);
watch(
  [() => settings.theme, () => prefs.pigment],
  () => {
    changing.value = true;
    clearTimeout(themeTimer);
    themeTimer = setTimeout(() => (changing.value = false), 310);
  },
  { flush: "sync" },
);
const router = useRouter();
/** Floating windows (/float/...) show only their page. */
const bare = computed(() => route.meta.bare === true || location.hash.startsWith("#/float/"));

let isMac = navigator.platform.startsWith("Mac");
try {
  isMac = System.IsMac();
} catch {
  /* running outside Wails */
}

function onKey(e: KeyboardEvent) {
  if (
    bare.value ||
    dialog.value ||
    document.querySelector("dialog[open]") ||
    e.defaultPrevented ||
    e.isComposing ||
    e.repeat
  )
    return;
  if ((e.metaKey || e.ctrlKey) && e.key === "\\" && !paletteOpen.value) {
    e.preventDefault();
    prefs.collapsed = !prefs.collapsed;
    return;
  }
  if ((e.metaKey || e.ctrlKey) && e.key.toLowerCase() === "n") {
    e.preventDefault();
    paletteOpen.value = false;
    dialog.value = "new";
    return;
  }
  if ((e.metaKey || e.ctrlKey) && e.key.toLowerCase() === "k") {
    e.preventDefault();
    paletteOpen.value = !paletteOpen.value;
  }
}
const onFocus = () => {
  if (!bare.value) checkClipboard();
};

let offNavigate = () => {};
let ticker: ReturnType<typeof setInterval> | undefined;
const runningFocus = computed(() => byKind("focus").find((x) => !x.done && x.dueAt > clock.value));
let handlingWorkspaceLink = false;
async function workspaceLink() {
  const q = route.query;
  if ((!q.new && !q.edit) || handlingWorkspaceLink) return;
  const requestedPath = route.fullPath;
  handlingWorkspaceLink = true;
  try {
    await startWorkspace();
    if (route.fullPath !== requestedPath) return;
    const clean = { ...q };
    delete clean.new;
    delete clean.edit;
    const accepted = await closeWorkspaceDialogForNavigation();
    if (route.fullPath !== requestedPath) return;
    if (!accepted) {
      await router.replace({ path: route.path, query: clean });
      return;
    }
    if (typeof q.new === "string" && ["event", "note", "task", "inbox", "habit"].includes(q.new)) editEntry(q.new);
    if (typeof q.edit === "string") {
      const v = item(q.edit);
      if (v && !v.archived) editEntry(v.kind, v);
      else say(lang("记录已归档或不存在", "Item unavailable"));
    }
    await router.replace({ path: route.path, query: clean });
  } finally {
    handlingWorkspaceLink = false;
    if (route.fullPath !== requestedPath && (route.query.new || route.query.edit)) void workspaceLink();
  }
}
watch(
  () => route.fullPath,
  () => {
    if (!bare.value) void workspaceLink();
  },
);

onMounted(() => {
  window.addEventListener("keydown", onKey);
  window.addEventListener("focus", onFocus);
  if (bare.value) return;
  checkClipboard();
  ticker = setInterval(() => (clock.value = Date.now()), 15000);
  void startWorkspace().then(async () => {
    if (route.path === "/" && !route.query.new && sections.flat().includes(prefs.start) && prefs.start !== "home")
      await router.replace(pathFor(prefs.start));
    await workspaceLink();
  });
  // Only the main window follows navigation requests and owns the tray language.
  offNavigate = onNavigate(async (to, input) => {
    if (question.value) return;
    if (!input && to === "/workspace/inbox?new=inbox" && !(await closeWorkspaceDialogForNavigation())) return;
    paletteOpen.value = false;
    if (input) void sendToTool(router, input.toolId, input.text);
    else void router.push(to);
  });
  watch(locale, (l) => setDesktopLocale(l), { immediate: true });
});
onBeforeUnmount(() => {
  window.removeEventListener("keydown", onKey);
  window.removeEventListener("focus", onFocus);
  clearInterval(ticker);
  clearTimeout(themeTimer);
  offNavigate();
});
</script>

<template>
  <RouterView v-if="bare" />
  <div
    v-else
    class="app"
    :style="width ? { '--preferred-side': width + 'px' } : undefined"
    :class="{ collapsed: prefs.collapsed, resizing, 'theme-changing': changing, 'is-mac': isMac }"
  >
    <AppSidebar :is-mac="isMac" @search="paletteOpen = true" />
    <div
      v-if="!prefs.collapsed"
      ref="handle"
      class="resize-handle no-drag"
      role="separator"
      tabindex="0"
      aria-orientation="vertical"
      :aria-valuenow="width || 200"
      aria-valuemin="178"
      aria-valuemax="300"
      :aria-label="lang('调整侧栏宽度', 'Resize sidebar')"
      :title="lang('拖动调整宽度，双击还原', 'Drag to resize, double-click to reset')"
      @pointerdown="beginResize"
      @pointermove="adjustSide"
      @pointerup="finishResize"
      @pointercancel="finishResize"
      @lostpointercapture="finishResize"
      @dblclick="prefs.sideWidth = 0"
      @keydown="arrowSide"
    />
    <main class="main">
      <div v-if="storageError" class="wb-error" role="alert">{{ storageError }}</div>
      <ToolDeck />
      <RouterView v-if="route.name !== 'tool'" />
      <footer v-if="(isInApp() && prefs.metrics) || runningFocus || storageError" class="wb-footer">
        <SystemBar v-if="prefs.metrics && isInApp()" />
        <span class="spacer" />
        <RouterLink v-if="runningFocus" to="/workspace/focus"
          >{{ lang("专注中", "Focus") }} · {{ hm(runningFocus.dueAt) }}</RouterLink
        >
        <RouterLink to="/workspace/sync" class="sync-link"
          ><i :class="{ error: storageError }" />{{
            storageError ? lang("存储异常", "Storage issue") : lang("本地工作台", "Local workspace")
          }}</RouterLink
        >
      </footer>
    </main>
    <WorkspaceDialog />
    <ConfirmationHost />
    <div v-if="toast && !dialog" class="wb-toast" role="status">{{ toast }}</div>
    <CommandPalette v-model="paletteOpen" />
  </div>
</template>

<style scoped>
.app {
  display: grid;
  position: relative;
  --rail: clamp(178px, var(--preferred-side, clamp(185px, 16.7vw, 236px)), max(178px, 100vw - 752px));
  grid-template-columns: var(--rail) minmax(0, 1fr);
  padding: 8px 8px 8px 0;
  height: 100dvh;
  grid-template-rows: minmax(0, 1fr);
  transition: grid-template-columns 0.25s var(--ease);
}
.app.collapsed {
  grid-template-columns: 70px minmax(0, 1fr);
}
.wb-footer {
  display: flex;
  flex: none;
  align-items: center;
  gap: 16px;
  padding: 0 var(--wb-pad);
  border-top: 1px solid var(--line);
  height: 29px;
  background: var(--panel);
  font-size: 11px;
  position: relative;
  z-index: 3;
}
.wb-footer a {
  color: var(--muted);
  text-decoration: none;
  white-space: nowrap;
  display: flex;
  align-items: center;
  gap: 6px;
}
.wb-footer a:hover {
  color: var(--accent);
}
.sync-link i {
  width: 6px;
  height: 6px;
  background: var(--ok);
  border-radius: 50%;
}
.sync-link i.error {
  background: var(--danger);
}
.wb-footer :deep(.pop) {
  left: 0;
  right: auto;
}
@media (max-width: 760px) {
  .app {
    grid-template-columns: 66px minmax(0, 1fr);
  }
}
.main {
  display: flex;
  flex-direction: column;
  min-width: 0;
  min-height: 0;
  border-radius: 15px;
  background: var(--bg);
  overflow: hidden;
  border: 1px solid color-mix(in srgb, var(--muted) 21%, transparent);
  box-shadow:
    0 1px 3px #23160707,
    0 5px 16px #20160503;
}
@media (prefers-reduced-motion: reduce) {
  .app {
    transition: none;
  }
}
@media (max-width: 960px) {
  .wb-footer {
    gap: 8px;
    padding: 0 12px;
  }
}
.resize-handle {
  position: absolute;
  z-index: 10;
  left: calc(var(--rail) - 5px);
  top: 34px;
  bottom: 17px;
  width: 9px;
  touch-action: none;
  cursor: col-resize;
}
.resize-handle:before {
  content: "";
  position: absolute;
  inset: 0 3px 0 4px;
  border-radius: 8px;
  background: var(--brand);
  opacity: 0;
  transition: opacity 0.16s ease 0.14s;
}
.resize-handle:hover:before,
.resizing .resize-handle:before {
  opacity: 0.68;
}
.app.resizing {
  transition: none;
  cursor: col-resize;
}
@media (max-width: 760px) {
  .resize-handle {
    display: none;
  }
}
</style>
