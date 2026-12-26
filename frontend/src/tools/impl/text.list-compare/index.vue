<script setup lang="ts">
import { useWorkingDocument } from "../../../workbench/tools/workingDocument";
import { computed, reactive, ref, watch } from "vue";
import { useToolI18n } from "../../toolkit/i18n";
import { copyText } from "../../toolkit/clipboard";
import { pickTextFile, saveFile } from "../../toolkit/file";
import { takePendingInput } from "../../../stores/handoff";
import messages from "./messages";
import { compareLists, DEFAULT_OPTIONS, exportList, ListError, type ResultKind } from "./logic";
const { t } = useToolI18n(messages);
const left = ref(takePendingInput("text.list-compare") ?? ""),
  right = ref("");
useWorkingDocument(() => !!(left.value || right.value));
const options = reactive({ ...DEFAULT_OPTIONS });
const selected = ref<ResultKind>("leftOnly"),
  search = ref(""),
  limit = ref(300),
  format = ref<"txt" | "csv">("txt"),
  note = ref(""),
  error = ref("");
const kinds: ResultKind[] = [
  "leftOnly",
  "intersection",
  "rightOnly",
  "union",
  "symmetric",
  "uniqueA",
  "uniqueB",
  "duplicatesA",
  "duplicatesB",
];
const hints = {
  leftOnly: "leftOnlyHint",
  intersection: "intersectionHint",
  rightOnly: "rightOnlyHint",
  union: "unionHint",
  symmetric: "symmetricHint",
  uniqueA: "uniqueAHint",
  uniqueB: "uniqueBHint",
  duplicatesA: "duplicatesAHint",
  duplicatesB: "duplicatesBHint",
} as const;
function describe(e: unknown) {
  return e instanceof ListError ? t(e.code) : t("failed", { message: e instanceof Error ? e.message : String(e) });
}
const comparison = computed(() => {
  try {
    return { result: compareLists(left.value, right.value, options), error: "" };
  } catch (e) {
    return { result: null, error: describe(e) };
  }
});
const items = computed(() => comparison.value.result?.sets[selected.value] ?? []);
const filtered = computed(() => {
  const query = search.value.toLowerCase();
  return query ? items.value.filter((item) => item.toLowerCase().includes(query)) : items.value;
});
const visible = computed(() => filtered.value.slice(0, limit.value));
watch([selected, search], () => (limit.value = 300));
watch(
  [left, right, options],
  () => {
    note.value = "";
    error.value = "";
    limit.value = 300;
  },
  { deep: true, flush: "sync" },
);
function sample() {
  left.value = "api-01\nworker-01\n api-02 \ncache-01\nworker-01\nAPI-03\n\nlegacy-01";
  right.value = "api-01\napi-02\napi-03\ncache-01\nqueue-01\nqueue-01";
  Object.assign(options, DEFAULT_OPTIONS);
  selected.value = "leftOnly";
}
async function load(side: "left" | "right") {
  try {
    const file = await pickTextFile(".txt,.csv,.tsv,.log", 2_000_000);
    if (file) {
      if (side === "left") left.value = file.text;
      else right.value = file.text;
      if (file.name.toLowerCase().endsWith(".tsv")) options.separator = "\t";
      else if (file.name.toLowerCase().endsWith(".csv")) options.separator = ",";
      note.value = t("fileLoaded", { name: file.name });
    }
  } catch (e) {
    error.value = describe(e);
  }
}
async function output(copy = false) {
  if (!items.value.length || comparison.value.error) return;
  try {
    if (copy) {
      await copyText(exportList(items.value));
      note.value = t("copied", { n: items.value.length });
    } else {
      const path = await saveFile(`list-${selected.value}.${format.value}`, exportList(items.value, format.value === "csv"));
      if (path) note.value = t("saved", { n: items.value.length });
    }
  } catch (e) {
    error.value = describe(e);
  }
}
</script>

