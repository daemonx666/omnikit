<script setup lang="ts">
import { computed, onBeforeUnmount, ref, shallowRef, watch } from "vue";
import { useToolI18n } from "../../toolkit/i18n";
import { usePersisted } from "../../toolkit/persisted";
import { copyText } from "../../toolkit/clipboard";
import { takePendingInput } from "../../../stores/handoff";
import messages from "./messages";
import {
  computeDiff,
  foldRows,
  inlineRows,
  inlineSpans,
  sideRows,
  sideSpans,
  unifiedPatch,
  type DiffMode,
  type DiffResult,
  type Folded,
  type InlineRow,
  type SideRow,
} from "./diff";

const ID = "text.diff";
const { t } = useToolI18n(messages);

const a = ref(takePendingInput(ID) ?? "");
const b = ref("");
const mode = usePersisted<DiffMode>(ID, "mode", "lines");
const view = usePersisted<"side" | "inline">(ID, "view", "side");
const ignoreWhitespace = usePersisted(ID, "ignoreWhitespace", false);
const ignoreCase = usePersisted(ID, "ignoreCase", false);
const collapse = usePersisted(ID, "collapse", true);
const showInputs = ref(true);

const result = shallowRef<DiffResult | null>(null);
const computing = ref(false);
let timer: ReturnType<typeof setTimeout> | undefined;

function run() {
  if (!a.value && !b.value) {
    result.value = null;
    computing.value = false;
    return;
  }
  result.value = computeDiff(a.value, b.value, {
    mode: mode.value,
    ignoreWhitespace: ignoreWhitespace.value,
    ignoreCase: ignoreCase.value,
  });
  expanded.value = new Set();
  limit.value = PAGE;
  computing.value = false;
}
// Small inputs are compared at once; large ones are debounced so typing and pasting stay smooth.
watch(
  [a, b, mode, ignoreWhitespace, ignoreCase],
  () => {
    clearTimeout(timer);
    const size = a.value.length + b.value.length;
    if (size < 20000) return run();
    computing.value = true;
    timer = setTimeout(run, size > 400000 ? 600 : 300);
  },
  { immediate: true },
);
onBeforeUnmount(() => clearTimeout(timer));

const PAGE = 1500;
const limit = ref(PAGE);
const expanded = ref(new Set<number>());

const isLine = computed(() => result.value?.mode === "lines");
const sideItems = computed<Folded<SideRow>[]>(() => {
  if (!result.value || !isLine.value || view.value !== "side") return [];
  const rows = sideRows(result.value.segments);
  return collapse.value ? foldRows(rows) : rows.map((row) => ({ fold: false as const, row }));
});
const inlineItems = computed<Folded<InlineRow>[]>(() => {
  if (!result.value || !isLine.value || view.value !== "inline") return [];
  const rows = inlineRows(result.value.segments);
  return collapse.value ? foldRows(rows) : rows.map((row) => ({ fold: false as const, row }));
});
const spans = computed(() => {
  if (!result.value || isLine.value) return null;
  return view.value === "side" ? sideSpans(result.value.segments) : { inline: inlineSpans(result.value.segments) };
});

// Flatten folds that the user expanded, then cut at `limit` rows.
function visible<T>(items: Folded<T>[]): { items: Folded<T>[]; more: number } {
  const out: Folded<T>[] = [];
  let n = 0;
  let more = 0;
  for (const it of items) {
    const rows = it.fold && expanded.value.has(it.id) ? it.rows.map((row) => ({ fold: false as const, row })) : [it];
    for (const r of rows) {
      if (n >= limit.value) more++;
      else {
        out.push(r);
        n++;
      }
    }
  }
  return { items: out, more };
}
const sideView = computed(() => visible(sideItems.value));
const inlineView = computed(() => visible(inlineItems.value));
const more = computed(() => (view.value === "side" ? sideView.value.more : inlineView.value.more));

const summary = computed(() => {
  const r = result.value;
  if (!r || r.identical) return "";
  const key = r.mode === "lines" ? "summaryLines" : r.mode === "words" ? "summaryWords" : "summaryChars";
  return t(key, { added: r.added, removed: r.removed });
});
const note = computed(() => (result.value?.timedOut ? t("timedOut") : result.value?.fellBack ? t("fellBack") : ""));

