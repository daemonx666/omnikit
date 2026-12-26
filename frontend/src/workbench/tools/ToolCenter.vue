<script setup lang="ts">
import { computed, ref, nextTick, onMounted, onBeforeUnmount, watch } from "vue";
import { useRouter, useRoute } from "vue-router";
import Icon from "../Icon.vue";
import ToolGlyph from "./ToolGlyph.vue";
import { collections, featured } from "../../tools/catalog";
import { saveFile } from "../../tools/toolkit/file";
import { copyText } from "../../tools/toolkit/clipboard";
import { prefs } from "../preferences";
import { allTools, searchIndex } from "../../tools/registry";
import { CATEGORIES } from "../../tools/categories";
import type { ToolManifest } from "../../tools/types";
import { search } from "../../lib/search";
import { settings, toggleFavorite, isFavorite } from "../../stores/settings";
import { sendToTool, textTargets as handoff } from "../../stores/handoff";
import { useI18n, type MessageKey } from "../../i18n/i18n";
import { records, entry, persist, capture, say } from "../store";
import { pinnedTools, togglePinned } from "./pins";
import { parsePlugin, transform, type Plugin } from "./plugins";

const { locale, t: tr } = useI18n();
const t = (a: string, b: string) => (locale.value === "en" ? b : a);
const router = useRouter(),
  route = useRoute();
const stateKey = "omnikit.tool-library.session.v2";
interface LibraryState {
  query?: string;
  category?: string;
  scope?: string;
  collapsed?: string[];
  top?: number;
  selected?: string;
}
function readState(): LibraryState {
  try {
    const state = JSON.parse(sessionStorage.getItem(stateKey) ?? "{}");
    return state && typeof state === "object" && !Array.isArray(state) ? state : {};
  } catch {
    return {};
  }
}
const saved = readState();
const root = ref<HTMLElement>(),
  finder = ref<HTMLInputElement>(),
  menu = ref<HTMLElement>();
const importDialog = ref<HTMLDialogElement>(),
  runnerDialog = ref<HTMLDialogElement>();
const query = ref(typeof saved.query === "string" ? saved.query.slice(0, 160) : "");
const category = ref(CATEGORIES.some((c) => c.id === saved.category) ? saved.category! : "all");
const groupIds = ["all", "favorites", "recent", "pinned", "compare", "ops", "tables", "documents", "plugins"];
const scope = ref(groupIds.includes(saved.scope ?? "") ? saved.scope! : "all");
const collapsed = ref(
  new Set(Array.isArray(saved.collapsed) ? saved.collapsed.filter((id) => typeof id === "string") : ["system-settings"]),
);
const systemSettings = new Set(["utilities.command-palette", "utilities.smart-clipboard"]);
const selected = ref(typeof saved.selected === "string" ? saved.selected : "");
const showImport = ref(false),
  importing = ref(false),
  issue = ref("");
const raw = ref('{\n  "version": 1,\n  "name": "Trim text",\n  "steps": [{ "op": "trim" }]\n}');
const active = ref<Plugin | null>(null),
  pluginInput = ref(""),
  result = ref(""),
  target = ref("dev.json-format");
const menuTool = ref<ToolManifest | null>(null),
  menuPosition = ref({ left: "0px", top: "0px" });
let menuAnchor: HTMLElement | null = null,
  scroller: HTMLElement | null = null;
let saveTimer: ReturnType<typeof setTimeout> | undefined,
  restoreFrame = 0;
