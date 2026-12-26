<script setup lang="ts">
import { useWorkingDocument } from "../../../workbench/tools/workingDocument";
import { computed, ref, shallowRef, watch } from "vue";
import { useToolI18n } from "../../toolkit/i18n";
import { copyText } from "../../toolkit/clipboard";
import { pickTextFile, saveFile } from "../../toolkit/file";
import { readText, receiveFiles } from "../../../workbench/tools/openFiles";
import { lang } from "../../../workbench/store";
import { takePendingInput } from "../../../stores/handoff";
import messages from "./messages";
import { flattenTree, parseJson, QueryError, queryJson, serializeValue, type Match } from "./logic";
const { t } = useToolI18n(messages);
const source = ref(takePendingInput("data.json-query") ?? ""),
  path = ref("$");
useWorkingDocument(() => !!source.value);
const mode = ref<"query" | "tree">("query"),
  raw = ref(false),
  expanded = ref(new Set(["$"]));
const results = shallowRef<Match[] | null>(null),
  selected = shallowRef<Match | null>(null),
  limit = ref(100);
const note = ref(""),
  error = ref(""),
  stale = ref(false);
function describe(e: unknown) {
  return e instanceof QueryError ? t(e.code, { detail: e.detail }) : t("failed", { message: String(e) });
}
const parsed = computed(() => {
  if (!source.value.trim()) return { document: null, error: "" };
  try {
    return { document: parseJson(source.value), error: "" };
  } catch (e) {
    return { document: null, error: describe(e) };
  }
});
const tree = computed(() =>
  parsed.value.document ? flattenTree(parsed.value.document.value, expanded.value, 500) : { nodes: [], more: false },
);
const visible = computed(
  () => results.value?.slice(0, limit.value).map((item) => ({ ...item, preview: preview(item.value) })) ?? [],
);
function preview(value: Match["value"]) {
  const text = serializeValue(value);
  return text.length > 12_000 ? text.slice(0, 12_000) + "\n…" : text;
}
watch(
  source,
  () => {
    expanded.value = new Set(["$"]);
    selected.value = null;
    if (results.value) stale.value = true;
    error.value = "";
    note.value = "";
  },
  { flush: "sync" },
);
watch(
  path,
  () => {
    if (results.value) stale.value = true;
    error.value = "";
    note.value = "";
  },
  { flush: "sync" },
);
function run() {
  error.value = "";
  note.value = "";
  if (!parsed.value.document) {
    results.value = null;
    return;
  }
  try {
    results.value = queryJson(parsed.value.document.value, path.value);
    stale.value = false;
    limit.value = 100;
    mode.value = "query";
  } catch (e) {
    error.value = describe(e);
    results.value = null;
  }
}
function toggle(nodePath: string) {
  const next = new Set(expanded.value);
  if (next.has(nodePath)) next.delete(nodePath);
  else next.add(nodePath);
  expanded.value = next;
}
async function copy(value: string, isPath = false) {
  try {
    await copyText(value);
    note.value = t(isPath ? "pathCopied" : "copied");
  } catch (e) {
    error.value = describe(e);
  }
}
async function exportResult() {
  if (!results.value || stale.value) return;
  try {
    const saved = await saveFile("query-results.json", serializeValue(results.value.map((m) => m.value)));
    if (saved) note.value = t("saved");
  } catch (e) {
    error.value = describe(e);
  }
}
async function load() {
  try {
    const file = await pickTextFile(".json,.txt", 2_000_000);
    if (file) {
      source.value = file.text;
      mode.value = "tree";
      path.value = "$";
      results.value = null;
      stale.value = false;
      note.value = t("fileLoaded", { name: file.name });
    }
  } catch (e) {
    error.value = describe(e);
  }
}
function sample() {
  source.value = JSON.stringify(
    {
      environment: "production",
      services: [
        { name: "api-gateway", region: "cn-north", replicas: 3, healthy: true },
        { name: "job-worker", region: "us-west", replicas: 2, healthy: true },
      ],
      "release.meta": { version: "2026.12", owner: "platform" },
    },
    null,
    2,
  );
  path.value = "$.services[*].name";
  run();
}
const examples = ["$", "$.services[*].name", "$.services[0]", '$["release.meta"]'];
const [file] = receiveFiles("data.json-query");
if (file) {
  const initial = source.value;
  readText(file, 2_000_000)
    .then((text) => {
      if (source.value === initial) {
        source.value = text;
        mode.value = "tree";
        path.value = "$";
      }
    })
    .catch(() => (error.value = lang("请使用不超过 2 MB 的 UTF-8 文件。", "Use a UTF-8 file up to 2 MB.")));
} else if (source.value) mode.value = "tree";
</script>

