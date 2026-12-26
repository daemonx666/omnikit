<script setup lang="ts">
import { computed, ref, watch, nextTick } from "vue";
import { useToolI18n } from "../../toolkit/i18n";
import { destination } from "../../../workbench/tools/openFiles";
import { copyText } from "../../toolkit/clipboard";
import Icon from "../../../workbench/Icon.vue";
import { counts, filterRows, readableSize, report, type FolderRow, type Comparison, type Scope } from "./folders";
import messages from "./messages";
const props = defineProps<{ result: Comparison; native: boolean; ignoreCommon: boolean }>();
const emit = defineEmits<{
  inspect: [row: FolderRow, target: string];
  reveal: [row: FolderRow, side: 0 | 1];
  failure: [];
}>();
const { t } = useToolI18n(messages);
const filters: Scope[] = ["different", "changed", "added", "removed", "same", "skipped", "all"];
const totals = computed(() => counts(props.result.rows));
const scope = ref<Scope>("different"),
  find = ref(""),
  page = ref(0),
  current = ref(0);
const grid = ref<HTMLDivElement>();
const list = computed(() => filterRows(props.result.rows, scope.value, find.value));
const perPage = 100;
const slice = computed(() => list.value.slice(page.value * perPage, (page.value + 1) * perPage));
const count = computed(() => list.value.length);
const copied = ref("");
function dir(path: string) {
  return path.slice(0, path.lastIndexOf("/") + 1);
}
function tail(path: string) {
  return path.slice(path.lastIndexOf("/") + 1);
}
function target(row: FolderRow) {
  if (row.status === "skipped") return null;
  const single = row.status === "added" || row.status === "removed";
  let tool = destination([row.path, row.path]);
  if (single) {
    // An absent side can be represented as an empty document for text only.
    if (tool === "data.table-diff" && !row.path.toLowerCase().endsWith(".xlsx")) tool = "text.diff";
    if (tool !== "text.diff") return null;
  }
  if (!tool) return null;
  const name =
    tool === "image.compare" ? "image" : tool === "data.table-diff" ? "table" : tool === "dev.env" ? "env" : "text";
  const limit =
    tool === "image.compare" || row.path.toLowerCase().endsWith(".xlsx")
      ? 16 * 1024 * 1024
      : tool === "data.table-diff"
        ? 5_000_000
        : 2 * 1024 * 1024;
  const over = Math.max(row.leftSize, row.rightSize) > limit;
  if (!props.native && row.path.toLowerCase().endsWith(".xlsx")) return null;
  return { tool, label: t(name), over };
}
const rows = computed(() => slice.value.map((row) => ({ row, action: target(row) })));
function icon(path: string) {
  const ext = path.toLowerCase().split(".").pop();
  if (["csv", "tsv", "xlsx"].includes(ext || "")) return "sheet";
  if (["json", "yaml", "yml", "toml", "env", "xml"].includes(ext || "")) return "braces";
  if (["png", "jpeg", "jpg", "webp"].includes(ext || "")) return "image";
  return "file-text";
}
function focusAt(i: number, focus = true) {
  if (!count.value) return;
  const index = Math.min(Math.max(0, i), count.value - 1);
  page.value = Math.floor(index / perPage);
  current.value = index % perPage;
  if (focus)
    nextTick(() => {
      const el = grid.value?.querySelector<HTMLElement>(".focus-row");
      if (el) {
        el.focus({ preventScroll: true });
        el.scrollIntoView({ block: "nearest" });
      }
    });
}
watch(list, () => {
  page.value = 0;
  current.value = 0;
  if (grid.value) grid.value.scrollTop = 0;
  copied.value = "";
});
watch(
  () => props.result,
  () => {
    scope.value = totals.value.different ? "different" : totals.value.skipped ? "skipped" : "all";
    find.value = "";
  },
  { immediate: true },
);
function reset() {
  scope.value = "all";
  find.value = "";
}
function key(e: KeyboardEvent) {
  if (e.metaKey || e.ctrlKey || e.altKey || e.shiftKey || (e.target as HTMLElement)?.tagName === "BUTTON") return;
  if (e.key === "ArrowDown" || e.key === "ArrowUp" || e.key === "Home" || e.key === "End") {
    e.preventDefault();
    focusAt(
      e.key === "Home"
        ? 0
        : e.key === "End"
          ? count.value - 1
          : page.value * perPage + current.value + (e.key === "ArrowDown" ? 1 : -1),
    );
  }
}
function inspect(row: FolderRow) {
  const act = target(row);
  if (act && !act.over) emit("inspect", row, act.tool);
}
async function copy(path: string) {
  try {
    await copyText(path);
    copied.value = path;
  } catch {
    emit("failure");
  }
}
defineExpose({ count, asJSON: () => report(list.value, props.ignoreCommon) });
</script>
<template>
  <section class="collection" :aria-label="t('title')">
    <div class="sorts">
      <div class="options" role="group" :aria-label="t('state')">
        <template v-for="f in filters" :key="f">
          <button v-if="f !== 'skipped' || totals[f]" :aria-pressed="scope === f" :class="f" @click="scope = f">
            {{ t(f) }}<strong>{{ totals[f] }}</strong>
          </button>
        </template>
      </div>
      <label class="search"
        ><Icon name="search" :size="14" /><input
          v-model="find"
          type="search"
          :placeholder="t('search')"
          :aria-label="t('search')"
          spellcheck="false"
          @keydown.esc="find = ''"
      /></label>
    </div>
    <div v-if="totals.skipped && scope !== 'skipped'" class="incomplete">
      <Icon name="circle-alert" :size="14" />{{ t("incomplete", { n: totals.skipped }) }}
      <button
        @click="
          scope = 'skipped';
          find = '';
        "
      >
        {{ t("more") }}
      </button>
    </div>
    <div ref="grid" class="scroll" @keydown="key">
      <table v-if="count">
        <colgroup>
          <col class="state-col" />
          <col />
          <col class="size-col" />
          <col class="size-col" />
          <col class="action-col" />
        </colgroup>
        <thead>
          <tr>
            <th>{{ t("state") }}</th>
            <th>{{ t("path") }}</th>
            <th class="size">{{ t("before") }}</th>
            <th class="size">{{ t("after") }}</th>
            <th class="actions">{{ t("action") }}</th>
          </tr>
        </thead>
        <tbody>
          <tr
            v-for="({ row, action }, i) of rows"
            :key="row.path"
            :tabindex="current === i ? 0 : -1"
            :class="[row.status, { 'focus-row': current === i, can: action && !action.over }]"
            @click="current = i"
            @focus="current = i"
            @dblclick.self="inspect(row)"
            @keydown.enter.self.prevent="inspect(row)"
          >
            <td>
              <span class="state"><i />{{ t(row.status) }}</span>
            </td>
            <td>
              <div class="path">
                <Icon :name="icon(row.path)" :size="17" />
                <button class="file" :title="row.path" :disabled="!action || action.over" @click.stop="inspect(row)">
                  <span v-if="dir(row.path)" class="parent">{{ dir(row.path) }}</span><b>{{ tail(row.path) }}</b>
                </button>
                <button
                  class="mini copy"
                  :title="copied === row.path ? t('done') : t('copy')"
                  :aria-label="t('copy') + ' ' + row.path"
                  @click="copy(row.path)"
                  @dblclick.stop
                >
                  <Icon :name="copied === row.path ? 'check' : 'clipboard-copy'" :size="13" />
                </button>
              </div>
              <small v-if="row.reason">{{ t(row.reason) }}</small>
            </td>
            <td class="size">{{ readableSize(row.leftSize) }}</td>
            <td class="size">{{ readableSize(row.rightSize) }}</td>
            <td class="actions">
              <div>
                <button
                  v-if="action"
                  class="inspect"
                  :disabled="action.over"
                  :title="action.over ? t('tooBig') : action.label"
                  @click.stop="inspect(row)"
                >
                  {{ t(row.status === "added" || row.status === "removed" ? "open" : "review") }}
                  <Icon name="chevron-right" :size="13" />
                </button>
                <button
                  v-if="native && row.status !== 'skipped' && row.leftSize >= 0"
                  class="mini"
                  :title="t('revealLeft')"
                  :aria-label="t('revealLeft')"
                  @dblclick.stop
                  @click="emit('reveal', row, 0)"
                >
                  <Icon name="folder" :size="14" />
                </button>
                <button
                  v-if="native && row.status !== 'skipped' && row.rightSize >= 0"
                  class="mini"
                  :title="t('revealRight')"
                  :aria-label="t('revealRight')"
                  @dblclick.stop
                  @click="emit('reveal', row, 1)"
                >
                  <Icon name="folder-open" :size="14" />
                </button>
                <span v-if="!action && (!native || row.status === 'skipped')" aria-hidden="true">—</span>
              </div>
            </td>
          </tr>
        </tbody>
      </table>
      <div v-else class="no-result">
        <Icon name="folder-open" :size="27" /><b>{{ !totals.all ? t("none") : t("noHits") }}</b>
        <button v-if="totals.all" class="btn" @click="reset">{{ t("reset") }}</button><small v-else>{{
          t("emptyNote")
        }}</small>
      </div>
    </div>
    <footer>
      <span>{{ t("items", { n: totals.all }) }}</span><span>{{ t("size", { size: readableSize(result.bytesRead) }) }}</span>
      <span v-if="!totals.different && !totals.skipped && totals.all" class="match"
        ><Icon name="circle-check-big" :size="13" />{{ t("unchanged") }}</span
      >
      <span class="spacer" />
      <span v-if="count" class="page">{{ page * perPage + 1 }}–{{ page * perPage + slice.length }} / {{ count }}</span>
      <template v-if="count > perPage">
        <button class="mini" @click="focusAt((page - 1) * perPage)" :disabled="page === 0" :aria-label="t('prev')">
          <Icon name="chevron-left" :size="15" />
        </button>
        <button
          class="mini"
          @click="focusAt((page + 1) * perPage)"
          :disabled="(page + 1) * perPage >= count"
          :aria-label="t('next')"
        >
          <Icon name="chevron-right" :size="15" />
        </button>
      </template>
    </footer>
  </section>
</template>
<style scoped src="./results.css"></style>