const groups = computed(() => [
  ["all", t("全部", "All tools")],
  ["favorites", t("收藏", "Favorites")],
  ["recent", t("最近", "Recent")],
  ["pinned", t("已固定", "Pinned")],
  ["compare", t("对比", "Compare")],
  ["ops", t("开发运维", "DevOps")],
  ["tables", t("数据", "Data")],
  ["documents", t("办公", "Office")],
  ["plugins", t("插件", "Plugins")],
]);
const pluginRecords = computed(() => records.value.filter((r) => r.kind === "plugin" && !r.archived));
const plugins = computed(() => {
  const text = query.value.trim().toLocaleLowerCase();
  return pluginRecords.value.filter((r) => !text || r.title.toLocaleLowerCase().includes(text));
});
const launchOrder = [
  ...new Set([...featured, ...collections.compare, ...collections.ops, ...collections.tables, ...collections.documents]),
];
const rank = new Map(launchOrder.map((id, i) => [id, i]));
const categoryOrder = [
  "dev",
  "data",
  "text",
  "file",
  "office",
  "pdf",
  "image",
  "converters",
  "utilities",
  "design",
  "security",
  "audio",
  "video",
  "ai",
];
const favoriteSet = computed(() => new Set(settings.favorites ?? []));
const pinnedSet = computed(() => new Set(pinnedTools.value));
const list = computed(() => {
  if (scope.value === "plugins") return [];
  const orders: Record<string, readonly string[] | undefined> = {
    ...collections,
    favorites: settings.favorites ?? [],
    recent: settings.recent ?? [],
    pinned: pinnedTools.value,
  };
  const ids = orders[scope.value],
    allowed = ids ? new Set(ids) : null;
  const text = query.value.trim();
  const found = text ? search(searchIndex.value, text, { limit: 1000, recent: settings.recent ?? [] }) : allTools.value;
  const tools = found.filter(
    (tool) => (category.value === "all" || tool.category === category.value) && (!allowed || allowed.has(tool.id)),
  );
  if (text) return tools;
  if (ids) {
    const positions = new Map(ids.map((id, i) => [id, i]));
    return tools.sort((a, b) => positions.get(a.id)! - positions.get(b.id)!);
  }
  return tools.sort((a, b) => (rank.get(a.id) ?? launchOrder.length) - (rank.get(b.id) ?? launchOrder.length));
});
const isGrouped = computed(() => !query.value.trim() && scope.value === "all" && category.value === "all");
const sections = computed(() => {
  if (!isGrouped.value) return [{ id: "results", label: "", tools: list.value }];
  const byCategory = new Map<string, ToolManifest[]>();
  for (const tool of list.value) {
    const group = systemSettings.has(tool.id) ? "system-settings" : tool.category;
    const tools = byCategory.get(group);
    if (tools) tools.push(tool);
    else byCategory.set(group, [tool]);
  }
  return [...categoryOrder, "system-settings"]
    .filter((id) => byCategory.has(id))
    .map((id) => ({
      id,
      label: id === "system-settings" ? t("系统设置", "System settings") : tr(`category.${id}` as MessageKey),
      tools: byCategory.get(id)!,
    }));
});
const visibleTools = computed(() =>
  sections.value.flatMap((section) => (isGrouped.value && collapsed.value.has(section.id) ? [] : section.tools)),
);
const selectedTool = computed(() => visibleTools.value.find((tool) => tool.id === selected.value));
const pluginVisible = computed(() => (scope.value === "all" && category.value === "all") || scope.value === "plugins");
const heading = computed(() =>
  query.value.trim() ? t("搜索结果", "Search results") : groups.value.find(([id]) => id === scope.value)?.[1],
);
const preview = computed(() => {
  try {
    return parsePlugin(raw.value);
  } catch {
    return null;
  }
});
const emptyHint = computed(() => {
  if (query.value || category.value !== "all")
    return t("试试其他关键词，或清除当前筛选。", "Try another keyword or clear the current filters.");
  if (scope.value === "favorites") return t("从工具的操作菜单中添加收藏。", "Add favorites from a tool’s action menu.");
  if (scope.value === "pinned")
    return t("从工具的操作菜单中固定到侧栏。", "Pin tools to the sidebar from their action menu.");
  if (scope.value === "recent") return t("打开过的工具会出现在这里。", "Tools you open will appear here.");
  return t("切换分组查看其他工具。", "Choose another collection to browse tools.");
});
function saveState() {
  clearTimeout(saveTimer);
  try {
    sessionStorage.setItem(
      stateKey,
      JSON.stringify({
        query: query.value,
        category: category.value,
        scope: scope.value,
        collapsed: [...collapsed.value],
        selected: selected.value,
        top: scroller?.scrollTop ?? 0,
      }),
    );
  } catch {
    /* Session storage may be unavailable; browsing remains usable. */
  }
}
function scheduleSave() {
  clearTimeout(saveTimer);
  saveTimer = setTimeout(saveState, 180);
}
function closeMenu(restoreFocus = true) {
  menuTool.value = null;
  if (restoreFocus) {
    if (menuAnchor?.isConnected) menuAnchor.focus();
    else finder.value?.focus();
  }
  menuAnchor = null;
}
function onScroll() {
  closeMenu(false);
  scheduleSave();
}
function onOutside(event: PointerEvent) {
  if (menuTool.value && !menu.value?.contains(event.target as Node) && !menuAnchor?.contains(event.target as Node))
    closeMenu(false);
}
watch(
  () => route.query.group,
  (group, previous) => {
    if (route.params.section !== "tools") return;
    if (typeof group === "string") {
      const next = groupIds.includes(group) ? group : "all";
      if (next !== scope.value) {
        query.value = "";
        category.value = "all";
      }
      scope.value = next;
    } else if (previous !== undefined) scope.value = "all";
  },
  { immediate: true },
);
watch([query, category, scope], () => {
  selected.value = "";
  closeMenu(false);
  scheduleSave();
  if (scroller) scroller.scrollTop = 0;
});
watch(collapsed, scheduleSave);
watch(visibleTools, (tools) => {
  if (selected.value && !tools.some((tool) => tool.id === selected.value)) selected.value = "";
});
watch(pluginInput, () => {
  result.value = "";
});
watch(showImport, async (value) => {
  await nextTick();
  if (value) importDialog.value?.showModal();
  else importDialog.value?.close();
});
watch(active, async (value) => {
  await nextTick();
  if (value) runnerDialog.value?.showModal();
  else runnerDialog.value?.close();
});
function changeGroup(id: string) {
  scope.value = id;
  category.value = "all";
  const next = { ...route.query };
  if (id === "all") delete next.group;
  else next.group = id;
  void router.replace({ path: route.path, query: next });
}
function reset() {
  query.value = "";
  category.value = "all";
  changeGroup("all");
  void nextTick(() => finder.value?.focus());
}
function toggleSection(id: string) {
  const next = new Set(collapsed.value);
  if (next.has(id)) next.delete(id);
  else next.add(id);
  collapsed.value = next;
}
function toolButtons() {
  return Array.from(root.value?.querySelectorAll<HTMLButtonElement>(".tool-open") ?? []);
}
function navigate(event: KeyboardEvent, fromSearch = false) {
  if (event.isComposing || event.metaKey || event.ctrlKey || event.altKey) return;
  if (event.key === "Enter" && fromSearch) {
    if (!visibleTools.value.length) return;
    event.preventDefault();
    open(selectedTool.value?.id ?? visibleTools.value[0].id);
    return;
  }
  if (!["ArrowDown", "ArrowUp", "ArrowLeft", "ArrowRight", "Home", "End"].includes(event.key)) return;
  if (fromSearch && ["ArrowLeft", "ArrowRight", "Home", "End"].includes(event.key)) return;
  const buttons = toolButtons();
  if (!buttons.length) return;
  event.preventDefault();
  let index = buttons.findIndex((button) => button.dataset.toolId === selected.value);
  if (event.key === "Home") index = 0;
  else if (event.key === "End") index = buttons.length - 1;
  else if (index < 0) index = event.key === "ArrowUp" ? buttons.length - 1 : 0;
  else if (event.key === "ArrowLeft" || event.key === "ArrowRight" || prefs.toolView === "list")
    index = (index + (event.key === "ArrowLeft" || event.key === "ArrowUp" ? -1 : 1) + buttons.length) % buttons.length;
  else {
    const current = buttons[index].getBoundingClientRect();
    const down = event.key === "ArrowDown",
      center = current.left + current.width / 2;
    let best = -1,
      bestDistance = Infinity;
    buttons.forEach((button, i) => {
      const rect = button.getBoundingClientRect(),
        delta = rect.top - current.top;
      if (down ? delta < 4 : delta > -4) return;
      const distance = Math.abs(delta) * 1000 + Math.abs(rect.left + rect.width / 2 - center);
      if (distance < bestDistance) {
        best = i;
        bestDistance = distance;
      }
    });
    index = best < 0 ? (down ? 0 : buttons.length - 1) : best;
  }
  selected.value = buttons[index].dataset.toolId ?? "";
  if (!fromSearch) buttons[index].focus({ preventScroll: true });
  buttons[index].scrollIntoView({ block: "nearest", inline: "nearest", behavior: "auto" });
  scheduleSave();
}
function shortcut(event: KeyboardEvent) {
  if (
    event.isComposing ||
    event.defaultPrevented ||
    event.ctrlKey ||
    event.metaKey ||
    event.altKey ||
    showImport.value ||
    active.value ||
    menuTool.value ||
    (event.target as HTMLElement)?.closest("input, textarea, select, [contenteditable], dialog")
  )
    return;
  if (event.key === "/") {
    event.preventDefault();
    finder.value?.focus();
    finder.value?.select();
  } else if (event.key === "Escape" && query.value) {
    event.preventDefault();
    query.value = "";
    finder.value?.focus();
  } else if (event.key.length === 1 && event.key !== " ") {
    event.preventDefault();
    query.value += event.key;
    finder.value?.focus();
  }
}
function open(id: string) {
  saveState();
  closeMenu(false);
  void router.push("/tool/" + encodeURIComponent(id));
}
function showMenu(tool: ToolManifest, event: Event) {
  event.preventDefault();
  event.stopPropagation();
  const source = event.currentTarget as HTMLElement;
  const anchor = source.matches("button") ? source : (source.querySelector<HTMLElement>(".tool-open") ?? source);
  if (menuTool.value?.id === tool.id) {
    closeMenu();
    return;
  }
  menuAnchor = anchor;
  menuTool.value = tool;
  selected.value = tool.id;
  const rect = anchor.getBoundingClientRect(),
    width = Math.min(300, window.innerWidth - 24),
    height = 295;
  menuPosition.value = {
    left: `${Math.max(12, Math.min(rect.right - width, window.innerWidth - width - 12))}px`,
    top: `${Math.max(12, Math.min(rect.bottom + 7, window.innerHeight - height - 12))}px`,
  };
  void nextTick(() => menu.value?.querySelector<HTMLButtonElement>("[role^=menuitem]")?.focus());
}
function menuKey(event: KeyboardEvent) {
  if (event.key === "Escape") {
    event.preventDefault();
    event.stopPropagation();
    closeMenu();
    return;
  }
  if (!["ArrowDown", "ArrowUp", "Home", "End"].includes(event.key)) return;
  event.preventDefault();
  const buttons = Array.from(menu.value?.querySelectorAll<HTMLButtonElement>("[role^=menuitem]") ?? []);
  const current = buttons.indexOf(document.activeElement as HTMLButtonElement);
  const index =
    event.key === "Home"
      ? 0
      : event.key === "End"
        ? buttons.length - 1
        : (current + (event.key === "ArrowUp" ? -1 : 1) + buttons.length) % buttons.length;
  buttons[index]?.focus();
}
function menuBlur(event: FocusEvent) {
  if (event.relatedTarget && !menu.value?.contains(event.relatedTarget as Node)) closeMenu(false);
}
function favorite(id: string) {
  toggleFavorite(id);
  say(isFavorite(id) ? t("已添加收藏", "Added to favorites") : t("已取消收藏", "Removed from favorites"));
}
function pin(id: string) {
  try {
    togglePinned(id);
    say(pinnedTools.value.includes(id) ? t("已固定到侧栏", "Pinned to sidebar") : t("已取消固定", "Unpinned"));
  } catch (e) {
    issue.value = String(e);
  }
}
function beginImport() {
  issue.value = "";
  showImport.value = true;
  closeMenu(false);
}
async function importPlugin() {
  if (importing.value) return;
  issue.value = "";
  importing.value = true;
  try {
    const plugin = parsePlugin(raw.value);
    await persist(entry("plugin", plugin.name, { body: JSON.stringify(plugin, null, 2) }));
    showImport.value = false;
    say(t("插件已导入", "Plugin imported"));
  } catch (e) {
    issue.value = String(e);
  } finally {
    importing.value = false;
  }
}
function usePlugin(body: unknown) {
  try {
    active.value = parsePlugin(String(body ?? ""));
    pluginInput.value = "";
    result.value = "";
    issue.value = "";
  } catch (e) {
    issue.value = String(e);
  }
}
function execute() {
  try {
    if (active.value) result.value = transform(active.value, pluginInput.value);
    issue.value = "";
  } catch (e) {
    result.value = "";
    issue.value = String(e);
  }
}
async function exportPlugin(body: unknown) {
  try {
    const plugin = parsePlugin(String(body ?? ""));
    if (await saveFile("omnikit-plugin.json", JSON.stringify(plugin, null, 2))) say(t("已导出", "Exported"));
  } catch (e) {
    issue.value = String(e);
  }
}
async function readFile(event: Event) {
  const input = event.target as HTMLInputElement,
    file = input.files?.[0];
  if (!file) return;
  issue.value = "";
  try {
    if (file.size > 100000) throw new Error(t("插件文件不能超过 100 KB", "Plugin files must be smaller than 100 KB"));
    raw.value = await file.text();
  } catch (e) {
    issue.value = String(e);
  } finally {
    input.value = "";
  }
}
async function saveNote() {
  if (!active.value || !result.value) return;
  try {
    await capture("note", active.value.name, result.value);
    say(t("已存为笔记", "Saved as note"));
  } catch (e) {
    issue.value = String(e);
  }
}
async function copyResult() {
  try {
    await copyText(result.value);
    say(t("已复制", "Copied"));
  } catch (e) {
    issue.value = String(e);
  }
}
function send() {
  if (!result.value) return;
  saveState();
  closeMenu(false);
  void sendToTool(router, target.value, result.value);
  active.value = null;
}
onMounted(async () => {
  scroller = root.value?.closest<HTMLElement>(".wb-body") ?? null;
  window.addEventListener("keydown", shortcut);
  document.addEventListener("pointerdown", onOutside);
  scroller?.addEventListener("scroll", onScroll, { passive: true });
  await nextTick();
  restoreFrame = requestAnimationFrame(() => {
    if (
      scroller &&
      scope.value === (saved.scope ?? "all") &&
      category.value === (saved.category ?? "all") &&
      query.value === (saved.query ?? "") &&
      typeof saved.top === "number" &&
      Number.isFinite(saved.top)
    )
      scroller.scrollTop = Math.max(0, saved.top);
  });
});
onBeforeUnmount(() => {
  cancelAnimationFrame(restoreFrame);
  saveState();
  window.removeEventListener("keydown", shortcut);
  document.removeEventListener("pointerdown", onOutside);
  scroller?.removeEventListener("scroll", onScroll);
  importDialog.value?.close();
  runnerDialog.value?.close();
});
</script>

