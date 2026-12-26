<script setup lang="ts">
import { computed, ref, nextTick, onMounted, onBeforeUnmount, watch } from "vue";
import { search } from "../../lib/search";
import { settings } from "../../stores/settings";
import { locale } from "../../i18n/i18n";
import { allTools, getTool, searchIndex } from "../../tools/registry";
import { collections, featured } from "../../tools/catalog";
import { lang } from "../store";
import { prefs } from "../preferences";
import Icon from "../Icon.vue";
import ToolGlyph from "./ToolGlyph.vue";

const short: Record<string, string> = {
  "dev.json-format": "Format JSON",
  "dev.cron": "Cron",
  "dev.env": "Env Diff",
  "file.folder-diff": "Folders",
  "data.clean": "Clean Table",
  "text.batch": "Batch Text",
  "dev.timestamp": "Timestamp",
  "data.json-query": "Query JSON",
  "dev.cidr": "IP Subnets",
  "dev.log-viewer": "Logs",
  "text.list-compare": "List Diff",
  "dev.http-client": "HTTP",
  "dev.json-convert": "Convert JSON",
  "data.csv-editor": "CSV Editor",
  "data.convert": "Convert Data",
  "data.sql": "SQL Query",
  "office.md-to-word": "MD to Word",
  "office.invoice-reader": "Invoices",
  "office.invoice-layout": "Print invoices",
  "office.merge-sheets": "Merge sheets",
  "pdf.compress": "Reduce PDF",
  "text.markdown": "Markdown",
};
const currentStarters = computed(() => prefs.starters.filter((id) => getTool(id)));
const tabs = computed(() => [
  {
    id: "daily",
    label: lang("快捷启动", "Quick launch"),
    ids: currentStarters.value.length ? currentStarters.value : featured,
  },
  { id: "compare", label: lang("对比", "Compare"), ids: collections.compare },
  { id: "ops", label: lang("开发运维", "DevOps"), ids: collections.ops },
  { id: "tables", label: lang("数据", "Data"), ids: collections.tables },
  { id: "documents", label: lang("办公", "Office"), ids: collections.documents },
  { id: "favorites", label: lang("收藏", "Favorites"), ids: settings.favorites ?? [] },
]);
const active = computed(() => tabs.value.find((t) => t.id === prefs.shelf) ?? tabs.value[0]);
const items = computed(() => active.value.ids.flatMap((id) => getTool(id) ?? []).slice(0, 8));
const browse = computed(() =>
  active.value.id === "daily" ? "/workspace/tools" : "/workspace/tools?group=" + active.value.id,
);
const editor = ref<HTMLDialogElement>(),
  query = ref(""),
  draft = ref<string[]>([]);
const results = computed(() =>
  query.value.trim() ? search(searchIndex.value, query.value, { limit: 60 }) : allTools.value,
);
function edit() {
  query.value = "";
  draft.value = [...(currentStarters.value.length ? currentStarters.value : featured)];
  editor.value?.showModal();
}
function toggle(id: string) {
  if (draft.value.includes(id)) draft.value = draft.value.filter((v) => v !== id);
  else if (draft.value.length < 8) draft.value = [...draft.value, id];
}
function apply() {
  if (!draft.value.length) return;
  prefs.starters = [...draft.value];
  prefs.shelf = "daily";
  editor.value?.close();
}
const switches = ref<HTMLElement>(),
  underline = ref({ left: "0px", width: "0px" });