<template>
  <div class="json-query tool-page">
    <div class="query-bar">
      <label for="jq-path">{{ t("path") }}</label><input
        id="jq-path"
        v-model="path"
        type="text"
        class="path-input"
        spellcheck="false"
        placeholder="$.services[*].name"
        @keydown.enter="run"
      /><button class="btn primary" :disabled="!parsed.document" @click="run">{{ t("run") }}</button>
    </div>
    <div class="workspace">
      <section class="pane source-pane">
        <header class="pane-head">
          <strong>{{ t("source") }}</strong><span class="spacer" /><button class="btn" @click="load">{{ t("load") }}</button
          ><button
            class="icon-btn"
            :disabled="!source"
            @click="
              source = '';
              results = null;
              stale = false;
            "
          >
            {{ t("clear") }}
          </button>
        </header>
        <textarea v-model="source" :aria-label="t('source')" :placeholder="t('placeholder')" spellcheck="false" />
        <div class="source-foot">
          <span v-if="parsed.document" class="ok">{{ t("valid", { n: parsed.document.nodes }) }}</span><span
            v-else
            class="muted"
            >JSON</span
          ><button class="icon-btn" @click="sample">{{ t("sample") }}</button>
        </div>
        <div class="syntax">
          <strong>{{ t("syntax") }}</strong>
          <p>{{ t("syntaxHelp") }}</p>
          <div class="examples">
            <button
              v-for="example in examples"
              :key="example"
              @click="
                path = example;
                run();
              "
            >
              {{ example }}
            </button>
          </div>
        </div>
      </section>
      <section class="pane result-pane">
        <header class="pane-head result-toolbar">
          <div class="seg">
            <button :class="{ on: mode === 'query' }" @click="mode = 'query'">{{ t("query") }}</button><button
              :class="{ on: mode === 'tree' }"
              @click="mode = 'tree'"
            >
              {{ t("tree") }}
            </button>
          </div>
          <span class="spacer" /><span v-if="mode === 'query' && results && !stale" class="count">{{
            t("matches", { n: results.length })
          }}</span
          ><button
            v-if="mode === 'tree' && tree.nodes.length"
            class="btn"
            @click="
              expanded = new Set();
              selected = null;
            "
          >
            {{ t("collapse") }}
          </button>
        </header>
        <div v-if="parsed.error || error" class="notice danger" role="alert">{{ parsed.error || error }}</div>
        <div v-if="parsed.document?.unsafeIntegers" class="notice precision" role="status">{{ t("unsafe") }}</div>
        <div v-if="stale && mode === 'query'" class="notice refresh" role="status">{{ t("stale") }}</div>
        <template v-if="mode === 'query'">
          <div v-if="results?.length" class="actions">
            <label class="check"><input v-model="raw" type="checkbox" />{{ t("raw") }}</label
            ><span class="spacer" /><button
              class="btn"
              :disabled="stale"
              @click="copy(serializeValue(results.map((item) => item.value)))"
            >
              {{ t("copyAll") }}</button
            ><button class="btn" :disabled="stale" @click="exportResult">{{ t("export") }}</button>
          </div>
          <div class="result-scroll selectable" :class="{ outdated: stale }">
            <div v-if="!results" class="empty">
              <span class="empty-symbol">{ }</span>
              <h3>{{ t("empty") }}</h3>
              <p>{{ t("emptyDetail") }}</p>
              <button class="btn" @click="sample">{{ t("sample") }}</button>
            </div>
            <div v-else-if="!results.length" class="empty">
              <span class="empty-symbol">∅</span>
              <h3>{{ t("noMatches") }}</h3>
              <p>{{ t("noMatchesDetail") }}</p>
            </div>
            <article v-for="(item, index) in visible" v-else :key="item.path" class="match">
              <header>
                <span class="ordinal">{{ String(index + 1).padStart(2, "0") }}</span><code>{{ item.path }}</code
                ><span class="spacer" /><button
                  class="icon-btn"
                  :title="t('copyPath')"
                  :aria-label="t('copyPath')"
                  :disabled="stale"
                  @click="copy(item.path, true)"
                >
                  $</button
                ><button class="btn" :disabled="stale" @click="copy(serializeValue(item.value, raw))">
                  {{ t("copy") }}
                </button>
              </header>
              <pre>{{ item.preview }}</pre>
            </article>
            <button v-if="results && visible.length < results.length" class="more btn" @click="limit += 100">
              {{ t("more") }}
            </button>
          </div>
          <footer v-if="results?.length" class="result-foot muted">
            {{ t("preview", { n: visible.length, total: results.length }) }}
          </footer>
        </template>
        <template v-else
          ><div class="tree-scroll selectable">
            <div v-if="!tree.nodes.length" class="empty">
              <span class="empty-symbol">{ }</span>
              <h3>{{ t("empty") }}</h3>
              <p>{{ t("emptyDetail") }}</p>
              <button class="btn" @click="sample">{{ t("sample") }}</button>
            </div>
            <div
              v-for="node in tree.nodes"
              :key="node.path"
              class="tree-node"
              :class="{ selected: selected?.path === node.path }"
              :style="{ paddingLeft: `${12 + Math.min(node.depth, 20) * 16}px` }"
            >
              <button
                v-if="node.expandable"
                class="toggle"
                :aria-expanded="expanded.has(node.path)"
                :aria-label="t(expanded.has(node.path) ? 'collapseNode' : 'expand')"
                @click="toggle(node.path)"
              >
                {{ expanded.has(node.path) ? "▾" : "▸" }}</button><span v-else class="leaf">·</span
              ><button class="node-value" :title="node.path" @click="selected = { path: node.path, value: node.value }">
                <span class="node-label">{{ node.label }}</span><span class="node-preview" :class="node.type">{{
                  node.preview
                }}</span></button
              ><button
                class="icon-btn node-copy"
                :aria-label="t('copyPath')"
                :title="t('copyPath')"
                @click="copy(node.path, true)"
              >
                $</button
              ><button
                class="icon-btn node-copy"
                :aria-label="t('copy')"
                :title="t('copy')"
                @click="copy(serializeValue(node.value, raw))"
              >
                ⧉
              </button>
            </div>
            <div v-if="tree.more" class="notice muted">{{ t("treeLimit", { n: tree.nodes.length }) }}</div>
          </div>
          <section v-if="selected" class="selected-value">
            <header class="pane-head">
              <span>{{ t("selected") }}</span><code>{{ selected.path }}</code
              ><span class="spacer" /><button
                class="btn"
                @click="
                  path = selected.path;
                  run();
                "
              >
                {{ t("query") }}</button
              ><button class="btn" @click="copy(serializeValue(selected.value, raw))">{{ t("copy") }}</button>
            </header>
            <pre class="selectable">{{ preview(selected.value) }}</pre>
          </section></template
        >
      </section>
    </div>
    <footer class="page-foot">
      <span>{{ t("limits") }}</span><span role="status" class="ok">{{ note }}</span
      ><span>{{ t("numberNote") }}</span>
    </footer>
  </div>