<template>
  <div class="list-compare tool-page">
    <div class="toolbar">
      <label
        >{{ t("separator") }}
        <select v-model="options.separator">
          <option value="lines">{{ t("lines") }}</option>
          <option value=",">{{ t("comma") }}</option>
          <option value=";">{{ t("semicolon") }}</option>
          <option :value="'\t'">{{ t("tab") }}</option>
        </select></label
      ><span class="spacer" /><button class="btn" @click="sample">{{ t("sample") }}</button
      ><button class="btn" :disabled="!left && !right" @click="[left, right] = [right, left]">{{ t("swap") }}</button
      ><button
        class="btn"
        :disabled="!left && !right"
        @click="
          left = '';
          right = '';
        "
      >
        {{ t("clear") }}
      </button>
    </div>
    <div class="inputs">
      <section v-for="side in ['left', 'right'] as const" :key="side" class="pane source">
        <header class="pane-head">
          <span class="letter">{{ side === "left" ? "A" : "B" }}</span><strong>{{
            t(side === "left" ? "listA" : "listB")
          }}</strong
          ><span class="spacer" /><button class="btn" @click="load(side)">{{ t("load") }}</button>
        </header>
        <textarea
          v-if="side === 'left'"
          v-model="left"
          :aria-label="t('listA')"
          :placeholder="t('placeholderA')"
          spellcheck="false"
        /><textarea v-else v-model="right" :aria-label="t('listB')" :placeholder="t('placeholderB')" spellcheck="false" />
        <footer class="source-foot">
          <template v-if="comparison.result"
            ><span>{{
              t("stats", {
                total: comparison.result[side === "left" ? "a" : "b"].items.length,
                unique: comparison.result[side === "left" ? "a" : "b"].unique.size,
                duplicate: comparison.result[side === "left" ? "a" : "b"].duplicateCount,
              })
            }}</span
            ><span class="muted cleaning">{{
              t("cleaning", {
                blank: comparison.result[side === "left" ? "a" : "b"].blankRemoved,
                cleaned: comparison.result[side === "left" ? "a" : "b"].cleanedCount,
              })
            }}</span></template
          >
        </footer>
      </section>
    </div>
    <div class="options pane">
      <label class="check"><input v-model="options.trim" type="checkbox" />{{ t("trim") }}</label
      ><label class="check"><input v-model="options.ignoreBlank" type="checkbox" />{{ t("ignoreBlank") }}</label
      ><label class="check"><input v-model="options.ignoreCase" type="checkbox" />{{ t("ignoreCase") }}</label
      ><label class="check"><input v-model="options.normalizeUnicode" type="checkbox" />{{ t("normalizeUnicode") }}</label
      ><label class="check"><input v-model="options.sort" type="checkbox" />{{ t("sort") }}</label>
    </div>
    <div v-if="comparison.error || error" class="notice danger" role="alert">{{ comparison.error || error }}</div>
    <section class="pane result-pane">
      <div v-if="!left && !right" class="empty">
        <div class="empty-symbol">A ∩ B</div>
        <h3>{{ t("empty") }}</h3>
        <p>{{ t("emptyDetail") }}</p>
        <button class="btn" @click="sample">{{ t("sample") }}</button><small>{{ t("exampleHint") }}</small>
      </div>
      <template v-else
        ><nav class="result-types" :aria-label="t('format')">
          <button
            v-for="kind in kinds"
            :key="kind"
            :class="{ active: selected === kind }"
            :aria-pressed="selected === kind"
            @click="selected = kind"
          >
            <span>{{ t(kind) }}</span><strong>{{ comparison.result?.sets[kind].length.toLocaleString() ?? "—" }}</strong>
          </button>
          <p>{{ t("retained") }}</p>
        </nav>
        <div class="result-body">
          <header class="result-heading">
            <div>
              <h3>{{ t(selected) }}</h3>
              <p>{{ t(hints[selected]) }}</p>
            </div>
            <span class="spacer" /><button class="btn" :disabled="!items.length" @click="output(true)">
              {{ t("copy") }}</button
            ><select v-model="format" :aria-label="t('format')">
              <option value="txt">TXT</option>
              <option value="csv">CSV</option></select
            ><button class="btn primary" :disabled="!items.length" @click="output()">{{ t("export") }}</button>
          </header>
          <div class="result-controls">
            <input v-model="search" type="search" :aria-label="t('search')" :placeholder="t('search')" /><span>{{
              t("count", { n: items.length })
            }}</span>
          </div>
          <div class="result-scroll selectable">
            <div v-if="!visible.length" class="no-results">
              <strong>{{ search && items.length ? t("filteredEmpty") : t("noResults") }}</strong>
              <p>{{ t("noResultsDetail") }}</p>
            </div>
            <div v-for="(item, index) in visible" :key="index" class="result-line">
              <span class="line-number">{{ index + 1 }}</span><span class="line-value" :class="{ blank: !item }">{{
                item || t("emptyItem")
              }}</span>
            </div>
            <button v-if="visible.length < filtered.length" class="btn more" @click="limit += 300">{{ t("more") }}</button>
          </div>
          <footer class="result-foot">
            <span>{{ t("preview", { n: visible.length, total: filtered.length }) }}</span><span>{{ t("exportAll") }}</span>
          </footer>
        </div></template
      >
    </section>
    <footer class="page-foot">
      <span>{{ t("local") }}</span><span class="ok" role="status">{{ note }}</span>
    </footer>
  </div>