function locate() {
  const button = switches.value?.querySelector<HTMLButtonElement>('[aria-pressed="true"]');
  if (button) underline.value = { left: button.offsetLeft + "px", width: button.offsetWidth + "px" };
}
let observer: ResizeObserver | undefined;
onMounted(() => {
  locate();
  observer = new ResizeObserver(locate);
  if (switches.value) observer.observe(switches.value);
});
onBeforeUnmount(() => observer?.disconnect());
watch([active, locale], () => nextTick(locate));
function jump(e: KeyboardEvent) {
  if (!["ArrowRight", "ArrowLeft", "Home", "End"].includes(e.key)) return;
  e.preventDefault();
  const index = tabs.value.indexOf(active.value);
  const n = tabs.value.length;
  const next = e.key === "Home" ? 0 : e.key === "End" ? n - 1 : (index + (e.key === "ArrowLeft" ? -1 : 1) + n) % n;
  prefs.shelf = tabs.value[next].id;
  switches.value?.querySelectorAll("button")[next]?.focus();
}
</script>
<template>
  <section class="shelf wide" :aria-label="lang('快捷启动', 'Quick launch')">
    <div class="wb-between">
      <div class="switches" role="group" ref="switches" @keydown="jump" :aria-label="lang('工具分组', 'Tool groups')">
        <button v-for="tab in tabs" :key="tab.id" :aria-pressed="active.id === tab.id" @click="prefs.shelf = tab.id">
          <Icon v-if="tab.id === 'favorites'" name="star" :size="13" />{{ tab.label }}
        </button>
        <i class="underline" :style="underline" />
      </div>
      <span class="wb-grow" />
      <button
        v-if="active.id === 'daily'"
        class="wb-iconbtn edit"
        @click="edit"
        :title="lang('自定义快捷启动', 'Customize quick launch')"
      >
        <Icon name="sliders-horizontal" :size="14" />
      </button>
      <RouterLink class="more" :to="browse">
        {{ active.id === "daily" ? lang("全部工具", "All tools") : lang("查看全部", "View all")
        }}<Icon name="chevron-right" :size="15" />
      </RouterLink>
    </div>
    <div class="launch-grid" :key="active.id">
      <RouterLink
        v-for="(t, i) in items"
        :key="t.id"
        :to="'/tool/' + t.id"
        :title="[t.name[locale], t.description?.[locale]].filter(Boolean).join(' · ')"
        :style="{ '--i': i }"
      >
        <ToolGlyph :id="t.id" :size="50" solid />
        <span class="wb-clip">{{ locale === "en" ? (short[t.id] ?? t.name.en) : t.name[locale] }}</span>
      </RouterLink>
      <RouterLink v-if="active.id === 'favorites' && items.length < 8" to="/workspace/tools">
        <span class="add"><Icon name="plus" :size="21" /></span><span>{{ lang("添加收藏", "Add favorites") }}</span>
      </RouterLink>
    </div>
    <dialog
      ref="editor"
      class="edit-launch"
      @click.self="editor?.close()"
      :aria-label="lang('自定义快捷启动', 'Customize quick launch')"
    >
      <div class="editor-inner">
        <div class="wb-between">
          <h2>{{ lang("自定义快捷启动", "Customize quick launch") }}</h2>
          <small>{{ draft.length }} / 8</small>
          <button class="wb-iconbtn" @click="editor?.close()" :title="lang('取消', 'Cancel')"><Icon name="x" /></button>
        </div>
        <div class="draft">
          <TransitionGroup name="lineup">
            <button
              v-for="id in draft"
              :key="id"
              :title="lang('移出', 'Unpin') + ' · ' + getTool(id)?.name[locale]"
              @click="toggle(id)"
            >
              <ToolGlyph :id="id" :size="38" solid /><span><Icon name="x" :size="11" /></span>
            </button>
          </TransitionGroup>
        </div>
        <input
          type="search"
          autofocus
          v-model="query"
          :placeholder="lang('搜索工具', 'Search tools')"
          :aria-label="lang('搜索工具', 'Search tools')"
        />
        <div class="picker">
          <button
            v-for="tool in results"
            :key="tool.id"
            :aria-pressed="draft.includes(tool.id)"
            :disabled="!draft.includes(tool.id) && draft.length >= 8"
            @click="toggle(tool.id)"
          >
            <ToolGlyph :id="tool.id" :size="28" /><span class="wb-clip">{{ tool.name[locale] }}</span>
            <Icon :name="draft.includes(tool.id) ? 'check' : 'plus'" :size="15" />
          </button>
          <div v-if="!results.length" class="wb-empty">{{ lang("没有匹配的工具", "No matching tools") }}</div>
        </div>
        <div class="wb-row">
          <button class="btn" @click="draft = [...featured]">{{ lang("恢复推荐", "Use defaults") }}</button><span
            class="wb-grow"
          />
          <button class="btn" @click="editor?.close()">{{ lang("取消", "Cancel") }}</button>
          <button class="btn primary" :disabled="!draft.length" @click="apply">{{ lang("完成", "Done") }}</button>
        </div>
      </div>
    </dialog>
  </section>