</template>

<style scoped>
.json-query {
  gap: 10px;
}
.query-bar {
  display: flex;
  gap: 12px;
  align-items: center;
  padding: 10px 12px;
  border: 1px solid var(--line);
  border-radius: var(--radius);
  background: var(--panel);
  flex-shrink: 0;
}
.query-bar label {
  font-size: 12px;
  font-weight: 600;
  white-space: nowrap;
}
.path-input {
  font-family: var(--mono);
  flex: 1;
  min-width: 80px;
}
.workspace {
  display: grid;
  grid-template-columns: minmax(260px, 0.85fr) minmax(320px, 1.3fr);
  gap: 12px;
  flex: 1;
  min-height: 0;
}
.source-pane {
  overflow: hidden;
}
.source-pane textarea {
  padding: 12px;
  flex: 1;
  min-height: 150px;
  resize: none;
  border: 0;
  background: transparent;
  font: 12px/1.65 var(--mono);
  white-space: pre;
}
.source-foot {
  display: flex;
  align-items: center;
  justify-content: space-between;
  padding: 5px 8px 5px 12px;
  border-top: 1px solid var(--line);
  font-size: 11px;
}
.syntax {
  border-top: 1px solid var(--line);
  padding: 12px;
  font-size: 11px;
  color: var(--muted);
  background: var(--soft);
}
.syntax strong {
  font-weight: 600;
  color: var(--text);
}
.syntax p {
  margin: 6px 0 10px;
  line-height: 1.8;
}
.examples {
  display: flex;
  flex-wrap: wrap;
  gap: 5px;
}
.examples button {
  font: 10px var(--mono);
  border: 1px solid var(--line);
  background: var(--panel);
  color: var(--accent);
  border-radius: 4px;
  padding: 4px 5px;
  max-width: 100%;
  overflow-wrap: anywhere;
}
.result-pane {
  overflow: hidden;
}
.result-toolbar {
  flex-wrap: wrap;
  color: var(--text);
  min-height: 45px;
}
.count {
  font-size: 11px;
  color: var(--muted);
}
.actions {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 6px;
  padding: 8px 12px;
  border-bottom: 1px solid var(--line);
  font-size: 11px;
}
.check {
  display: flex;
  align-items: center;
  gap: 5px;
}
input[type="checkbox"] {
  accent-color: var(--accent);
}
.result-scroll {
  overflow: auto;
  flex: 1;
  min-height: 0;
}
.outdated {
  opacity: 0.55;
}
.match {
  padding: 0 12px 12px;
  border-bottom: 1px solid var(--line);
}
.match header {
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 10px 0 6px;
}
.match code {
  font-size: 11px;
  color: var(--muted);
  overflow-wrap: anywhere;
  min-width: 0;
}
.ordinal {
  font: 10px var(--mono);
  color: var(--accent);
  background: var(--accent-soft);
  border-radius: 4px;
  padding: 2px 5px;
}
.match pre,
.selected-value pre {
  font: 12px/1.7 var(--mono);
  white-space: pre-wrap;
  overflow-wrap: anywhere;
  margin: 0;
  padding: 8px 10px;
  background: var(--soft);
  border-radius: 6px;
}
.match .btn {
  font-size: 11px;
}
.more {
  margin: 12px;
}
.result-foot {
  padding: 6px 12px;
  font-size: 11px;
  border-top: 1px solid var(--line);
}
.notice {
  padding: 8px 12px;
  font-size: 12px;
  overflow-wrap: anywhere;
  background: var(--soft);
  border-bottom: 1px solid var(--line);
  flex-shrink: 0;
}
.precision {
  color: var(--danger);
}
.refresh {
  color: var(--accent);
  background: var(--accent-soft);
}
.empty {
  height: 100%;
  min-height: 250px;
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  padding: 25px;
  gap: 12px;
  text-align: center;
}
.empty-symbol {
  font: 22px var(--mono);
  display: grid;
  place-items: center;
  background: var(--accent-soft);
  color: var(--accent);
  height: 44px;
  width: 48px;
  border-radius: 12px;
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
  max-width: 340px;
  margin: 0;
}
.tree-scroll {
  overflow: auto;
  flex: 1;
  padding: 8px 0;
  min-height: 100px;
}
.tree-node {
  display: flex;
  align-items: center;
  min-height: 30px;
  padding-right: 8px;
  font: 12px var(--mono);
  gap: 3px;
  min-width: max-content;
}
.tree-node:hover {
  background: var(--soft);
}
.tree-node.selected {
  background: var(--accent-soft);
}
.toggle,
.node-value {
  background: none;
  border: 0;
  padding: 3px;
  color: var(--text);
}
.toggle,
.leaf {
  width: 18px;
  text-align: center;
  flex-shrink: 0;
  color: var(--muted);
}
.node-value {
  display: flex;
  align-items: center;
  gap: 12px;
  text-align: left;
  flex: 1;
}
.node-label {
  color: var(--accent);
  max-width: 220px;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.node-preview {
  max-width: 340px;
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
  color: var(--muted);
}
.node-preview.string {
  color: var(--ok);
}
.node-preview.number,
.node-preview.boolean {
  color: var(--accent);
}
.node-copy {
  font-size: 12px;
  flex-shrink: 0;
}
.selected-value {
  max-height: 42%;
  min-height: 100px;
  display: flex;
  flex-direction: column;
  border-top: 1px solid var(--line);
}
.selected-value header {
  flex-wrap: wrap;
}
.selected-value code {
  font-size: 10px;
  overflow-wrap: anywhere;
}
.selected-value pre {
  overflow: auto;
  border-radius: 0;
  padding: 10px 12px;
}
.page-foot {
  display: flex;
  justify-content: space-between;
  flex-wrap: wrap;
  gap: 6px;
  font-size: 10px;
  color: var(--muted);
  flex-shrink: 0;
}
@media (max-width: 800px) {
  .workspace {
    grid-template-columns: minmax(220px, 0.8fr) minmax(260px, 1fr);
  }
  .query-bar {
    gap: 7px;
  }
  .syntax {
    padding: 8px;
  }
  .actions .spacer {
    display: none;
  }
  .actions .check {
    width: 100%;
  }
}
@media (max-width: 620px) {
  .json-query {
    overflow: auto;
  }
  .workspace {
    display: flex;
    flex-direction: column;
    flex: none;
  }
  .source-pane {
    min-height: 300px;
    max-height: 450px;
  }
  .result-pane {
    min-height: 400px;
    max-height: 700px;
  }
  .query-bar {
    flex-wrap: wrap;
  }
  .query-bar label {
    display: none;
  }
  .page-foot {
    padding-bottom: 4px;
  }
}
</style>