<template>
  <div ref="root" class="tool-library">
    <div class="library-toolbar">
      <div class="search-row">
        <div class="finder">
          <Icon name="search" :size="17" />
          <input
            ref="finder"
            v-model="query"
            type="search"
            maxlength="160"
            spellcheck="false"
            autocomplete="off"
            :aria-label="t('搜索工具', 'Search tools')"
            :placeholder="t('搜索名称、拼音或用途', 'Search names, pinyin or tasks')"
            aria-controls="tc-results"
            aria-describedby="tc-keyboard-hint"
            @keydown="navigate($event, true)"
            @keydown.esc.stop.prevent="query = ''"
          />
          <button
            v-if="query"
            class="clear-search"
            :aria-label="t('清除搜索', 'Clear search')"
            @click="
              query = '';
              finder?.focus();
            "
          >
            <Icon name="x" :size="14" /></button
          ><kbd v-else>/</kbd>
        </div>
        <div class="library-actions">
          <RouterLink class="quiet-action" to="/library"
            ><Icon name="folder" :size="15" /><span>{{ t("分类目录", "Categories") }}</span></RouterLink
          ><button class="quiet-action" @click="beginImport">
            <Icon name="plus" :size="15" /><span>{{ t("导入插件", "Import plugin") }}</span>
          </button>
        </div>
      </div>
      <nav class="collections" :aria-label="t('工具分组', 'Tool collections')">
        <button v-for="[id, label] in groups" :key="id" :aria-pressed="scope === id" @click="changeGroup(id)">
          {{ label
          }}<span v-if="id === 'plugins' && pluginRecords.length" class="collection-count">{{ pluginRecords.length }}</span>
        </button>
      </nav>
      <div class="results-bar">
        <div class="result-summary" aria-live="polite">
          <span>{{ heading }}</span><span class="result-count">{{ list.length + (pluginVisible ? plugins.length : 0) }}</span
          ><button
            v-if="query || category !== 'all'"
            class="reset-filter"
            @click="
              query = '';
              category = 'all';
            "
          >
            {{ t("清除筛选", "Clear filters") }}
          </button>
        </div>
        <div v-if="scope !== 'plugins'" class="view-controls">
          <button v-if="isGrouped && collapsed.size" class="expand-all" @click="collapsed = new Set()">
            {{ t("展开全部", "Expand all") }}</button><select
            v-model="category"
            :aria-label="t('筛选分类', 'Filter categories')"
          >
            <option value="all">{{ t("全部分类", "All categories") }}</option>
            <option v-for="item in CATEGORIES" :key="item.id" :value="item.id">
              {{ tr(`category.${item.id}` as MessageKey) }}
            </option>
          </select>
          <div class="view-switch" role="group" :aria-label="t('显示方式', 'View')">
            <button
              v-for="view in ['grid', 'list'] as const"
              :key="view"
              :aria-pressed="prefs.toolView === view"
              :aria-label="view === 'grid' ? t('图标视图', 'Icon view') : t('列表视图', 'List view')"
              :title="view === 'grid' ? t('图标视图', 'Icon view') : t('列表视图', 'List view')"
              @click="prefs.toolView = view"
            >
              <Icon :name="view === 'grid' ? 'grid-2x2' : 'list'" :size="15" />
            </button>
          </div>
        </div>
      </div>
    </div>
    <p v-if="issue && !showImport && !active" class="error library-error" role="alert">
      {{ issue }}<button :aria-label="t('关闭', 'Dismiss')" @click="issue = ''"><Icon name="x" :size="14" /></button>
    </p>
    <div id="tc-results" class="library-results" :class="{ 'list-view': prefs.toolView === 'list' }">
      <section v-if="pluginVisible && plugins.length" class="plugin-section">
        <div class="section-label">
          <h2>{{ t("本地插件", "Local plugins") }}</h2>
          <span>{{ plugins.length }}</span><i />
        </div>
        <div class="plugin-list">
          <article v-for="plugin in plugins" :key="plugin.id" class="plugin-entry">
            <button class="plugin-open" @click="usePlugin(plugin.body)">
              <span class="pipeline-glyph"><Icon name="workflow" :size="22" /></span
              ><span
                ><strong>{{ plugin.title }}</strong
                ><small>{{ t("文本管线", "Text pipeline") }}</small></span
              ></button
            ><button
              class="plugin-export"
              :title="t('导出插件', 'Export plugin')"
              :aria-label="t('导出插件', 'Export plugin') + ': ' + plugin.title"
              @click="exportPlugin(plugin.body)"
            >
              <Icon name="download" :size="15" />
            </button>
          </article>
        </div>
      </section>
      <div v-if="scope === 'plugins' && !plugins.length" class="library-empty">
        <Icon name="workflow" :size="28" />
        <h2>{{ query ? t("没有匹配的插件", "No matching plugins") : t("还没有本地插件", "No local plugins yet") }}</h2>
        <p>
          {{
            query
              ? t("试试其他关键词。", "Try another keyword.")
              : t("将常用文本处理步骤保存为可重复使用的管线。", "Reuse your everyday text processing steps as a pipeline.")
          }}
        </p>
        <button class="primary" @click="beginImport">
          <Icon name="plus" :size="15" />{{ t("导入插件", "Import plugin") }}
        </button>
      </div>
      <div v-else-if="scope !== 'plugins' && !list.length && !(pluginVisible && plugins.length)" class="library-empty">
        <Icon
          :name="scope === 'favorites' ? 'star' : scope === 'pinned' ? 'pin' : scope === 'recent' ? 'history' : 'search'"
          :size="28"
        />
        <h2>
          {{
            query || category !== "all"
              ? t("没有匹配的工具", "No matching tools")
              : t("这个分组还没有工具", "No tools in this collection yet")
          }}
        </h2>
        <p>{{ emptyHint }}</p>
        <button class="outline-action" @click="reset">
          {{ t("查看全部工具", "Browse all tools") }}<Icon name="arrow-right" :size="14" />
        </button>
      </div>
      <section
        v-for="section in sections"
        v-show="section.tools.length"
        :key="section.id"
        class="tool-section"
        :aria-label="section.label || heading"
      >
        <button
          v-if="isGrouped"
          class="section-toggle section-label"
          :aria-expanded="!collapsed.has(section.id)"
          :aria-controls="'tc-section-' + section.id"
          @click="toggleSection(section.id)"
        >
          <Icon name="chevron-right" :size="12" :class="{ unfolded: !collapsed.has(section.id) }" /><span
            class="section-name"
            >{{ section.label }}</span
          ><span>{{ section.tools.length }}</span
          ><i />
        </button>
        <div
          v-if="!isGrouped || !collapsed.has(section.id)"
          :id="'tc-section-' + section.id"
          class="tool-grid"
          @keydown="($event.target as HTMLElement).closest('.tool-open') && navigate($event)"
        >
          <article
            v-for="tool in section.tools"
            :key="tool.id"
            class="tool-item"
            :class="{ chosen: selected === tool.id, 'menu-open': menuTool?.id === tool.id }"
            @contextmenu="showMenu(tool, $event)"
            @keydown.shift.f10="showMenu(tool, $event)"
          >
            <button
              :id="'tc-tool-' + tool.id"
              class="tool-open"
              :data-tool-id="tool.id"
              :tabindex="selected ? (selected === tool.id ? 0 : -1) : visibleTools[0]?.id === tool.id ? 0 : -1"
              :title="tool.description?.[locale] || tool.name[locale]"
              @focus="selected = tool.id"
              @click="open(tool.id)"
            >
              <span class="glyph-wrap"
                ><ToolGlyph
                  :id="tool.id"
                  :size="prefs.toolView === 'list' ? 32 : 48"
                  :solid="prefs.toolView !== 'list'" /><span
                  v-if="favoriteSet.has(tool.id)"
                  class="favorite-mark"
                  :title="t('已收藏', 'Favorite')"
                  ><Icon name="star" :size="9" /></span></span
              ><span class="tool-caption"
                ><strong>{{ tool.name[locale] }}</strong
                ><small>{{ tool.description?.[locale] || tool.name[locale === "en" ? "zh-CN" : "en"] }}</small></span
              ><span v-if="pinnedSet.has(tool.id)" class="pin-mark" :title="t('已固定到侧栏', 'Pinned to sidebar')"
                ><Icon name="pin" :size="10"
              /></span></button
            ><kbd v-if="prefs.toolView === 'list' && settings.shortcuts?.['tool:' + tool.id]" class="tool-shortcut">{{
              settings.shortcuts["tool:" + tool.id]
            }}</kbd
            ><button
              class="tool-more"
              :tabindex="selected === tool.id ? 0 : -1"
              :aria-label="t('工具操作', 'Tool actions') + ': ' + tool.name[locale]"
              :title="t('工具操作', 'Tool actions')"
              aria-haspopup="menu"
              :aria-expanded="menuTool?.id === tool.id"
              :aria-controls="menuTool?.id === tool.id ? 'tc-tool-menu' : undefined"
              @click="showMenu(tool, $event)"
              @keydown.down.stop.prevent="showMenu(tool, $event)"
            >
              <Icon name="ellipsis" :size="15" />
            </button>
          </article>
        </div>
      </section>
    </div>
    <footer v-if="list.length || plugins.length" class="library-footer">
      <span id="tc-keyboard-hint"
        ><kbd>/</kbd>{{ t("搜索", "Search") }}<span class="hint-separator">·</span><kbd>↑ ↓</kbd>{{ t("选择", "Select")
        }}<span class="hint-separator">·</span><kbd>↵</kbd>{{ t("打开", "Open") }}</span
      ><span>{{ t("筛选与浏览位置会自动保留", "Your filters and position are remembered") }}</span>
    </footer>
    <span class="sr-only" role="status" aria-live="polite">{{
      selectedTool ? selectedTool.name[locale] + " · " + (selectedTool.description?.[locale] ?? "") : ""
    }}</span>
    <div
      v-if="menuTool"
      id="tc-tool-menu"
      ref="menu"
      class="tool-popover"
      role="menu"
      :aria-label="menuTool.name[locale]"
      :style="menuPosition"
      @keydown="menuKey"
      @focusout="menuBlur"
    >
      <div class="popover-info">
        <ToolGlyph :id="menuTool.id" :size="40" />
        <div>
          <strong>{{ menuTool.name[locale] }}</strong><small>{{ tr(`category.${menuTool.category}` as MessageKey) }}</small>
        </div>
      </div>
      <p class="popover-description">
        {{ menuTool.description?.[locale] || menuTool.name[locale === "en" ? "zh-CN" : "en"] }}
      </p>
      <div class="menu-items">
        <button role="menuitem" @click="open(menuTool.id)">
          <Icon name="arrow-up-right" :size="16" /><span>{{ t("打开工具", "Open tool") }}</span
          ><kbd>{{ settings.shortcuts?.["tool:" + menuTool.id] || "↵" }}</kbd></button
        ><button role="menuitemcheckbox" :aria-checked="favoriteSet.has(menuTool.id)" @click="favorite(menuTool.id)">
          <Icon name="star" :size="16" /><span>{{
            favoriteSet.has(menuTool.id) ? t("取消收藏", "Remove favorite") : t("添加收藏", "Add to favorites")
          }}</span
          ><Icon v-if="favoriteSet.has(menuTool.id)" name="check" :size="14" /></button
        ><button role="menuitemcheckbox" :aria-checked="pinnedSet.has(menuTool.id)" @click="pin(menuTool.id)">
          <Icon name="pin" :size="16" /><span>{{
            pinnedSet.has(menuTool.id) ? t("从侧栏取消固定", "Unpin from sidebar") : t("固定到侧栏", "Pin to sidebar")
          }}</span
          ><Icon v-if="pinnedSet.has(menuTool.id)" name="check" :size="14" />
        </button>
      </div>
    </div>
    <dialog
      ref="importDialog"
      class="library-dialog import-dialog"
      aria-labelledby="tc-import-title"
      @close="showImport = false"
      @cancel="showImport = false"
    >
      <header class="dialog-heading">
        <div>
          <h2 id="tc-import-title">{{ t("导入文本管线", "Import text pipeline") }}</h2>
          <p>{{ t("从 JSON 配置创建本地插件", "Create a local plugin from a JSON configuration") }}</p>
        </div>
        <button class="dialog-close" :aria-label="t('关闭', 'Close')" @click="showImport = false">
          <Icon name="x" :size="18" />
        </button>
      </header>
      <div class="dialog-body">
        <div class="editor-label">
          <label for="tc-plugin-config">JSON</label
          ><label class="choose-file"
            >{{ t("选择文件", "Choose file") }}<input type="file" accept="application/json,.json" @change="readFile"
          /></label>
        </div>
        <textarea id="tc-plugin-config" v-model="raw" class="config-input" maxlength="100000" spellcheck="false" />
        <div v-if="preview" class="pipeline-preview">
          <Icon name="workflow" :size="17" /><strong>{{ preview.name }}</strong
          ><span>{{ preview.steps.map((step) => step.op).join(" → ") }}</span>
        </div>
        <p v-else class="error">{{ t("配置无效或包含不支持的操作", "Invalid configuration or unsupported operation") }}</p>
        <p class="plugin-help">
          {{
            t(
              "支持 trim、uppercase、lowercase、replace、prefix、suffix。仅在本地处理文本，不执行脚本或联网。",
              "Supports trim, uppercase, lowercase, replace, prefix and suffix. Processes text locally, without scripts or network access.",
            )
          }}
        </p>
        <p v-if="issue" class="error" role="alert">{{ issue }}</p>
      </div>
      <footer class="dialog-footer">
        <button class="outline-action" @click="showImport = false">{{ t("取消", "Cancel") }}</button><button
          class="primary"
          :disabled="!preview || importing"
          @click="importPlugin"
        >
          {{ importing ? t("导入中…", "Importing…") : t("导入插件", "Import plugin") }}
        </button>
      </footer>
    </dialog>
    <dialog
      ref="runnerDialog"
      class="library-dialog runner-dialog"
      aria-labelledby="tc-runner-title"
      @close="active = null"
      @cancel="active = null"
    >
      <template v-if="active"
        ><header class="dialog-heading">
          <div>
            <h2 id="tc-runner-title">{{ active.name }}</h2>
            <p>{{ active.steps.map((step) => step.op).join(" → ") }}</p>
          </div>
          <button class="dialog-close" :aria-label="t('关闭', 'Close')" @click="active = null">
            <Icon name="x" :size="18" />
          </button>
        </header>
        <div class="dialog-body">
          <div class="pipeline-panes">
            <label
              >{{ t("输入", "Input")
              }}<textarea
                v-model="pluginInput"
                maxlength="1000000"
                spellcheck="false"
                :placeholder="t('粘贴需要处理的文本', 'Paste text to process')"
              /></label
            ><label
              >{{ t("结果", "Result")
              }}<textarea
                :value="result"
                readonly
                :placeholder="t('执行后显示结果', 'Run the pipeline to see the result')"
              />
            </label>
          </div>
          <p v-if="issue" class="error" role="alert">{{ issue }}</p>
          <div class="pipeline-output">
            <button class="outline-action" :disabled="!result" @click="copyResult">
              <Icon name="clipboard-copy" :size="14" />{{ t("复制", "Copy") }}</button
            ><button class="outline-action" :disabled="!result" @click="saveNote">
              <Icon name="notebook-pen" :size="14" />{{ t("存为笔记", "Save note") }}
            </button>
            <div class="send-controls">
              <select v-model="target" :aria-label="t('发送到工具', 'Target tool')">
                <option v-for="id in handoff" :key="id" :value="id">
                  {{ allTools.find((tool) => tool.id === id)?.name[locale] ?? id }}
                </option></select
              ><button class="outline-action" :disabled="!result" @click="send">
                <Icon name="arrow-up-right" :size="14" />{{ t("发送", "Send") }}
              </button>
            </div>
          </div>
        </div>
        <footer class="dialog-footer">
          <button class="outline-action" @click="active = null">{{ t("关闭", "Close") }}</button><button
            class="primary"
            @click="execute"
          >
            <Icon name="play" :size="14" />{{ t("执行管线", "Run pipeline") }}
          </button>
        </footer></template
      >
    </dialog>
  </div>