const patchCopied = ref(false);
async function copyPatch() {
  let r = result.value;
  if (!r) return;
  if (r.mode !== "lines") r = computeDiff(a.value, b.value, { mode: "lines", ignoreWhitespace: ignoreWhitespace.value, ignoreCase: ignoreCase.value });
  const patch = unifiedPatch(r.segments);
  if (!patch) return;
  await copyText(patch);
  patchCopied.value = true;
  setTimeout(() => (patchCopied.value = false), 1200);
}
function swapSides() {
  [a.value, b.value] = [b.value, a.value];
}
function loadSample() {
  a.value = t("sampleA");
  b.value = t("sampleB");
}
const MODES: { v: DiffMode; k: "modeLines" | "modeWords" | "modeChars" }[] = [
  { v: "lines", k: "modeLines" },
  { v: "words", k: "modeWords" },
  { v: "chars", k: "modeChars" },
];
</script>

<template>
  <div class="tool-page">
    <div class="opts-row">
      <div class="seg">
        <button v-for="m in MODES" :key="m.v" :class="{ on: mode === m.v }" @click="mode = m.v">{{ t(m.k) }}</button>
      </div>
      <div class="seg">
        <button :class="{ on: view === 'side' }" @click="view = 'side'">{{ t("viewSide") }}</button>
        <button :class="{ on: view === 'inline' }" @click="view = 'inline'">{{ t("viewInline") }}</button>
      </div>
      <label class="check"><input v-model="ignoreWhitespace" type="checkbox" /> {{ t("ignoreWhitespace") }}</label>
      <label class="check"><input v-model="ignoreCase" type="checkbox" /> {{ t("ignoreCase") }}</label>
      <label v-if="mode === 'lines'" class="check"><input v-model="collapse" type="checkbox" /> {{ t("collapse") }}</label>
      <span class="spacer" />
      <span v-if="computing" class="muted">{{ t("computing") }}</span>
      <span v-else-if="result && result.identical" class="ok">{{ t("identical") }}</span>
      <span v-else-if="summary" class="summary">{{ summary }}</span>
      <button class="btn" :disabled="!result || result.identical" @click="copyPatch">
        {{ patchCopied ? t("patchCopied") : t("copyPatch") }}
      </button>
    </div>

    <div v-show="showInputs" class="inputs">
      <div class="pane">
        <div class="pane-head">
          {{ t("original") }}<span class="spacer" />
          <button class="icon-btn" @click="loadSample">{{ t("sample") }}</button>
          <button class="icon-btn" :disabled="!a" @click="a = ''">{{ t("clear") }}</button>
        </div>
        <textarea v-model="a" class="mono" spellcheck="false" autocomplete="off" :placeholder="t('placeholderA')" />
      </div>
      <div class="pane">
        <div class="pane-head">
          {{ t("modified") }}<span class="spacer" />
          <button class="icon-btn" :disabled="!a && !b" @click="swapSides">{{ t("swap") }}</button>
          <button class="icon-btn" :disabled="!b" @click="b = ''">{{ t("clear") }}</button>
        </div>
        <textarea v-model="b" class="mono" spellcheck="false" autocomplete="off" :placeholder="t('placeholderB')" />
      </div>
    </div>

    <div class="pane result">
      <div class="pane-head">
        <span v-if="note" class="danger">{{ note }}</span>
        <span class="spacer" />
        <button class="icon-btn" @click="showInputs = !showInputs">{{ showInputs ? t("hideInputs") : t("showInputs") }}</button>
      </div>
      <div class="body selectable">
        <div v-if="!result" class="empty muted">{{ t("empty") }}</div>

        <!-- Word / character modes -->
        <template v-else-if="spans">
          <div v-if="'inline' in spans" class="text-diff mono">
            <template v-for="(s, i) in spans.inline" :key="i"
              ><del v-if="s.type === 'del'">{{ s.text }}</del><ins v-else-if="s.type === 'add'">{{ s.text }}</ins
              ><span v-else>{{ s.text }}</span></template
            >
          </div>
          <div v-else class="two-col">
            <div class="text-diff mono">
              <template v-for="(s, i) in spans.left" :key="i"
                ><del v-if="s.type === 'del'">{{ s.text }}</del><span v-else>{{ s.text }}</span></template
              >
            </div>
            <div class="text-diff mono">
              <template v-for="(s, i) in spans.right" :key="i"
                ><ins v-if="s.type === 'add'">{{ s.text }}</ins><span v-else>{{ s.text }}</span></template
              >
            </div>
          </div>
        </template>

        <!-- Line mode, side by side -->
        <div v-else-if="view === 'side'" class="rows">
          <template v-for="(it, i) in sideView.items" :key="i">
            <button v-if="it.fold" class="fold" @click="expanded = new Set(expanded).add(it.id)">
              {{ t("unchanged", { n: it.rows.length }) }}
            </button>
            <div v-else class="row side" :class="it.row.kind">
              <span class="no">{{ it.row.oldNo ?? "" }}</span>
              <span class="txt l" :class="{ blank: it.row.oldNo === undefined }">{{ it.row.oldText }}</span>
              <span class="no">{{ it.row.newNo ?? "" }}</span>
              <span class="txt r" :class="{ blank: it.row.newNo === undefined }">{{ it.row.newText }}</span>
            </div>
          </template>
        </div>

        <!-- Line mode, inline -->
        <div v-else class="rows">
          <template v-for="(it, i) in inlineView.items" :key="i">
            <button v-if="it.fold" class="fold" @click="expanded = new Set(expanded).add(it.id)">
              {{ t("unchanged", { n: it.rows.length }) }}
            </button>
            <div v-else class="row inl" :class="it.row.kind">
              <span class="no">{{ it.row.oldNo ?? "" }}</span>
              <span class="no">{{ it.row.newNo ?? "" }}</span>
              <span class="sign">{{ it.row.kind === "add" ? "+" : it.row.kind === "del" ? "-" : " " }}</span>
              <span class="txt">{{ it.row.text }}</span>
            </div>
          </template>
        </div>
        <button v-if="more > 0 && result && isLine" class="fold" @click="limit += PAGE">{{ t("showMore", { n: more }) }}</button>
      </div>
    </div>
  </div>