</template>
<style scoped>
.shelf {
  grid-column: 1/-1;
  min-width: 0;
  border-bottom: 1px solid var(--line);
  padding-bottom: clamp(19px, 2vw, 31px);
}
.shelf .wb-between {
  gap: 9px;
}
.switches,
.more,
.switches button {
  display: flex;
  align-items: center;
  white-space: nowrap;
}
.switches {
  position: relative;
  gap: clamp(17px, 2vw, 33px);
  overflow: auto;
  scrollbar-width: none;
}
.switches button {
  height: 33px;
  padding-bottom: 6px;
  gap: 5px;
  font-size: 13.5px;
  color: var(--muted);
  border-radius: 0;
  font-weight: 490;
}
.switches button:focus-visible {
  outline-offset: -2px;
}
.switches button[aria-pressed="true"],
.switches button:hover {
  color: var(--text);
}
.switches button[aria-pressed="true"] {
  font-weight: 640;
}
.underline {
  position: absolute;
  bottom: 0;
  height: 2px;
  background: var(--brand);
  border-radius: 3px;
  transition:
    left 0.29s var(--ease),
    width 0.25s var(--ease);
}
.shelf .more {
  color: var(--muted);
  gap: 4px;
  font-size: 12.5px;
}
.shelf .more:hover {
  color: var(--accent);
}
.launch-grid {
  display: grid;
  grid-template-columns: repeat(8, minmax(0, 1fr));
  gap: clamp(6px, 1vw, 19px);
  margin: 17px -7px 0;
}
.launch-grid a {
  min-width: 0;
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  align-content: start;
  justify-items: center;
  gap: 11px;
  color: var(--wb-ink);
  padding: 9px 2px 8px;
  font-size: 12.5px;
  letter-spacing: 0.01em;
  font-weight: 510;
  border-radius: 13px;
}
.launch-grid .wb-clip {
  max-width: 100%;
  line-height: 1.5;
}
.launch-grid a:hover,
.launch-grid a:focus-visible {
  color: var(--text);
  background: var(--bg);
}
.add {
  border: 1px dashed var(--wb-edge);
  width: 50px;
  height: 50px;
  display: grid;
  place-items: center;
  border-radius: 14px;
  color: var(--muted);
}
@media (prefers-reduced-motion: no-preference) {
  .launch-grid a {
    animation: launch 0.24s var(--ease) backwards;
    animation-delay: calc(var(--i, 0) * 16ms);
  }
  .launch-grid :deep(.tool-glyph) {
    transition:
      transform 0.25s cubic-bezier(0.19, 0.81, 0.25, 1.3),
      box-shadow 0.2s var(--ease);
  }
  .launch-grid a:hover :deep(.tool-glyph) {
    transform: translateY(-4px) scale(1.065);
    box-shadow:
      0 5px 9px #29150714,
      inset 0 0 0 1px #5c45331c;
  }
  .launch-grid a:active :deep(.tool-glyph) {
    transform: scale(0.94);
  }
  .lineup-enter-active,
  .lineup-leave-active,
  .lineup-move {
    transition:
      transform 0.2s var(--ease),
      opacity 0.16s;
  }
  .lineup-enter-from,
  .lineup-leave-to {
    opacity: 0;
    transform: scale(0.65);
  }
  .lineup-leave-active {
    position: absolute;
  }
}
@keyframes launch {
  from {
    opacity: 0;
    transform: translateY(7px) scale(0.97);
  }
}
.edit-launch {
  width: min(550px, 90vw);
  max-height: 88vh;
  padding: 0;
  background: var(--panel);
  color: var(--text);
  box-shadow: var(--shadow-float);
  border: 1px solid var(--line);
  border-radius: 18px;
}
.edit-launch[open] {
  animation: open-sheet 0.2s var(--ease);
}
.edit-launch::backdrop {
  background: #15130e48;
  backdrop-filter: blur(6px);
}
.editor-inner {
  display: grid;
  gap: 14px;
  padding: 21px;
}
.editor-inner .wb-between small {
  margin-left: auto;
}
.draft {
  display: grid;
  grid-template-columns: repeat(8, minmax(0, 1fr));
  background: var(--bg);
  padding: 13px 9px;
  border-radius: 11px;
  height: 64px;
}
.draft button {
  position: relative;
  margin: auto;
}
.draft button > span:last-child {
  position: absolute;
  display: grid;
  place-items: center;
  right: -5px;
  top: -4px;
  border: 1px solid var(--line);
  background: var(--action);
  color: var(--action-ink);
  width: 16px;
  height: 16px;
  border-radius: 50%;
}
.picker {
  height: min(34vh, 310px);
  overflow: auto;
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  align-content: start;
  gap: 4px;
}
.picker button {
  display: flex;
  gap: 10px;
  align-items: center;
  padding: 8px;
  font-size: 13px;
}
.picker button:hover:not(:disabled),
.picker button[aria-pressed="true"] {
  background: var(--soft);
  color: var(--text);
}
.picker button:disabled {
  opacity: 0.5;
}
.picker button > .wb-icon {
  margin-left: auto;
  color: var(--muted);
}
.picker button[aria-pressed="true"] > .wb-icon {
  color: var(--accent);
}
@media (max-width: 1130px) {
  .launch-grid {
    gap: 3px;
  }
  .launch-grid a {
    font-size: 12px;
  }
  .launch-grid .wb-clip {
    white-space: normal;
    text-align: center;
    overflow-wrap: anywhere;
  }
}
@media (max-height: 710px) {
  .launch-grid {
    margin-top: 8px;
  }
  .launch-grid a {
    gap: 8px;
    padding-block: 6px;
  }
  .shelf {
    padding-bottom: 14px;
  }
  .launch-grid :deep(.tool-glyph) {
    width: 42px;
    height: 42px;
  }
}
@media (max-width: 860px) {
  .launch-grid {
    grid-template-columns: repeat(4, minmax(0, 1fr));
  }
}
</style>
