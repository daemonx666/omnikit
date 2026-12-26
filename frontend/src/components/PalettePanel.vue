<script setup lang="ts">
import { computed, getCurrentInstance, nextTick, onUnmounted, ref, watch } from "vue";
import { Call } from "@wailsio/runtime";
import { getTool, searchIndex } from "../tools/registry";
import { createLatestSearch, stableSearchResults, toolName } from "../lib/search";
import {
  commandAliases,
  commandScopes,
  commandSelection,
  commandTextScore,
  commandTools,
  uniqueCommandRows,
  type CommandScope,
} from "../lib/command";
import { isFavorite, isInApp, settings, toggleFavorite } from "../stores/settings";
import { useI18n } from "../i18n/i18n";
import type { ToolManifest } from "../tools/types";
import { listChats } from "../tools/impl/ai.chat/chatstore";
import { def, pathFor, sections } from "../workbench/preferences";
import {
  findLocal,
  fullSearch,
  lang,
  entry,
  persist,
  parseTask,
  permissions,
  errorText,
  dayKey,
  hm,
} from "../workbench/store";
import ToolGlyph from "../workbench/tools/ToolGlyph.vue";
import { featured } from "../tools/catalog";
import { pinnedTools, togglePinned } from "../workbench/tools/pins";
import Icon from "../workbench/Icon.vue";

withDefaults(defineProps<{ modal?: boolean }>(), { modal: true });
const emit = defineEmits<{ pick: [tool: ToolManifest]; close: []; navigate: [path: string] }>();
const { locale } = useI18n();
const uid = `commands-${getCurrentInstance()?.uid ?? 0}`;
const query = ref(""),
  scope = ref<CommandScope>("all"),
  selectedId = ref("");
const root = ref<HTMLElement>();
const input = ref<HTMLInputElement>(),
  list = ref<HTMLElement>(),
  scopeBar = ref<HTMLElement>();
const error = ref(""),
  feedback = ref(""),
  busy = ref(false),
  recordSearching = ref(false),
  chatSearching = ref(false),
  composing = ref(false);
const q = computed(() => query.value.trim());
const scopeLabel = (key: CommandScope) =>
  ({
    all: lang("全部", "All"),
    tools: lang("工具", "Tools"),
    workspace: lang("工作区", "Workspace"),
    actions: lang("操作", "Actions"),
  })[key];
type Row = {
  id: string;
  label: string;
  icon: string;
  desc: string;
  path?: string;
  tool?: ToolManifest;
  action?: "task" | "note" | "inbox";
};
type Group = { id: string; label: string; rows: Row[] };
const recordMatches = ref<Row[]>([]),
  chatMatches = ref<Row[]>([]),
  flows = ref<Row[]>([]);