</template>

<style scoped>
.tool-library {
  width: 100%;
  max-width: 1320px;
  margin: 0 auto;
  padding-bottom: 16px;
  font-size: 13px;
  color: var(--text);
}
.tool-library button,
.tool-library input,
.tool-library select,
.tool-library textarea {
  font: inherit;
  color: inherit;
}
.tool-library button {
  cursor: pointer;
}
.tool-library button:disabled {
  cursor: default;
  opacity: 0.45;
}
.tool-library button:focus-visible,
.tool-library select:focus-visible,
.tool-library input:focus-visible,
.tool-library textarea:focus-visible {
  outline: 2px solid var(--accent);
  outline-offset: 3px;
}
.library-toolbar {
  position: sticky;
  top: -1px;
  z-index: 5;
  padding: 0 0 12px;
  background: var(--wb-bg, var(--bg));
}
.search-row {
  display: flex;
  align-items: center;
  gap: 24px;
  padding: 0 0 17px;
}
.finder {
  display: flex;
  align-items: center;
  gap: 9px;
  flex: 1;
  min-width: 100px;
  max-width: 660px;
  background: var(--panel);
  border: 1px solid var(--line);
  border-radius: 9px;
  padding: 0 11px;
  color: var(--muted);
  transition: border-color 0.12s;
}
.finder:focus-within {
  border-color: color-mix(in srgb, var(--accent) 65%, var(--line));
  box-shadow: 0 0 0 2px var(--accent-soft);
}
.finder input[type="search"] {
  width: 0;
  min-width: 0;
  flex: 1;
  padding: 9px 0;
  border: 0;
  outline: 0;
  background: transparent;
  font-size: 12px;
  box-shadow: none;
}
.finder input::-webkit-search-cancel-button {
  display: none;
}
.finder input::placeholder {
  color: var(--muted);
}
.clear-search {
  display: grid;
  place-items: center;
  background: none;
  border: 0;
  padding: 3px;
  color: var(--muted);
}
kbd {
  font: 10px var(--mono);
  white-space: nowrap;
  border: 1px solid var(--line);
  border-radius: 4px;
  padding: 1px 4px;
  background: transparent;
  color: var(--muted);
}
.library-actions {
  display: flex;
  align-items: center;
  gap: 19px;
  margin-left: auto;
  flex-shrink: 0;
}
.quiet-action {
  display: flex;
  align-items: center;
  gap: 6px;
  font-size: 12px;
  color: var(--muted);
  border: 0;
  background: none;
  padding: 6px 0;
  text-decoration: none;
  white-space: nowrap;
}
.quiet-action:hover {
  color: var(--accent);
}
.collections {
  display: flex;
  align-items: center;
  gap: 24px;
  overflow-x: auto;
  border-bottom: 1px solid var(--line);
  scrollbar-width: none;
}
.collections::-webkit-scrollbar {
  display: none;
}
.collections > button {
  display: flex;
  align-items: center;
  gap: 5px;
  position: relative;
  flex-shrink: 0;
  white-space: nowrap;
  padding: 0 0 11px;
  border: 0;
  border-radius: 0;
  background: none;
  font-size: 12px;
  color: var(--muted);
}
.collections > button[aria-pressed="true"] {
  color: var(--text);
  font-weight: 600;
}
.collections > button[aria-pressed="true"]:after {
  content: "";
  position: absolute;
  height: 2px;
  left: 0;
  right: 0;
  bottom: 0;
  border-radius: 2px;
  background: var(--accent);
}
.collections > button:hover {
  color: var(--text);
}
.collections > button:focus-visible {
  outline-offset: -2px;
}
.collection-count {
  font-size: 9px;
  color: var(--muted);
  font-weight: 400;
}
.results-bar {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  padding-top: 13px;
  min-height: 41px;
}
.result-summary {
  display: flex;
  align-items: center;
  gap: 8px;
  font-size: 11px;
  color: var(--muted);
}
.result-count {
  font: 10px var(--mono);
  color: var(--muted);
}
.reset-filter,
.expand-all {
  border: 0;
  background: none;
  font-size: 10px !important;
  color: var(--accent) !important;
  padding: 3px 0;
}
.reset-filter {
  margin-left: 5px;
}
.view-controls {
  display: flex;
  align-items: center;
  gap: 13px;
}
.view-controls select {
  font-size: 11px;
  border: 0;
  max-width: 160px;
  background: transparent;
  border-radius: 4px;
  padding: 4px 16px 4px 3px;
  color: var(--muted);
}
.view-switch {
  display: flex;
  gap: 2px;
  padding: 2px;
  border: 1px solid var(--line);
  border-radius: 6px;
  background: transparent;
}
.view-switch button {
  display: grid;
  place-items: center;
  padding: 3px 6px;
  border: 0;
  background: transparent;
  border-radius: 4px;
  color: var(--muted);
}
.view-switch button[aria-pressed="true"] {
  background: var(--panel);
  color: var(--text);
  box-shadow: 0 1px 2px color-mix(in srgb, var(--text) 8%, transparent);
}
.library-results {
  padding-top: 8px;
}
.tool-section + .tool-section,
.tool-section + .plugin-section,
.plugin-section + .tool-section {
  margin-top: 27px;
}
.section-label {
  display: flex;
  align-items: center;
  gap: 8px;
  width: 100%;
  margin-bottom: 15px;
  color: var(--muted);
}
.section-toggle {
  border: 0;
  background: none;
  border-radius: 3px;
  padding: 0;
  text-align: left;
}
.section-label h2,
.section-label .section-name {
  font-size: 11px;
  font-weight: 550;
  letter-spacing: 0.02em;
  color: var(--text);
  margin: 0;
  white-space: nowrap;
}
.section-label > span:not(.section-name) {
  font: 9px var(--mono);
  color: var(--muted);
}
.section-label > i {
  height: 1px;
  background: var(--line);
  margin-left: 5px;
  flex: 1;
  opacity: 0.7;
}
.section-toggle > .wb-icon {
  color: var(--muted);
  transition: transform 0.12s;
}
.section-toggle > .unfolded {
  transform: rotate(90deg);
}
.section-toggle:hover .section-name {
  color: var(--accent);
}
.tool-grid {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(106px, 1fr));
  gap: 12px 8px;
  margin: 0 -5px;
}
.tool-item {
  position: relative;
  min-width: 0;
  border-radius: 9px;
  isolation: isolate;
}
.tool-open {
  position: relative;
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 10px;
  width: 100%;
  min-height: 102px;
  padding: 10px 6px 8px;
  border: 1px solid transparent;
  background: transparent;
  border-radius: 9px;
  text-align: center;
}
.tool-open:hover {
  background: color-mix(in srgb, var(--text) 3%, transparent);
  color: var(--text);
}
.tool-item.chosen .tool-open,
.tool-item.menu-open .tool-open {
  background: var(--accent-soft);
  border-color: color-mix(in srgb, var(--accent) 18%, transparent);
  color: var(--text);
}
.glyph-wrap {
  position: relative;
  display: inline-flex;
  flex: none;
}
.favorite-mark {
  position: absolute;
  bottom: -3px;
  right: -3px;
  display: grid;
  place-items: center;
  width: 14px;
  height: 14px;
  border: 2px solid var(--wb-bg, var(--bg));
  border-radius: 50%;
  color: var(--accent);
  background: var(--accent-soft);
}
.favorite-mark :deep(svg) {
  fill: currentColor;
  stroke-width: 1.5;
}
.tool-caption {
  display: flex;
  min-width: 0;
  max-width: 100%;
  flex-direction: column;
  gap: 3px;
}
.tool-caption strong {
  font-size: 11px;
  font-weight: 480;
  line-height: 1.45;
  display: -webkit-box;
  -webkit-line-clamp: 2;
  -webkit-box-orient: vertical;
  overflow: hidden;
  overflow-wrap: anywhere;
}
.tool-caption small {
  display: none;
}
.tool-more {
  position: absolute;
  right: 3px;
  top: 3px;
  z-index: 1;
  display: grid;
  place-items: center;
  width: 22px;
  height: 20px;
  padding: 2px !important;
  border: 0;
  border-radius: 5px;
  background: var(--panel) !important;
  color: var(--muted) !important;
  opacity: 0;
  pointer-events: none;
}
.tool-item:is(:hover, :focus-within, .menu-open) .tool-more {
  opacity: 1;
  pointer-events: auto;
}
.tool-more:hover {
  color: var(--accent) !important;
}
.pin-mark {
  position: absolute;
  bottom: 10px;
  right: 6px;
  display: flex;
  color: var(--muted);
  opacity: 0.65;
}
.tool-shortcut {
  margin-right: 8px;
}
.library-footer {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  margin-top: 32px;
  padding-top: 14px;
  border-top: 1px solid var(--line);
  font-size: 10px;
  color: var(--muted);
}
.library-footer > span:first-child {
  display: flex;
  align-items: center;
  gap: 6px;
}
.library-footer kbd {
  font-size: 9px;
  padding: 0 4px;
  border: 0;
}
.hint-separator {
  margin: 0 3px;
  opacity: 0.6;
}
.library-footer > span:last-child {
  font-size: 10px;
  color: var(--muted);
}
.library-empty {
  display: flex;
  align-items: center;
  justify-content: center;
  flex-direction: column;
  gap: 13px;
  min-height: 300px;
  padding: 40px 15px;
  text-align: center;
}
.library-empty > .wb-icon {
  color: var(--muted);
  opacity: 0.7;
  margin-bottom: 3px;
}
.library-empty h2 {
  font-size: 14px;
  font-weight: 550;
}
.library-empty p {
  font-size: 12px;
  color: var(--muted);
  line-height: 1.7;
  max-width: 390px;
}
.library-empty button {
  margin-top: 2px;
}
.outline-action,
.primary {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  gap: 6px;
  padding: 7px 11px !important;
  border: 1px solid var(--line) !important;
  border-radius: 6px !important;
  background: var(--panel) !important;
  color: var(--text) !important;
  font-size: 12px !important;
  text-decoration: none;
}
.primary {
  background: var(--accent) !important;
  border-color: var(--accent) !important;
  color: var(--accent-text) !important;
}
.outline-action:hover {
  border-color: color-mix(in srgb, var(--text) 25%, var(--line)) !important;
}
.error {
  color: var(--danger);
  font-size: 12px;
  overflow-wrap: anywhere;
}
.library-error {
  display: flex;
  align-items: center;
  gap: 12px;
  background: var(--panel);
  border: 1px solid var(--line);
  border-radius: 7px;
  padding: 9px 12px;
  margin-bottom: 15px;
}
.library-error button {
  margin-left: auto;
  background: none;
  border: 0;
  padding: 3px;
}
.plugin-list {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(250px, 1fr));
  gap: 0 26px;
}
.plugin-entry {
  display: flex;
  align-items: center;
  gap: 8px;
  border-bottom: 1px solid var(--line);
  padding: 7px 0;
}
.plugin-open {
  display: flex;
  align-items: center;
  gap: 11px;
  min-width: 0;
  flex: 1;
  border: 0;
  background: transparent;
  text-align: left;
  padding: 3px 0;
}
.pipeline-glyph {
  display: grid;
  place-items: center;
  width: 37px;
  height: 37px;
  border: 1px solid var(--line);
  border-radius: 9px;
  color: var(--accent);
  background: var(--panel);
  flex: none;
}
.plugin-open > span:last-child {
  min-width: 0;
  display: flex;
  flex-direction: column;
  gap: 3px;
}
.plugin-open strong {
  font-size: 12px;
  font-weight: 500;
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}
.plugin-open small {
  font-size: 10px;
  color: var(--muted);
}
.plugin-export {
  display: grid;
  place-items: center;
  width: 28px;
  height: 28px;
  padding: 5px;
  border: 0;
  background: none;
  color: var(--muted);
}
.list-view .tool-grid {
  display: flex;
  flex-direction: column;
  gap: 0;
  margin: 0;
}
.list-view .section-label {
  margin-bottom: 8px;
}
.list-view .tool-section + .tool-section {
  margin-top: 23px;
}
.list-view .tool-item {
  display: flex;
  align-items: center;
  border-bottom: 1px solid color-mix(in srgb, var(--line) 65%, transparent);
  border-radius: 0;
  padding-right: 4px;
}
.list-view .tool-open {
  flex: 1;
  flex-direction: row;
  gap: 13px;
  text-align: left;
  min-height: 53px;
  padding: 9px 6px;
  border-radius: 5px;
  min-width: 0;
  overflow: hidden;
}
.list-view .tool-item:is(.chosen, .menu-open) {
  background: var(--accent-soft);
}
.list-view .tool-item.chosen .tool-open,
.list-view .tool-item.menu-open .tool-open {
  background: none;
  border-color: transparent;
}
.list-view .tool-open:hover {
  background: none;
}
.list-view .tool-item:hover {
  background: color-mix(in srgb, var(--text) 3%, transparent);
}
.list-view .tool-item.chosen:hover {
  background: var(--accent-soft);
}
.list-view .tool-caption {
  flex-direction: row;
  align-items: center;
  gap: 24px;
  flex: 1;
}
.list-view .tool-caption strong {
  display: block;
  white-space: nowrap;
  text-overflow: ellipsis;
  font-size: 12px;
  min-width: clamp(130px, 17vw, 220px);
  max-width: 220px;
  flex: none;
  font-weight: 480;
}
.list-view .tool-caption small {
  display: block;
  font-size: 11px;
  color: var(--muted);
  white-space: nowrap;
  text-overflow: ellipsis;
  overflow: hidden;
}
.list-view .favorite-mark {
  height: 12px;
  width: 12px;
  right: -3px;
  bottom: -2px;
}
.list-view .favorite-mark .wb-icon {
  width: 8px !important;
  height: 8px !important;
}
.list-view .pin-mark {
  position: static;
  margin-left: auto;
  margin-right: 6px;
}
.list-view .tool-more {
  position: static;
  opacity: 1;
  pointer-events: auto;
  width: 25px;
  height: 25px;
  background: none !important;
  flex: none;
}
.list-view .tool-more:hover {
  background: var(--panel) !important;
}
.tool-popover {
  position: fixed;
  z-index: 60;
  isolation: isolate;
  width: min(300px, calc(100vw - 24px));
  max-height: calc(100dvh - 24px);
  overflow: auto;
  background: var(--panel);
  color: var(--text);
  border: 1px solid color-mix(in srgb, var(--text) 14%, var(--line));
  border-radius: 11px;
  padding: 6px;
  box-shadow:
    0 12px 38px color-mix(in srgb, var(--text) 13%, transparent),
    0 2px 7px color-mix(in srgb, var(--text) 5%, transparent);
}
.popover-info {
  display: flex;
  align-items: center;
  gap: 11px;
  padding: 10px 10px 0;
}
.popover-info > div {
  display: flex;
  flex-direction: column;
  gap: 3px;
  min-width: 0;
}
.popover-info strong {
  font-size: 13px;
  font-weight: 560;
  overflow-wrap: anywhere;
}
.popover-info small {
  font-size: 10px;
  color: var(--muted);
}
.popover-description {
  font-size: 11px;
  line-height: 1.6;
  color: var(--muted);
  padding: 10px 10px 12px;
  margin: 0;
}
.menu-items {
  display: flex;
  flex-direction: column;
  border-top: 1px solid var(--line);
  padding-top: 5px;
}
.menu-items > button {
  display: flex;
  align-items: center;
  gap: 10px;
  border: 0;
  background: none;
  border-radius: 5px;
  padding: 8px 10px;
  text-align: left;
  font-size: 12px;
}
.menu-items > button > span:not(.wb-icon) {
  flex: 1;
}
.menu-items > button > .wb-icon:first-child {
  color: var(--muted);
}
.menu-items > button:hover,
.menu-items > button:focus-visible {
  background: var(--accent-soft);
  color: var(--text);
  outline: 0;
}
.menu-items > button[aria-checked="true"] > .wb-icon {
  color: var(--accent);
}
.menu-items kbd {
  font-size: 9px;
}
.library-dialog {
  width: min(590px, calc(100vw - 36px));
  max-height: calc(100dvh - 48px);
  padding: 0;
  overflow: auto;
  overscroll-behavior: contain;
  border: 1px solid var(--line);
  border-radius: 13px;
  background: var(--panel);
  color: var(--text);
  box-shadow: 0 20px 80px color-mix(in srgb, var(--text) 18%, transparent);
  font: inherit;
  font-size: 13px;
  line-height: 1.6;
}
.library-dialog::backdrop {
  background: color-mix(in srgb, var(--bg) 40%, transparent);
  backdrop-filter: blur(4px);
}
.dialog-heading {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 20px;
  padding: 20px 22px 16px;
  border-bottom: 1px solid var(--line);
}
.dialog-heading h2 {
  font-size: 15px;
  font-weight: 590;
  margin: 0;
}
.dialog-heading p {
  font-size: 11px;
  color: var(--muted);
  margin: 4px 0 0;
}
.dialog-close {
  display: grid;
  place-items: center;
  flex: none;
  width: 26px;
  height: 26px;
  border: 0;
  background: none;
  color: var(--muted);
  padding: 3px;
}
.dialog-body {
  padding: 18px 22px;
}
.editor-label {
  display: flex;
  align-items: center;
  justify-content: space-between;
  margin-bottom: 8px;
  font-size: 11px;
  color: var(--muted);
}
.choose-file {
  position: relative;
  color: var(--accent);
  cursor: pointer;
}
.choose-file input {
  position: absolute;
  inset: 0;
  width: 100%;
  opacity: 0;
  cursor: pointer;
}
.choose-file:focus-within {
  outline: 2px solid var(--accent);
  outline-offset: 3px;
  border-radius: 3px;
}
.config-input {
  width: 100%;
  min-height: 215px;
  resize: vertical;
  background: var(--soft);
  border: 1px solid var(--line);
  border-radius: 7px;
  padding: 12px;
  font: 12px/1.7 var(--mono) !important;
  color: var(--text);
  white-space: pre;
}
.pipeline-preview {
  display: flex;
  align-items: center;
  gap: 8px;
  flex-wrap: wrap;
  padding: 12px 0 0;
  font-size: 11px;
  color: var(--muted);
}
.pipeline-preview strong {
  font-weight: 550;
  color: var(--text);
}
.pipeline-preview > span:last-child {
  margin-left: auto;
  font: 10px var(--mono);
  overflow-wrap: anywhere;
}
.plugin-help {
  font-size: 11px !important;
  line-height: 1.8;
  color: var(--muted);
  margin: 12px 0 0 !important;
}
.dialog-body > .error {
  margin-top: 12px;
}
.dialog-footer {
  display: flex;
  align-items: center;
  justify-content: flex-end;
  gap: 8px;
  padding: 13px 22px;
  border-top: 1px solid var(--line);
  background: var(--soft);
}
.runner-dialog {
  width: min(840px, calc(100vw - 36px));
}
.pipeline-panes {
  display: grid;
  grid-template-columns: 1fr 1fr;
  gap: 14px;
}
.pipeline-panes label {
  display: flex;
  flex-direction: column;
  gap: 7px;
  min-width: 0;
  font-size: 11px;
  color: var(--muted);
}
.pipeline-panes textarea {
  height: 240px;
  min-height: 120px;
  resize: vertical;
  padding: 10px;
  border: 1px solid var(--line);
  border-radius: 7px;
  background: var(--panel);
  font: 12px/1.7 var(--mono) !important;
  color: var(--text);
}
.pipeline-panes textarea[readonly] {
  background: var(--soft);
}
.pipeline-output {
  display: flex;
  align-items: center;
  gap: 7px;
  flex-wrap: wrap;
  margin-top: 12px;
}
.pipeline-output .outline-action {
  padding: 5px 8px !important;
  font-size: 11px !important;
}
.send-controls {
  display: flex;
  align-items: center;
  gap: 7px;
  margin-left: auto;
}
.send-controls select {
  font-size: 11px;
  background: var(--panel);
  border: 1px solid var(--line);
  border-radius: 6px;
  padding: 5px 7px;
  max-width: 180px;
}
.sr-only {
  position: absolute;
  width: 1px;
  height: 1px;
  overflow: hidden;
  clip: rect(0, 0, 0, 0);
  white-space: nowrap;
  clip-path: inset(50%);
}
@media (hover: none) {
  .tool-more {
    opacity: 1;
    pointer-events: auto;
    background: transparent !important;
  }
  .tool-open {
    padding-top: 19px;
    min-height: 113px;
  }
  .list-view .tool-open {
    min-height: 53px;
  }
}
@media (max-width: 1000px) {
  .search-row {
    gap: 16px;
  }
  .library-actions {
    gap: 13px;
  }
  .collections {
    gap: 21px;
  }
  .tool-grid {
    grid-template-columns: repeat(auto-fill, minmax(96px, 1fr));
    gap: 10px 4px;
  }
  .list-view .tool-caption {
    gap: 14px;
  }
  .list-view .tool-caption strong {
    min-width: 150px;
    max-width: 180px;
  }
  .library-footer > span:last-child {
    display: none;
  }
}
@media (max-width: 700px) {
  .search-row {
    gap: 12px;
    padding-bottom: 15px;
  }
  .library-actions .quiet-action span {
    display: none;
  }
  .library-actions {
    gap: 12px;
  }
  .quiet-action {
    padding: 6px;
  }
  .collections {
    gap: 20px;
  }
  .collections > button {
    font-size: 11px;
  }
  .tool-grid {
    grid-template-columns: repeat(auto-fill, minmax(91px, 1fr));
    gap: 10px 4px;
  }
  .tool-section + .tool-section {
    margin-top: 23px;
  }
  .tool-caption strong {
    font-size: 10.5px;
  }
  .list-view .tool-caption {
    flex-direction: column;
    align-items: flex-start;
    gap: 2px;
  }
  .list-view .tool-caption strong {
    min-width: 0;
    max-width: 100%;
    font-size: 12px;
  }
  .list-view .tool-caption small {
    max-width: 100%;
    font-size: 10px;
  }
  .list-view .tool-shortcut {
    display: none;
  }
  .result-summary {
    font-size: 10px;
  }
  .view-controls {
    gap: 9px;
  }
  .view-controls select {
    max-width: 125px;
    font-size: 10px;
  }
  .expand-all {
    display: none;
  }
  .library-footer {
    margin-top: 25px;
  }
  .plugin-list {
    grid-template-columns: 1fr;
  }
  .dialog-heading {
    padding: 17px;
  }
  .dialog-body {
    padding: 16px;
  }
  .dialog-footer {
    padding: 12px 16px;
  }
}
@media (max-width: 480px) {
  .tool-grid {
    grid-template-columns: repeat(3, minmax(0, 1fr));
  }
  .tool-caption strong {
    font-size: 11px;
  }
  .results-bar {
    gap: 7px;
    flex-wrap: wrap;
  }
  .view-controls {
    margin-left: auto;
  }
  .result-summary {
    gap: 5px;
  }
  .reset-filter {
    font-size: 9px !important;
  }
  .pipeline-panes {
    grid-template-columns: 1fr;
  }
  .pipeline-panes textarea {
    height: 160px;
  }
  .send-controls {
    width: 100%;
    margin-left: 0;
  }
  .send-controls select {
    flex: 1;
    max-width: none;
  }
  .library-dialog {
    max-height: calc(100dvh - 24px);
  }
}
@media (prefers-reduced-motion: reduce) {
  .tool-library * {
    transition: none !important;
    animation: none !important;
    scroll-behavior: auto !important;
  }
}
</style>
