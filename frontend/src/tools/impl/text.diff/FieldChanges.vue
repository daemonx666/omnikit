<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, ref, watch } from "vue";
import { lang } from "../../../workbench/store";
import Icon from "../../../workbench/Icon.vue";
import { copyText } from "../../toolkit/clipboard";
import { useToolI18n } from "../../toolkit/i18n";
import messages from "./messages";
import { fieldAdoptionRules, type FieldTarget, type FieldAdoptionCode } from "./fieldAdoption";
import type { FieldChange } from "./fields";
import { filterFields, fieldCounts, fieldReport, type FieldFilter } from "./fieldReport";

const props = defineProps<{
  rows: FieldChange[];
  inputsVisible: boolean;
  pending: boolean;
  canAdopt: boolean;
  applying: boolean;
}>();
const emit = defineEmits<{
  toggle: [];
  failure: [];
  adopt: [row: FieldChange, target: FieldTarget];
  blocked: [code: FieldAdoptionCode];
}>();
const { t } = useToolI18n(messages);
const panel = ref<HTMLElement>();
const rules = computed(() => fieldAdoptionRules(props.rows));
let focusAfter: FieldTarget | undefined;
const pageSize = 100;
const search = ref("");
const filter = ref<FieldFilter>("all");
const page = ref(0);
const marked = ref(-1);
const expanded = ref(-1);
const body = ref<HTMLElement>();
const copied = ref("");
let clearTimer: ReturnType<typeof setTimeout> | undefined;
const labels = computed(() => ({
  all: lang("全部", "All"),
  change: lang("修改", "Modified"),
  add: lang("新增", "Added"),
  remove: lang("删除", "Removed"),
}));
const counts = computed(() => fieldCounts(props.rows));
const filtered = computed(() => filterFields(props.rows, filter.value, search.value));
const count = computed(() => filtered.value.length);
const slice = computed(() => filtered.value.slice(page.value * pageSize, (page.value + 1) * pageSize));
const keys = ["path", "before", "after"] as const;
const titles = computed(() => ({
  path: lang("字段路径", "Field path"),
  before: lang("原值", "Before"),
  after: lang("新值", "After"),
}));
const copyNames = computed(() => ({
  path: lang("复制路径", "Copy path"),
  before: lang("复制原值", "Copy previous value"),
  after: lang("复制新值", "Copy new value"),
}));
const symbols = { add: "+", remove: "−", change: "↔" };
function reset() {
  search.value = "";
  filter.value = "all";
}
function toPage(index: number) {
  page.value = index;
  expanded.value = marked.value = -1;
  if (body.value) body.value.scrollTop = 0;
}
watch([filter, search], () => {
  toPage(0);
  copied.value = "";
});
watch(
  () => props.rows,
  () => {
    page.value = Math.min(page.value, Math.max(0, Math.ceil(count.value / pageSize) - 1));
    marked.value = Math.min(marked.value, slice.value.length - 1);
    expanded.value = -1;
    copied.value = "";
  },
);
watch(
  () => props.pending,
  (pending) => {
    if (pending || !focusAfter) return;
    const target = focusAfter;
    focusAfter = undefined;
    nextTick(() => {
      const active = document.activeElement;
      if (active && active !== document.body && !panel.value?.contains(active)) return;
      const row = Math.max(0, marked.value);
      panel.value
        ?.querySelector<HTMLElement>(`[data-adopt-row="${row}"][data-adopt-target="${target}"]`)
        ?.focus({ preventScroll: true });
    });
  },
);
function reason(row: FieldChange, target: FieldTarget) {
  return rules.value.get(row.path)?.[target];
}
function adoptionTitle(row: FieldChange, target: FieldTarget) {
  const blocked = reason(row, target);
  if (blocked)
    return (
      t(target === "new" ? "fieldUseLeft" : "fieldUseRight") +
      " · " +
      t(blocked === "arrayGap" ? "fieldArrayGap" : "fieldArrayShift")
    );
  if (target === "new" && row.before === undefined) return t("fieldRemoveRight");
  if (target === "old" && row.after === undefined) return t("fieldRemoveLeft");
  return t(target === "new" ? "fieldUseLeft" : "fieldUseRight");
}
function adopt(row: FieldChange, target: FieldTarget, index: number) {
  if (props.pending || !props.canAdopt) return;
  const blocked = reason(row, target);
  if (blocked) {
    emit("blocked", blocked);
    return;
  }
  marked.value = index;
  focusAfter = target;
  emit("adopt", row, target);
}
function navigate(delta: number) {
  if (!count.value || props.pending) return;
  const current = page.value * pageSize + marked.value;
  const next =
    marked.value === -1
      ? delta > 0
        ? page.value * pageSize
        : page.value * pageSize + slice.value.length - 1
      : (current + delta + count.value) % count.value;
  if (Math.floor(next / pageSize) !== page.value) toPage(Math.floor(next / pageSize));
  marked.value = next % pageSize;
  nextTick(() => body.value?.querySelector(".marked")?.scrollIntoView({ block: "center", inline: "nearest" }));
}
function preview(value: string, open: boolean) {
  if (open || value.length <= 160) return value;
  return value.slice(0, 96) + "…" + value.slice(-48);
}
async function copy(value: string, id: string) {
  if (props.pending) return;
  try {
    await copyText(value);
    clearTimeout(clearTimer);
    copied.value = id;
    clearTimer = setTimeout(() => {
      copied.value = "";
    }, 1500);
  } catch {
    emit("failure");
  }
}
onBeforeUnmount(() => clearTimeout(clearTimer));
defineExpose({ count, navigate, report: () => fieldReport(filtered.value) });
</script>