const searching = computed(() => recordSearching.value || chatSearching.value);
const matches = computed(() => uniqueCommandRows([...recordMatches.value, ...chatMatches.value]));
const types: Record<string, string> = { task: "tasks", note: "notes", event: "calendar", habit: "habits", inbox: "inbox" };
function toolRow(tool: ToolManifest): Row {
  return {
    id: `tool-${tool.id}`,
    tool,
    label: toolName(tool, locale.value).primary,
    desc: tool.description?.[locale.value] || toolName(tool, locale.value).secondary,
    icon: "layout-grid",
  };
}
function byIds(ids: string[]): Row[] {
  return [...new Set(ids)].flatMap((id) => {
    const tool = getTool(id);
    return tool ? [toolRow(tool)] : [];
  });
}
const groups = computed<Group[]>(() => {
  const term = q.value,
    parsed = parseTask(term),
    output: Group[] = [];
  const seen = new Set<string>();
  function add(id: string, label: string, rows: Row[]) {
    const distinct = uniqueCommandRows(rows).filter((row) => !seen.has(row.id));
    distinct.forEach((row) => seen.add(row.id));
    if (distinct.length) output.push({ id, label, rows: distinct });
  }
  const create: Row[] = [
    {
      id: "new-task",
      action: "task",
      icon: "list-plus",
      label: lang("新建待办", "New task"),
      desc: parsed.title
        ? parsed.title +
          (parsed.title !== term ? ` · ${dayKey(parsed.dueAt)}${parsed.remind ? " " + hm(parsed.dueAt) : ""}` : "")
        : def("tasks").label,
    },
    {
      id: "new-note",
      action: "note",
      icon: "notebook-pen",
      label: lang("写笔记", "New note"),
      desc: term || def("notes").label,
    },
    { id: "new-inbox", action: "inbox", icon: "inbox", label: lang("随手记", "Capture"), desc: term || def("inbox").label },
  ];
  const includeTools = scope.value === "all" || scope.value === "tools";
  const includeWorkspace = scope.value === "all" || scope.value === "workspace";
  const includeActions = scope.value === "all" || scope.value === "actions";
  const naturalTask = !!term && !!parsed.title && parsed.title !== term;
  if (includeActions && naturalTask) add("actions", lang("快速操作", "Quick actions"), create);
  if (includeTools) {
    if (term)
      add(
        "tools",
        lang("工具", "Tools"),
        commandTools(searchIndex.value, term, {
          recent: settings.recent ?? [],
          pinned: pinnedTools.value,
          favorites: settings.favorites ?? [],
          limit: scope.value === "tools" ? 45 : 8,
        }).map(toolRow),
      );
    else {
      add("pinned", lang("已固定", "Pinned"), byIds(pinnedTools.value).slice(0, 5));
      add(
        "recent",
        lang("最近使用", "Recently used"),
        byIds(settings.recent ?? [])
          .filter((row) => !seen.has(row.id))
          .slice(0, 5),
      );
      add(
        "suggested",
        lang("常用工具", "Suggested tools"),
        byIds([...(settings.favorites ?? []), ...featured])
          .filter((row) => !seen.has(row.id))
          .slice(0, 5),
      );
    }
  }
  if (includeWorkspace) {
    const domains = [...new Set([...sections.flat(), "notifications", "layout", "summary", "resume"])]
      .map((key) => ({
        key,
        relevance: term ? commandTextScore(term, key, def(key).label, ...(commandAliases[key] ?? [])) : 1,
      }))
      .filter((row) => row.relevance > 0 && (term || ["tasks", "notes", "calendar", "ai"].includes(row.key)))
      .sort((a, b) => b.relevance - a.relevance)
      .slice(0, 8)
      .map(({ key }) => ({
        id: `page-${key}`,
        path: pathFor(key),
        label: def(key).label,
        desc: lang("工作区", "Workspace"),
        icon: def(key).icon,
      }));
    add("pages", lang("前往", "Go to"), domains);
    if (term) add("records", lang("工作内容", "Your work"), matches.value);
    const shortcuts = flows.value.filter((row) => !term || commandTextScore(term, row.label, row.desc) > 0).slice(0, 6);
    add("flows", lang("自动化", "Automation"), shortcuts);
  }
  if (includeActions && !naturalTask) add("actions", lang("快速操作", "Quick actions"), create);
  return output;
});
const results = computed(() => groups.value.flatMap((group) => group.rows));
const active = computed(() => results.value.find((row) => row.id === selectedId.value) ?? results.value[0]);
const activeIndex = computed(() => (active.value ? results.value.findIndex((row) => row.id === active.value!.id) : -1));
const pinned = computed(() => !!active.value?.tool && pinnedTools.value.includes(active.value.tool.id));
const favorite = computed(() => !!active.value?.tool && isFavorite(active.value.tool.id));
const rowDomId = (id: string) => `${uid}-${encodeURIComponent(id)}`;
watch(results, (rows) => {
  selectedId.value = commandSelection(rows, selectedId.value);
});
let session = 0;
function recordRows(records: ReturnType<typeof findLocal>): Row[] {
  return records.slice(0, 10).map((record) => ({
    id: "record-" + record.id,
    label: record.title,
    desc: def(types[record.kind]).label,
    icon: def(types[record.kind]).icon,
    path: pathFor(types[record.kind]) + (record.kind === "note" ? "?item=" : "?edit=") + encodeURIComponent(record.id),
  }));
}
const recordSearch = createLatestSearch({
  delay: 90,
  search: fullSearch,
  result: (records) => {
    recordMatches.value = recordRows(
      stableSearchResults(
        recordMatches.value.map((row) => row.id.slice("record-".length)),
        records,
      ),
    );
  },
  pending: (value) => {
    recordSearching.value = value;
  },
});
const chatSearch = createLatestSearch({
  delay: 320,
  search: listChats,
  result: (chats) => {
    chatMatches.value = chats.slice(0, 6).map((chat) => ({
      id: "chat-" + chat.id,
      label: chat.title,
      desc: lang("AI 对话", "AI chat"),
      icon: "sparkles",
      path: "/workspace/ai?chat=" + encodeURIComponent(chat.id),
    }));
  },
  pending: (value) => {
    chatSearching.value = value;
  },
});
watch(
  [q, scope],
  ([term, area]) => {
    selectedId.value = "";
    error.value = "";
    feedback.value = "";
    chatMatches.value = [];
    if (list.value) list.value.scrollTop = 0;
    const enabled = !!term && (area === "all" || area === "workspace");
    // Already loaded workspace records appear before either asynchronous provider.
    recordMatches.value = enabled ? recordRows(findLocal(term)) : [];
    recordSearch.update(enabled ? term : "");
    chatSearch.update(enabled ? term : "");
  },
  { flush: "sync" },
);
onUnmounted(() => {
  recordSearch.dispose();
  chatSearch.dispose();
  session++;
});
async function reset() {
  const current = ++session;
  query.value = "";
  scope.value = "all";
  selectedId.value = "";
  error.value = "";
  feedback.value = "";
  composing.value = false;
  await nextTick();
  input.value?.focus({ preventScroll: true });
  if (list.value) list.value.scrollTop = 0;
  if (!isInApp()) return;
  try {
    const data = (await Call.ByName("github.com/daemonx666/omnikit/internal/automation.Service.List")) as {
      id: string;
      name: string;
    }[];
    if (current === session)
      flows.value = (data ?? []).map((flow) => ({
        id: "flow-" + flow.id,
        label: flow.name,
        desc: def("automation").label,
        icon: "workflow",
        path: "/workspace/automation?id=" + encodeURIComponent(flow.id),
      }));
  } catch {
    if (current === session) flows.value = [];
  }
}
async function go(row = active.value) {
  if (!row || busy.value || composing.value) return;
  if (row.tool) {
    emit("pick", row.tool);
    return;
  }
  if (row.path) {
    emit("navigate", row.path);
    return;
  }
  if (!row.action) return;
  const raw = q.value,
    parsed = parseTask(raw),
    current = session;
  if (!raw || (row.action === "task" && !parsed.title)) {
    emit("navigate", pathFor(types[row.action]) + "?new=" + row.action);
    return;
  }
  busy.value = true;
  error.value = "";
  try {
    const record =
      row.action === "task"
        ? entry("task", parsed.title, {
            dueAt: parsed.dueAt,
            nextAt: parsed.remind ? parsed.dueAt : 0,
            data: {
              remind: parsed.remind,
              allDay: !parsed.remind,
              category: lang("工作", "Work"),
              repeat: "none",
              priority: 0,
            },
          })
        : entry(row.action, raw.slice(0, 140), { body: raw });
    if (record.nextAt) await permissions(true).catch(() => false);
    const saved = await persist(record);
    if (current !== session) return;
    if (row.action === "note") emit("navigate", "/workspace/notes?item=" + encodeURIComponent(saved.id));
    else emit("close");
  } catch (reason) {
    if (current === session) error.value = errorText(reason);
  } finally {
    busy.value = false;
  }
}
function move(delta: number) {
  if (!results.value.length) return;
  const index = (activeIndex.value + delta + results.value.length) % results.value.length;
  selectedId.value = results.value[index]!.id;
  feedback.value = "";
  nextTick(() => document.getElementById(rowDomId(selectedId.value))?.scrollIntoView({ block: "nearest" }));
}
function setScope(value: CommandScope, keepFocus = false) {
  scope.value = value;
  nextTick(() =>
    keepFocus ? scopeBar.value?.querySelector<HTMLButtonElement>(`[data-scope="${value}"]`)?.focus() : input.value?.focus(),
  );
}
function moveScope(delta: number) {
  setScope(commandScopes[(commandScopes.indexOf(scope.value) + delta + commandScopes.length) % commandScopes.length]!, true);
}
function toggleTool(kind: "favorite" | "pin") {
  const tool = active.value?.tool;
  if (!tool || busy.value) return;
  const was = kind === "favorite" ? isFavorite(tool.id) : pinnedTools.value.includes(tool.id);
  if (kind === "favorite") toggleFavorite(tool.id);
  else togglePinned(tool.id);
  feedback.value =
    kind === "favorite"
      ? was
        ? lang("已取消收藏", "Removed from favorites")
        : lang("已收藏", "Added to favorites")
      : was
        ? lang("已取消固定", "Unpinned")
        : lang("已固定", "Pinned");
}
function onKey(event: KeyboardEvent) {
  if (event.isComposing || event.keyCode === 229 || composing.value || event.defaultPrevented) return;
  if (event.key === "Escape") {
    event.preventDefault();
    event.stopPropagation();
    emit("close");
    return;
  }
  if (event.key === "Tab") {
    const focusable = Array.from(
      root.value?.querySelectorAll<HTMLElement>('button:not([disabled]), input:not([disabled]), [tabindex="0"]') ?? [],
    ).filter((node) => node.tabIndex >= 0 && node.getClientRects().length > 0);
    const index = focusable.indexOf(document.activeElement as HTMLElement);
    if (focusable.length && event.shiftKey && index <= 0) {
      event.preventDefault();
      focusable[focusable.length - 1]!.focus();
    } else if (focusable.length && !event.shiftKey && (index < 0 || index === focusable.length - 1)) {
      event.preventDefault();
      focusable[0]!.focus();
    }
    return;
  }
  if (event.target !== input.value && event.target !== list.value) return;
  if (event.key === "ArrowDown" || event.key === "ArrowUp") {
    event.preventDefault();
    move(event.key === "ArrowDown" ? 1 : -1);
  } else if (event.key === "Enter" && !event.metaKey && !event.ctrlKey && !event.altKey && !event.shiftKey) {
    event.preventDefault();
    if (!event.repeat) void go();
  }
}
defineExpose({ reset, focus: () => input.value?.focus(), isComposing: () => composing.value });
</script>
<template>
  <section
    ref="root"
    class="palette"
    role="dialog"
    :aria-modal="modal || undefined"
    :aria-label="lang('指令面板', 'Command palette')"
    :aria-busy="busy"
    @keydown="onKey"
  >
    <div class="search-box">
      <Icon name="search" :size="20" /><input
        :id="uid + '-input'"
        ref="input"
        v-model="query"
        role="combobox"
        aria-expanded="true"
        aria-autocomplete="list"
        :aria-controls="uid + '-results'"
        :aria-activedescendant="active ? rowDomId(active.id) : undefined"
        :aria-label="lang('搜索工具与工作内容', 'Search tools and workspace')"
        autocomplete="off"
        maxlength="500"
        :placeholder="lang('搜索工具与工作内容…', 'Search tools and workspace…')"
        spellcheck="false"
        @compositionstart="composing = true"
        @compositionend="composing = false"
      /><span v-if="searching" class="search-spinner" :aria-label="lang('搜索中', 'Searching')" /><button
        class="dismiss"
        tabindex="-1"
        :aria-label="lang('关闭指令面板', 'Close command palette')"
        @click="emit('close')"
      >
        <kbd>esc</kbd>
      </button>
    </div>
    <div ref="scopeBar" class="scope-bar" role="tablist" :aria-label="lang('搜索范围', 'Search scope')">
      <button
        v-for="area in commandScopes"
        :id="uid + '-tab-' + area"
        :key="area"
        :data-scope="area"
        role="tab"
        :aria-selected="scope === area"
        :aria-controls="uid + '-panel'"
        :tabindex="scope === area ? 0 : -1"
        :class="{ on: scope === area }"
        @click="setScope(area)"
        @keydown.left.prevent="moveScope(-1)"
        @keydown.right.prevent="moveScope(1)"
        @keydown.home.prevent="setScope('all', true)"
        @keydown.end.prevent="setScope('actions', true)"
      >
        {{ scopeLabel(area) }}</button><span class="spacer" /><span class="scope-count" role="status" aria-live="polite">{{
        results.length
      }}</span>
    </div>
    <slot name="top" />
    <div :id="uid + '-panel'" class="results-panel" role="tabpanel" :aria-labelledby="uid + '-tab-' + scope">
      <div
        :id="uid + '-results'"
        ref="list"
        class="command-results"
        role="listbox"
        :aria-label="scopeLabel(scope)"
        :aria-busy="searching"
      >
        <div
          v-for="group in groups"
          :key="group.id"
          class="command-group"
          role="group"
          :aria-labelledby="uid + '-heading-' + group.id"
        >
          <h3 :id="uid + '-heading-' + group.id">{{ group.label }}</h3>
          <div
            v-for="row in group.rows"
            :id="rowDomId(row.id)"
            :key="row.id"
            class="command-row"
            :class="{ on: active?.id === row.id }"
            role="option"
            :aria-selected="active?.id === row.id"
            @pointermove="selectedId = row.id"
            @mousedown.prevent
            @click="go(row)"
          >
            <ToolGlyph v-if="row.tool" :id="row.tool.id" :size="30" /><span v-else class="symbol"
              ><Icon :name="row.icon" :size="17" /></span
            ><span class="row-text"
              ><span class="row-label">{{ row.label }}</span
              ><span v-if="row.action && q" class="row-description">{{ row.desc }}</span></span
            ><span v-if="!row.action || !q" class="row-meta">{{ row.desc }}</span
            ><Icon v-if="row.tool && pinnedTools.includes(row.tool.id)" class="row-mark" name="pin" :size="12" /><Icon
              v-else-if="row.tool && isFavorite(row.tool.id)"
              class="row-mark"
              name="star"
              :size="12"
            /><span v-if="active?.id === row.id" class="return-key" aria-hidden="true">↵</span>
          </div>
        </div>
        <div v-if="!results.length" class="empty">
          <Icon name="search" :size="24" /><b>{{ lang("没有找到结果", "No results") }}</b
          ><span>{{ lang("试试其他关键词或搜索范围", "Try another term or scope") }}</span>
        </div>
      </div>
    </div>
    <div v-if="error" class="command-error" role="alert">{{ error }}</div>
    <footer class="command-footer">
      <div class="keyboard-cue">
        <kbd>↑</kbd><kbd>↓</kbd><span>{{ lang("选择", "Select") }}</span
        ><span class="tab-cue"><kbd>Tab</kbd> {{ lang("范围 / 操作", "Scope / actions") }}</span>
      </div>
      <span class="action-feedback" role="status" aria-live="polite">{{ feedback }}</span>
      <div class="row-actions">
        <button
          v-if="active?.tool"
          :class="{ checked: favorite }"
          :aria-pressed="favorite"
          :title="favorite ? lang('取消收藏', 'Remove from favorites') : lang('收藏', 'Add to favorites')"
          :aria-label="favorite ? lang('取消收藏', 'Remove from favorites') : lang('收藏', 'Add to favorites')"
          :disabled="busy"
          @click="toggleTool('favorite')"
        >
          <Icon name="star" :size="14" /><span>{{ lang("收藏", "Favorite") }}</span></button
        ><button
          v-if="active?.tool"
          :class="{ checked: pinned }"
          :aria-pressed="pinned"
          :title="pinned ? lang('取消固定', 'Unpin') : lang('固定', 'Pin')"
          :aria-label="pinned ? lang('取消固定', 'Unpin') : lang('固定', 'Pin')"
          :disabled="busy"
          @click="toggleTool('pin')"
        >
          <Icon name="pin" :size="14" /><span>{{ lang("固定", "Pin") }}</span></button
        ><button class="open-action" :disabled="!active || busy" @click="go()">
          {{ busy ? lang("保存中…", "Saving…") : active?.action ? lang("创建", "Create") : lang("打开", "Open")
          }}<kbd>↵</kbd>
        </button>
      </div>
    </footer>
  </section>