</template>

<style scoped>
.list-compare {
  gap: 10px;
  overflow: auto;
}
.toolbar {
  display: flex;
  align-items: center;
  gap: 10px;
  flex-wrap: wrap;
}
.toolbar label {
  display: flex;
  gap: 8px;
  align-items: center;
}
.inputs {
  display: grid;
  grid-template-columns: 1fr 1fr;
  gap: 12px;
  flex: 0 0 205px;
  min-height: 170px;
}
.source textarea {
  padding: 9px 12px;
  border: 0;
  flex: 1;
  min-height: 95px;
  background: transparent;
  resize: vertical;
  font: 12px/1.65 var(--mono);
}
.letter {
  background: var(--accent-soft);
  color: var(--accent);
  width: 20px;
  height: 20px;
  display: grid;
  place-items: center;
  border-radius: 5px;
  font-size: 11px;
  font-weight: 600;
  margin-right: 2px;
}
.pane-head strong {
  font-weight: 600;
  color: var(--text);
}
.source-foot {
  display: flex;
  justify-content: space-between;
  gap: 5px;
  flex-wrap: wrap;
  font-size: 10px;
  padding: 6px 12px;
  border-top: 1px solid var(--line);
  min-height: 29px;
  font-variant-numeric: tabular-nums;
}
.options {
  display: flex;
  flex-direction: row;
  flex-wrap: wrap;
  gap: 12px 20px;
  padding: 10px 12px;
  flex-shrink: 0;
}
.check {
  display: flex;
  align-items: center;
  gap: 5px;
  font-size: 12px;
}
input[type="checkbox"] {
  accent-color: var(--accent);
}
.notice {
  padding: 8px 12px;
  background: var(--soft);
  border-radius: 6px;
  font-size: 12px;
}
.result-pane {
  display: grid;
  grid-template-columns: 185px minmax(0, 1fr);
  flex: 1;
  min-height: 300px;
  overflow: hidden;
}
.result-types {
  background: var(--soft);
  border-right: 1px solid var(--line);
  padding: 10px;
  overflow: auto;
  display: flex;
  flex-direction: column;
  gap: 3px;
}
.result-types button {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  padding: 7px 9px;
  text-align: left;
  background: transparent;
  border: 1px solid transparent;
  border-radius: 6px;
  color: var(--muted);
  font-size: 12px;
  flex-shrink: 0;
}
.result-types button:hover {
  background: var(--panel);
}
.result-types button.active {
  background: var(--panel);
  border-color: var(--line);
  color: var(--accent);
  box-shadow: 0 1px 3px #00000006;
}
.result-types strong {
  font: 11px var(--mono);
  font-weight: 600;
}
.result-types p {
  font-size: 10px;
  line-height: 1.7;
  color: var(--muted);
  padding: 4px 8px;
  margin: 8px 0;
}
.result-body {
  display: flex;
  flex-direction: column;
  min-height: 0;
  min-width: 0;
}
.result-heading {
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 12px;
  border-bottom: 1px solid var(--line);
  flex-wrap: wrap;
}
.result-heading h3 {
  font-size: 14px;
  font-weight: 600;
  margin: 0;
}
.result-heading p {
  font-size: 11px;
  color: var(--muted);
  margin: 3px 0 0;
}
.result-heading .btn {
  font-size: 11px;
}
.result-controls {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
  padding: 8px 12px;
  border-bottom: 1px solid var(--line);
  color: var(--muted);
  font-size: 11px;
}
.result-controls input {
  border: 1px solid var(--line);
  border-radius: 5px;
  background: var(--panel);
  padding: 4px 8px;
  max-width: 300px;
  min-width: 90px;
  flex: 1;
  font-size: 12px;
}
.result-scroll {
  flex: 1;
  min-height: 100px;
  overflow: auto;
}
.result-line {
  display: flex;
  gap: 14px;
  border-bottom: 1px solid color-mix(in srgb, var(--line) 55%, transparent);
  min-height: 28px;
  align-items: baseline;
  padding: 4px 12px;
  font: 12px/1.6 var(--mono);
}
.result-line:hover {
  background: var(--soft);
}
.line-number {
  text-align: right;
  min-width: 28px;
  color: var(--muted);
  font-size: 10px;
  user-select: none;
  flex-shrink: 0;
}
.line-value {
  white-space: pre-wrap;
  overflow-wrap: anywhere;
  min-width: 0;
}
.line-value.blank {
  font-style: italic;
  color: var(--muted);
}
.result-foot {
  border-top: 1px solid var(--line);
  display: flex;
  justify-content: space-between;
  gap: 8px;
  flex-wrap: wrap;
  padding: 7px 12px;
  font-size: 10px;
  color: var(--muted);
}
.result-foot span:last-child {
  max-width: 370px;
}
.more {
  margin: 12px;
}
.page-foot {
  display: flex;
  align-items: center;
  justify-content: space-between;
  font-size: 11px;
  color: var(--muted);
  padding: 0 2px;
  gap: 8px;
  flex-shrink: 0;
}
.empty {
  grid-column: 1/-1;
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: 10px;
  min-height: 280px;
  padding: 26px;
  text-align: center;
}
.empty-symbol {
  background: var(--accent-soft);
  color: var(--accent);
  border-radius: 10px;
  padding: 9px 14px;
  font: 17px var(--mono);
}
.empty h3 {
  font-size: 15px;
  font-weight: 600;
  margin: 0;
}
.empty p {
  font-size: 12px;
  line-height: 1.8;
  color: var(--muted);
  max-width: 420px;
  margin: 0;
}
.empty small {
  font-size: 11px;
  color: var(--muted);
}
.no-results {
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  min-height: 130px;
  height: 100%;
  padding: 24px;
  text-align: center;
}
.no-results strong {
  font-size: 13px;
  font-weight: 500;
}
.no-results p {
  font-size: 12px;
  color: var(--muted);
  margin: 6px 0;
}
@media (max-width: 800px) {
  .cleaning {
    display: none;
  }
  .result-pane {
    grid-template-columns: 155px minmax(0, 1fr);
  }
  .result-types {
    padding: 7px;
  }
  .result-heading {
    gap: 6px;
  }
  .result-heading > div {
    width: 100%;
  }
  .result-heading > .spacer {
    display: none;
  }
  .result-heading .btn.primary {
    margin-left: auto;
  }
}
@media (max-width: 600px) {
  .inputs {
    grid-template-columns: 1fr;
    flex-basis: auto;
  }
  .source {
    min-height: 175px;
  }
  .result-pane {
    display: flex;
    flex-direction: column;
    min-height: 480px;
    flex-shrink: 0;
  }
  .result-types {
    display: grid;
    grid-template-columns: repeat(3, 1fr);
    border-right: 0;
    border-bottom: 1px solid var(--line);
    overflow: visible;
    gap: 3px;
  }
  .result-types button {
    font-size: 10px;
    padding: 5px;
  }
  .result-types p {
    display: none;
  }
  .result-body {
    flex: 1;
  }
  .options {
    gap: 9px 12px;
  }
  .page-foot {
    flex-wrap: wrap;
  }
}
</style>