<template>
  <section ref="panel" class="field-pane pane" :aria-busy="pending" :aria-label="lang('字段变更', 'Field changes')">
    <div class="filters">
      <div class="types">
        <button v-for="(label, key) in labels" :key="key" :class="key" :aria-pressed="filter === key" @click="filter = key">
          {{ label }} <b>{{ counts[key] }}</b>
        </button>
      </div>
      <label class="find">
        <Icon name="search" :size="14" />
        <input
          type="search"
          :aria-label="lang('筛选字段路径', 'Filter paths')"
          :placeholder="lang('筛选字段路径', 'Filter paths')"
          spellcheck="false"
          v-model="search"
          @keydown.esc.stop="search = ''"
        />
      </label>
      <button
        class="fold"
        :aria-label="inputsVisible ? lang('收起编辑器', 'Hide editors') : lang('展开编辑器', 'Show editors')"
        :title="inputsVisible ? lang('收起编辑器', 'Hide editors') : lang('展开编辑器', 'Show editors')"
        :aria-expanded="inputsVisible"
        @click="emit('toggle')"
      >
        <Icon :name="inputsVisible ? 'shrink' : 'expand'" :size="14" />
      </button>
    </div>
    <div v-if="props.rows.length === 0" class="quiet" role="status">
      <Icon name="circle-check-big" :size="21" />{{ lang("JSON 结构一致", "JSON structures match") }}
    </div>
    <div v-else-if="!count" class="quiet" role="status">
      {{ lang("没有匹配的字段", "No matching fields")
      }}<button @click="reset">{{ lang("清除筛选", "Clear filters") }}</button>
    </div>
    <div v-else ref="body" class="field-scroll">
      <table>
        <colgroup>
          <col class="state-col" />
          <col style="width: 38%" />
          <col />
          <col />
        </colgroup>
        <thead>
          <tr>
            <th>{{ lang("变更", "Change") }}</th>
            <th v-for="key in keys" :key="key">{{ titles[key] }}</th>
          </tr>
        </thead>
        <tbody>
          <tr
            v-for="(row, i) of slice"
            :key="row.path"
            :class="[row.kind, { marked: i === marked, open: i === expanded }]"
            @click="marked = i"
          >
            <td>
              <button
                class="state"
                :aria-expanded="expanded === i"
                :title="expanded === i ? lang('收起该行', 'Collapse row') : lang('查看完整内容', 'Show full values')"
                @click="expanded = expanded === i ? -1 : i"
              >
                <Icon name="chevron-right" :size="12" /><b>{{ symbols[row.kind] }}</b
                >{{ labels[row.kind] }}
              </button>
            </td>
            <td v-for="key of keys" :key="key" :class="key">
              <div class="field-cell">
                <span v-if="row[key] === undefined" class="absent">{{ lang("不存在", "Absent") }}</span>
                <button
                  v-else
                  class="value"
                  :title="copyNames[key]"
                  :aria-label="copyNames[key] + ' ' + preview(row[key]!, false)"
                  @click="copy(row[key]!, key + i)"
                >
                  <span>{{ preview(row[key]!, expanded === i) }}</span>
                  <Icon v-if="copied === key + i" class="copied" name="check" :size="14" />
                  <Icon v-else class="action" name="clipboard-copy" :size="13" />
                </button>
                <button
                  v-if="key !== 'path'"
                  class="adopt-field"
                  :class="{ blocked: reason(row, key === 'before' ? 'new' : 'old') }"
                  :disabled="!canAdopt || pending"
                  :aria-disabled="!!reason(row, key === 'before' ? 'new' : 'old')"
                  :title="adoptionTitle(row, key === 'before' ? 'new' : 'old')"
                  :aria-label="adoptionTitle(row, key === 'before' ? 'new' : 'old') + ' · ' + preview(row.path, false)"
                  :data-adopt-row="i"
                  :data-adopt-target="key === 'before' ? 'new' : 'old'"
                  @click.stop="adopt(row, key === 'before' ? 'new' : 'old', i)"
                >
                  <Icon name="arrow-right" :class="{ reverse: key === 'after' }" :size="13" />
                </button>
              </div>
            </td>
          </tr>
        </tbody>
      </table>
    </div>
    <div class="pager" v-if="count > pageSize">
      <span>{{ page * pageSize + 1 }}–{{ page * pageSize + slice.length }} / {{ count }}</span>
      <button :disabled="!page" :aria-label="lang('上一页', 'Previous page')" @click="toPage(page - 1)">
        <Icon name="chevron-left" :size="14" />
      </button>
      <button :disabled="(page + 1) * pageSize >= count" :aria-label="lang('下一页', 'Next page')" @click="toPage(page + 1)">
        <Icon name="chevron-right" :size="14" />
      </button>
    </div>
    <span class="sr" role="status">{{ applying ? t("fieldApplying") : copied ? lang("已复制", "Copied") : "" }}</span>
  </section>