</template>
<style scoped>
.palette {
  display: flex;
  flex-direction: column;
  width: min(680px, calc(100vw - 48px));
  max-height: min(570px, calc(100dvh - 100px));
  min-height: 260px;
  overflow: hidden;
  background: var(--panel);
  color: var(--text);
  border: 1px solid var(--line);
  border-radius: 15px;
  box-shadow:
    0 28px 85px #00000025,
    0 4px 16px #0000000b;
}
.search-box {
  display: flex;
  align-items: center;
  gap: 12px;
  padding: 0 18px;
  height: 62px;
  flex-shrink: 0;
  color: var(--muted);
}
.search-box input {
  min-width: 0;
  flex: 1;
  border: 0 !important;
  background: none !important;
  outline: 0;
  padding: 18px 0 !important;
  font-size: 16px;
  color: var(--text);
  box-shadow: none;
  border-radius: 0;
}
.search-box input::placeholder {
  color: var(--muted);
  font-size: 15px;
  opacity: 0.8;
}
.dismiss {
  border: 0;
  background: none;
  padding: 4px;
  color: var(--muted);
  border-radius: 5px;
}
.dismiss:hover {
  color: var(--text);
  background: var(--soft);
}
kbd {
  font: 10px/1.4 var(--mono);
  border: 1px solid var(--line);
  background: var(--panel);
  border-radius: 4px;
  padding: 1px 4px;
  color: var(--muted);
  white-space: nowrap;
}
.scope-bar {
  display: flex;
  align-items: center;
  gap: 4px;
  padding: 0 14px 10px;
  border-bottom: 1px solid var(--line);
  flex-shrink: 0;
}
.scope-bar > button {
  border: 0;
  border-radius: 5px;
  background: none;
  color: var(--muted);
  font-size: 11px;
  padding: 4px 10px;
  line-height: 1.5;
}
.scope-bar > button:hover {
  color: var(--text);
  background: var(--soft);
}
.scope-bar > button.on {
  color: var(--accent);
  background: var(--accent-soft);
  font-weight: 600;
}
.scope-count {
  font: 10px var(--mono);
  color: var(--muted);
  padding-right: 5px;
}
.results-panel {
  display: flex;
  flex-direction: column;
  flex: 1;
  min-height: 0;
  overflow: hidden;
}
.command-results {
  flex: 1;
  overflow: auto;
  min-height: 100px;
  padding: 5px 7px 9px;
  scroll-padding-block: 8px;
  overscroll-behavior: contain;
}
.command-group h3 {
  font-size: 10px;
  font-weight: 500;
  letter-spacing: 0.02em;
  color: var(--muted);
  margin: 0;
  padding: 11px 11px 5px;
  line-height: 1.4;
}
.command-row {
  display: flex;
  align-items: center;
  gap: 10px;
  min-height: 43px;
  padding: 6px 10px;
  border-radius: 7px;
  cursor: default;
  border: 1px solid transparent;
  color: var(--text);
}
.command-row.on {
  background: var(--accent-soft);
  border-color: color-mix(in srgb, var(--accent) 13%, transparent);
}
.row-text {
  min-width: 0;
  display: flex;
  flex-direction: column;
  gap: 2px;
  flex-shrink: 1;
}
.row-label {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  font-size: 12.5px;
  font-weight: 450;
}
.on .row-label {
  font-weight: 550;
}
.row-description {
  font-size: 10.5px;
  color: var(--muted);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  max-width: 460px;
}
.row-meta {
  font-size: 10.5px;
  color: var(--muted);
  margin-left: auto;
  min-width: 0;
  max-width: 48%;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.row-mark {
  flex-shrink: 0;
  color: var(--muted);
  opacity: 0.7;
}
.return-key {
  font: 13px var(--mono);
  color: var(--accent);
  margin-left: auto;
  flex-shrink: 0;
}
.row-meta ~ .return-key {
  margin-left: 2px;
}
.symbol {
  display: grid;
  place-items: center;
  width: 30px;
  height: 30px;
  flex-shrink: 0;
  border-radius: 7px;
  background: var(--soft);
  color: var(--muted);
}
.on .symbol {
  background: var(--panel);
  color: var(--accent);
}
.command-footer {
  display: flex;
  align-items: center;
  gap: 10px;
  min-height: 46px;
  flex-shrink: 0;
  padding: 7px 11px 7px 17px;
  border-top: 1px solid var(--line);
  background: var(--bg);
}
.keyboard-cue {
  display: flex;
  align-items: center;
  gap: 3px;
  color: var(--muted);
  font-size: 10px;
  white-space: nowrap;
}
.keyboard-cue > span {
  margin-left: 3px;
}
.tab-cue {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  margin-left: 12px !important;
}
.row-actions {
  display: flex;
  align-items: center;
  gap: 4px;
  margin-left: auto;
}
.row-actions button {
  display: flex;
  align-items: center;
  gap: 5px;
  background: transparent;
  border: 1px solid transparent;
  border-radius: 5px;
  font-size: 10.5px;
  white-space: nowrap;
  color: var(--muted);
  padding: 4px 6px;
}
.row-actions button:hover {
  background: var(--soft);
  color: var(--text);
}
.row-actions button.checked {
  color: var(--accent);
  background: var(--accent-soft);
}
.row-actions button.open-action {
  color: var(--text);
  font-weight: 500;
  padding-left: 9px;
}
.row-actions button.open-action:hover {
  background: var(--panel);
  border-color: var(--line);
}
.row-actions button:disabled {
  opacity: 0.45;
  cursor: default;
}
.action-feedback {
  font-size: 10px;
  color: var(--accent);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.empty {
  min-height: 190px;
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: 10px;
  color: var(--muted);
  font-size: 11px;
}
.empty b {
  font-size: 13px;
  font-weight: 500;
  color: var(--text);
}
.command-error {
  padding: 8px 16px;
  font-size: 11px;
  color: var(--danger);
  border-top: 1px solid var(--line);
}
.search-spinner {
  width: 13px;
  height: 13px;
  border: 1.5px solid var(--line);
  border-top-color: var(--accent);
  border-radius: 50%;
  animation: command-spin 0.65s linear infinite;
}
.spacer {
  flex: 1;
}
@keyframes command-spin {
  to {
    transform: rotate(360deg);
  }
}
@media (max-width: 650px) {
  .palette {
    width: calc(100vw - 28px);
  }
  .tab-cue {
    display: none;
  }
  .row-actions button:not(.open-action) > span {
    display: none;
  }
  .row-meta {
    max-width: 40%;
  }
  .action-feedback {
    max-width: 100px;
  }
}
@media (prefers-reduced-motion: reduce) {
  .search-spinner {
    animation: none;
    border-top-color: var(--accent);
  }
}
</style>