</template>

<style scoped>
.summary {
  font-variant-numeric: tabular-nums;
}
.inputs {
  flex: 0 0 30%;
  min-height: 110px;
  display: grid;
  grid-template-columns: 1fr 1fr;
  gap: 12px;
}
textarea {
  flex: 1;
  min-height: 0;
  margin: 0;
  padding: 8px 12px;
  border: 0;
  background: transparent;
  resize: none;
  outline: none;
  overflow: auto;
  font: 12.5px/1.55 var(--mono);
  white-space: pre;
}
.result {
  flex: 1;
  min-height: 0;
}
.result .pane-head {
  min-height: 30px;
}
.body {
  flex: 1;
  min-height: 0;
  overflow: auto;
  font: 12.5px/1.55 var(--mono);
}
.empty {
  padding: 16px;
  font-family: inherit;
}
.rows {
  min-width: max-content;
  width: 100%;
}
.row {
  display: grid;
  align-items: stretch;
}
.row.side {
  grid-template-columns: 44px minmax(0, 1fr) 44px minmax(0, 1fr);
}
.row.inl {
  grid-template-columns: 44px 44px 16px minmax(0, 1fr);
}
.no {
  text-align: right;
  padding: 0 8px;
  color: var(--muted);
  font-size: 11px;
  user-select: none;
  background: var(--soft);
}
.txt {
  padding: 0 8px;
  white-space: pre-wrap;
  word-break: break-all;
  min-height: 1.55em;
}
.txt.blank {
  background: var(--soft);
}
.row.side .txt.r {
  border-left: 1px solid var(--line);
}
.sign {
  text-align: center;
  color: var(--muted);
  user-select: none;
}
.row.del .txt.l,
.row.mod .txt.l,
.row.inl.del .txt,
.row.inl.del .sign {
  background: color-mix(in srgb, var(--danger) 16%, transparent);
}
.row.add .txt.r,
.row.mod .txt.r,
.row.inl.add .txt,
.row.inl.add .sign {
  background: color-mix(in srgb, var(--ok) 18%, transparent);
}
.fold {
  display: block;
  width: 100%;
  border: 0;
  border-top: 1px solid var(--line);
  border-bottom: 1px solid var(--line);
  background: var(--accent-soft);
  color: var(--muted);
  font: 12px/1.4 inherit;
  padding: 3px;
  text-align: center;
}
.fold:hover {
  color: var(--text);
}
.text-diff {
  padding: 10px 12px;
  white-space: pre-wrap;
  word-break: break-word;
}
.two-col {
  display: grid;
  grid-template-columns: 1fr 1fr;
  min-height: 100%;
}
.two-col > :first-child {
  border-right: 1px solid var(--line);
}
del {
  text-decoration: none;
  background: color-mix(in srgb, var(--danger) 25%, transparent);
  color: var(--danger);
  text-decoration: line-through;
}
ins {
  text-decoration: none;
  background: color-mix(in srgb, var(--ok) 25%, transparent);
  color: var(--ok);
}
</style>