</template>
<style scoped>
.field-pane {
  flex: 1;
  min-height: 175px;
  display: flex;
  flex-direction: column;
  border-radius: 11px;
  overflow: hidden;
  background: var(--panel);
  font-size: 12px;
  container-type: inline-size;
}
.filters,
.types,
.find,
.fold,
.quiet,
.pager,
.pager button,
.state,
.value,
.types button {
  display: flex;
  align-items: center;
}
.field-pane[aria-busy="true"] .field-scroll {
  opacity: 0.5;
}
.filters {
  padding: 7px 9px;
  gap: 9px;
  background: color-mix(in srgb, var(--soft) 25%, var(--panel));
  border-bottom: 1px solid var(--line);
  flex-wrap: wrap;
}
.types {
  gap: 3px;
}
.field-pane button {
  border: none;
  background: transparent;
  color: inherit;
  cursor: pointer;
  border-radius: 6px;
}
.types button,
.fold,
.pager button {
  justify-content: center;
  height: 28px;
  gap: 6px;
  padding: 0 9px;
  color: var(--muted);
  font-size: 11px;
  font-weight: 550;
  white-space: nowrap;
}
.types b {
  font: 11px var(--mono);
  font-weight: 600;
}
.types button:hover,
.fold:hover,
.pager button:enabled:hover,
.value:hover,
.state:hover {
  background: var(--soft);
  color: var(--text);
}
.types button[aria-pressed="true"] {
  background: var(--soft);
  color: var(--text);
  box-shadow: inset 0 0 0 1px color-mix(in srgb, var(--line) 75%, transparent);
}
.types .change b,
.change .state {
  color: var(--accent);
}
.types .remove b,
.remove .state {
  color: var(--danger);
}
.types .add b,
.add .state,
.quiet > .wb-icon,
.copied {
  color: var(--ok);
}
.find {
  margin-left: auto;
  flex: 0 1 202px;
  min-width: 108px;
  gap: 6px;
  padding: 0 9px;
  min-height: 28px;
  background: var(--panel);
  border: 1px solid var(--line);
  border-radius: 7px;
  color: var(--muted);
}
.find:focus-within {
  border-color: var(--accent);
}
.find input {
  background: transparent;
  min-width: 0;
  outline: 0;
  box-shadow: none;
  font-size: 11px;
  width: 100%;
  color: var(--text);
  padding: 0;
  border: none;
}
.fold {
  width: 28px;
  flex: none;
  padding: 0;
}
.quiet {
  flex: 1;
  justify-content: center;
  gap: 10px;
  color: var(--muted);
}
.quiet button {
  color: var(--accent);
  padding: 6px;
}
.field-scroll {
  min-height: 0;
  flex: 1;
  overflow: auto;
  scrollbar-width: thin;
  scroll-padding-top: 34px;
}
table {
  font-size: 12px;
  width: 100%;
  table-layout: fixed;
  border-collapse: separate;
  border-spacing: 0;
  text-align: left;
}
th {
  position: sticky;
  top: 0;
  z-index: 1;
  background: var(--panel);
  border-bottom: 1px solid var(--line);
  padding: 9px 13px;
  color: var(--muted);
  font-size: 11px;
  font-weight: 500;
  text-align: left;
}
.state-col {
  width: 110px;
}
td {
  padding: 4px 6px;
  vertical-align: top;
  border-bottom: 1px solid color-mix(in srgb, var(--line) 70%, transparent);
}
td.before,
td.after,
th:nth-child(n + 3) {
  border-left: 1px solid color-mix(in srgb, var(--line) 70%, transparent);
}
.marked td {
  background-color: color-mix(in srgb, var(--accent) 4%, transparent);
}
.marked td:first-child {
  box-shadow: inset 2px 0 var(--accent);
}
.change td.before,
.remove td.before {
  background: var(--diff-remove-fill);
}
.change td.after,
.add td.after {
  background: var(--diff-add-fill);
}
td .state {
  gap: 5px;
  font-size: 11px;
  padding: 0 5px;
  height: 30px;
  white-space: nowrap;
}
.state b {
  font: 13px var(--mono);
  font-weight: 600;
}
.state .wb-icon {
  transition: transform 145ms var(--ease);
  color: var(--muted);
}
.open .state .wb-icon {
  transform: rotate(90deg);
}
td .value {
  font: 12px/1.6 var(--mono);
  padding: 5px 7px;
  gap: 6px;
  min-height: 30px;
  width: 100%;
  text-align: left;
  justify-content: space-between;
}
.value span {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: pre;
  min-width: 0;
}
td.path .value {
  font-weight: 550;
}
.open .value span {
  white-space: pre-wrap;
  overflow-wrap: anywhere;
  max-height: 38vh;
  overflow: auto;
}
td .value:hover,
.value:focus-visible {
  background: color-mix(in srgb, var(--text) 5%, transparent);
}
.field-cell {
  display: flex;
  align-items: flex-start;
  gap: 2px;
  min-width: 0;
}
.field-cell .value {
  min-width: 0;
  flex: 1;
}
.field-cell .absent {
  flex: 1;
}
.field-pane .adopt-field {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  flex: 0 0 25px;
  height: 26px;
  margin-top: 2px;
  padding: 0;
  color: var(--accent);
  background: var(--panel);
  box-shadow: inset 0 0 0 1px var(--line);
  opacity: 0;
  transition:
    opacity 130ms,
    background-color 130ms;
}
.adopt-field .reverse {
  transform: rotate(180deg);
}
tr:hover .adopt-field,
tr:focus-within .adopt-field,
tr.marked .adopt-field {
  opacity: 1;
}
.field-pane .adopt-field:enabled:hover {
  background: var(--accent-soft);
  box-shadow: inset 0 0 0 1px var(--accent);
}
.field-pane .adopt-field.blocked {
  color: var(--muted);
  cursor: not-allowed;
}
.field-pane .adopt-field.blocked:enabled:hover {
  background: var(--soft);
  box-shadow: inset 0 0 0 1px var(--line);
}
.field-pane .adopt-field:disabled {
  cursor: default;
  color: var(--muted);
}
.adopt-field:focus-visible {
  opacity: 1;
  outline: 2px solid var(--accent);
  outline-offset: 1px;
}
.action {
  opacity: 0;
}
.value:hover .action,
.value:focus-visible .action {
  opacity: 0.7;
}
.absent {
  font-size: 11px;
  color: var(--muted);
  display: inline-block;
  padding: 7px;
}
.pager {
  padding: 2px 10px;
  border-top: 1px solid var(--line);
  gap: 6px;
  font: 11px var(--mono);
  color: var(--muted);
  justify-content: flex-end;
}
.pager button:disabled {
  opacity: 0.4;
  cursor: default;
}
.sr {
  height: 1px;
  width: 1px;
  position: absolute;
  overflow: hidden;
  clip-path: inset(50%);
}
@container (max-width:710px) {
  .types button {
    padding: 0 6px;
    gap: 4px;
  }
  .find {
    flex: 1;
  }
  .filters {
    gap: 5px;
  }
  .state-col {
    width: 96px;
  }
  td .value {
    font-size: 11px;
  }
  .value .action {
    display: none;
  }
}
@media (prefers-reduced-motion: reduce) {
  .state .wb-icon,
  .adopt-field {
    transition: none;
  }
}
@media (hover: none) {
  .field-pane .adopt-field {
    opacity: 1;
  }
}
</style>
