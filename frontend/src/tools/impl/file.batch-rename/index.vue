<script setup lang="ts">
import { computed, onMounted, onUnmounted, reactive, ref } from "vue";
import { isInApp } from "../../../stores/settings";
import { useToolI18n } from "../../toolkit/i18n";
import { usePersisted } from "../../toolkit/persisted";
import { baseName, expandPaths, onFilesDropped, pickFiles, pickFolder, type FileInfo } from "../../toolkit/files";
import * as FileTools from "../../../../bindings/github.com/daemonx666/omnikit/internal/tools/filetools/service";
import messages from "./messages";
import { analyze, defaultRule, joinSibling, naturalCompare, renameAll, ruleError, type Rule, type RowProblem } from "./rename";

const { t, locale } = useToolI18n(messages);
type K = Parameters<typeof t>[0];
const inApp = isInApp();

interface Item {
  path: string;
  name: string;
  mtime: number;
}

const RULE_TYPES: Rule["type"][] = ["replace", "insert", "sequence", "case", "ext", "remove", "date"];
const persisted = usePersisted<Rule[]>("file.batch-rename", "rules", [defaultRule("replace")]);
// Drop anything an older version saved that is not a known rule.
const rules = computed({
  get: () => (Array.isArray(persisted.value) ? persisted.value.filter((r) => r && RULE_TYPES.includes(r.type)) : []),
  set: (v: Rule[]) => (persisted.value = v),
});

const items = ref<Item[]>([]);
const siblings = reactive<Record<string, string[]>>({});
const busy = ref(false);
const message = ref<{ text: string; error: boolean } | null>(null);
const undoInfo = ref<{ available: boolean; count: number; time: number }>({ available: false, count: 0, time: 0 });
const dragOver = ref(false);

const inputs = computed(() => items.value.map((x) => ({ path: x.path, name: x.name, mtime: x.mtime })));
const newNames = computed(() => renameAll(inputs.value, rules.value));
const rows = computed(() => analyze(inputs.value, newNames.value, siblings));
const changedRows = computed(() => rows.value.filter((r) => r.changed));
const problems = computed(() => rows.value.filter((r) => r.problem));
const canRename = computed(() => inApp && !busy.value && changedRows.value.length > 0 && problems.value.length === 0);

function say(text: string, error = false) {
  message.value = { text, error };
}

async function loadSiblings(dirs: string[]) {
  for (const dir of dirs) {
    if (siblings[dir]) continue;
    siblings[dir] = [];
    const list = await expandPaths([dir], [], { recursive: false, keepDirs: true });
    siblings[dir] = list.map((f) => f.name);
  }
}

const dirOf = (p: string) => p.replace(/[\\/][^\\/]*$/, "");

function addInfos(infos: FileInfo[]) {
  const have = new Set(items.value.map((x) => x.path));
  const fresh = infos.filter((f) => !f.isDir && !have.has(f.path));
  for (const f of fresh) items.value.push({ path: f.path, name: f.name, mtime: f.modTime });
  if (inApp) void loadSiblings([...new Set(fresh.map((f) => dirOf(f.path)))]);
  message.value = null;
}

async function addPaths(paths: string[]) {
  addInfos(await expandPaths(paths, [], { recursive: false, keepDirs: false }));
}

async function addFiles() {
  if (!inApp) return browserPick();
  const paths = await pickFiles({ multiple: true });
  if (paths.length) await addPaths(paths);
}

async function addFolder() {
  const p = await pickFolder();
  if (p) await addPaths([p]);
}

// Browser-only dev: list the names so the layout can be checked. Nothing is renamed.
function browserPick() {
  const input = document.createElement("input");
  input.type = "file";
  input.multiple = true;
  input.onchange = () =>
    addInfos(Array.from(input.files ?? []).map((f) => ({ path: "/browser/" + f.name, name: f.name, ext: "", size: f.size, modTime: f.lastModified, isDir: false })));
  input.click();
}

function sortBy(kind: "name" | "date") {
  items.value.sort((a, b) => (kind === "name" ? naturalCompare(a.name, b.name) : a.mtime - b.mtime || naturalCompare(a.name, b.name)));
}

function clear() {
  items.value = [];
  message.value = null;
}

function removeAt(i: number) {
  items.value.splice(i, 1);
}

function addRule(e: Event) {
  const sel = e.target as HTMLSelectElement;
  if (sel.value) rules.value = [...rules.value, defaultRule(sel.value as Rule["type"])];
  sel.value = "";
}

function moveRule(i: number, d: number) {
  const j = i + d;
  if (j < 0 || j >= rules.value.length) return;
  const arr = [...rules.value];
  [arr[i], arr[j]] = [arr[j], arr[i]];
  rules.value = arr;
}

function removeRule(i: number) {
  rules.value = rules.value.filter((_, k) => k !== i);
}

function problemText(p: RowProblem | null) {
  return p ? t(`problem.${p}` as K) : "";
}

async function refreshUndo() {
  if (!inApp) return;
  try {
    undoInfo.value = await FileTools.LastRename();
  } catch {
    undoInfo.value = { available: false, count: 0, time: 0 };
  }
}

async function apply() {
  if (!canRename.value) return;
  busy.value = true;
  try {
    const ops = changedRows.value.map((r) => ({ from: r.path, to: joinSibling(r.path, r.newName) }));
    const rep = await FileTools.ApplyRename(ops);
    say(t("done", { n: rep.count }));
    items.value = [];
    for (const k of Object.keys(siblings)) delete siblings[k];
    await refreshUndo();
  } catch (e) {
    say(String((e as Error)?.message ?? e), true);
  } finally {
    busy.value = false;
  }
}

async function undo() {
  busy.value = true;
  try {
    const rep = await FileTools.UndoRename();
    say(t("undone", { n: rep.count }));
    items.value = [];
    for (const k of Object.keys(siblings)) delete siblings[k];
    await refreshUndo();
  } catch (e) {
    say(String((e as Error)?.message ?? e), true);
  } finally {
    busy.value = false;
  }
}

const undoTitle = computed(() =>
  undoInfo.value.available ? t("undoTitle", { n: undoInfo.value.count, time: new Date(undoInfo.value.time).toLocaleString(locale.value) }) : "",
);

const stopDrop = onFilesDropped((p) => {
  dragOver.value = false;
  if (p.target && p.target !== "rename-drop") return;
  void addPaths(p.paths);
});
onMounted(refreshUndo);
onUnmounted(stopDrop);
</script>

<template>
  <div class="tool-page rn">
    <div class="rn-rules pane">
      <div class="pane-head">
        <span>{{ t("rules") }}</span>
        <span class="spacer" />
        <select class="add" :aria-label="t('addRule')" @change="addRule">
          <option value="">{{ t("addRule") }}</option>
          <option v-for="r in RULE_TYPES" :key="r" :value="r">{{ t(`rule.${r}` as K) }}</option>
        </select>
      </div>
      <div class="rn-rule-list">
        <div v-for="(r, i) in rules" :key="i" class="rule">
          <div class="rule-head">
            <b>{{ i + 1 }}. {{ t(`rule.${r.type}` as K) }}</b>
            <span class="spacer" />
            <button class="icon-btn" :title="t('up')" :disabled="i === 0" @click="moveRule(i, -1)">↑</button>
            <button class="icon-btn" :title="t('down')" :disabled="i === rules.length - 1" @click="moveRule(i, 1)">↓</button>
            <button class="icon-btn" :title="t('remove')" @click="removeRule(i)">×</button>
          </div>

          <template v-if="r.type === 'replace'">
            <div class="two">
              <input v-model="r.find" type="text" :placeholder="t('find')" :aria-label="t('find')" />
              <input v-model="r.with" type="text" :placeholder="t('replaceWith')" :aria-label="t('replaceWith')" />
            </div>
            <div class="chips">
              <label class="check"><input v-model="r.regex" type="checkbox" /> {{ t("regex") }}</label>
              <label class="check"><input v-model="r.caseSensitive" type="checkbox" /> {{ t("matchCase") }}</label>
              <label class="check"><input v-model="r.all" type="checkbox" /> {{ t("all") }}</label>
              <select v-model="r.scope" :aria-label="t('position')">
                <option value="name">{{ t("scopeName") }}</option>
                <option value="ext">{{ t("scopeExt") }}</option>
                <option value="all">{{ t("scopeAll") }}</option>
              </select>
            </div>
            <p v-if="ruleError(r)" class="hint danger mono">{{ ruleError(r) }}</p>
          </template>

          <template v-else-if="r.type === 'insert'">
            <div class="two">
              <input v-model="r.text" type="text" :placeholder="t('text')" :aria-label="t('text')" />
              <select v-model="r.where" :aria-label="t('position')">
                <option value="prefix">{{ t("prefix") }}</option>
                <option value="suffix">{{ t("suffix") }}</option>
              </select>
            </div>
          </template>

          <template v-else-if="r.type === 'sequence'">
            <div class="four">
              <label>{{ t("start") }}<input v-model.number="r.start" type="number" /></label>
              <label>{{ t("step") }}<input v-model.number="r.step" type="number" /></label>
              <label>{{ t("pad") }}<input v-model.number="r.pad" type="number" min="0" max="12" /></label>
              <label>{{ t("separator") }}<input v-model="r.sep" type="text" /></label>
            </div>
            <select v-model="r.where" :aria-label="t('position')">
              <option value="prefix">{{ t("prefix") }}</option>
              <option value="suffix">{{ t("suffix") }}</option>
            </select>
          </template>

          <template v-else-if="r.type === 'case'">
            <div class="two">
              <select v-model="r.mode">
                <option value="lower">{{ t("lower") }}</option>
                <option value="upper">{{ t("upper") }}</option>
                <option value="title">{{ t("title") }}</option>
                <option value="sentence">{{ t("sentence") }}</option>
              </select>
              <select v-model="r.scope" :aria-label="t('position')">
                <option value="name">{{ t("scopeName") }}</option>
                <option value="ext">{{ t("scopeExt") }}</option>
                <option value="all">{{ t("scopeAll") }}</option>
              </select>
            </div>
          </template>

          <template v-else-if="r.type === 'ext'">
            <div class="two">
              <select v-model="r.mode">
                <option value="set">{{ t("extSet") }}</option>
                <option value="lower">{{ t("extLower") }}</option>
                <option value="upper">{{ t("extUpper") }}</option>
                <option value="remove">{{ t("extRemove") }}</option>
              </select>
              <input v-if="r.mode === 'set'" v-model="r.ext" type="text" :placeholder="t('extName')" :aria-label="t('extName')" />
            </div>
          </template>

          <template v-else-if="r.type === 'remove'">
            <div class="two">
              <label>{{ t("from") }}<input v-model.number="r.from" type="number" min="0" /></label>
              <label>{{ t("howMany") }}<input v-model.number="r.count" type="number" min="0" /></label>
            </div>
            <label class="check"><input v-model="r.fromEnd" type="checkbox" /> {{ t("fromEnd") }}</label>
          </template>

          <template v-else-if="r.type === 'date'">
            <div class="two">
              <label>{{ t("dateFormat") }}<input v-model="r.format" type="text" class="mono" /></label>
              <label>{{ t("separator") }}<input v-model="r.sep" type="text" /></label>
            </div>
            <select v-model="r.where" :aria-label="t('position')">
              <option value="prefix">{{ t("prefix") }}</option>
              <option value="suffix">{{ t("suffix") }}</option>
            </select>
            <p class="hint mono">{{ t("dateHint") }}</p>
          </template>
        </div>
        <p class="hint hint-end">{{ t("hint") }}</p>
      </div>
    </div>

    <div class="rn-files pane">
      <div class="pane-head">
        <span>{{ items.length ? t("count", { n: items.length, c: changedRows.length }) : t("preview") }}</span>
        <span class="spacer" />
        <button class="icon-btn" :disabled="items.length < 2" @click="sortBy('name')">{{ t("sortName") }}</button>
        <button class="icon-btn" :disabled="items.length < 2" @click="sortBy('date')">{{ t("sortDate") }}</button>
        <button v-if="inApp" class="icon-btn" :disabled="busy" @click="addFolder">{{ t("addFolder") }}</button>
        <button class="icon-btn" :disabled="busy" @click="addFiles">{{ t("addFiles") }}</button>
        <button class="icon-btn" :disabled="busy || !items.length" @click="clear">{{ t("clear") }}</button>
      </div>
      <div id="rename-drop" class="rn-table" :class="{ over: dragOver }" data-file-drop-target @dragenter="dragOver = true" @dragleave="dragOver = false">
        <div v-if="!items.length" class="empty muted" role="button" tabindex="0" @click="addFiles" @keydown.enter.prevent="addFiles">⇪ {{ t("drop") }}</div>
        <table v-else class="data">
          <thead>
            <tr>
              <th class="num idx">#</th>
              <th>{{ t("colOld") }}</th>
              <th>{{ t("colNew") }}</th>
              <th class="x" />
            </tr>
          </thead>
          <tbody>
            <tr v-for="(r, i) in rows" :key="r.path" :class="{ bad: r.problem, same: !r.changed }">
              <td class="num idx muted">{{ i + 1 }}</td>
              <td class="nm" :title="r.path">{{ r.oldName }}</td>
              <td class="nm">
                <template v-if="r.changed">
                  <span class="arrow">→</span> <b :class="{ danger: r.problem }">{{ r.newName }}</b>
                  <div v-if="r.problem" class="hint danger">{{ problemText(r.problem) }}</div>
                </template>
                <span v-else class="muted">{{ t("unchanged") }}</span>
              </td>
              <td class="x"><button v-if="!busy" class="icon-btn" :title="t('remove')" @click="removeAt(i)">×</button></td>
            </tr>
          </tbody>
        </table>
      </div>
      <div class="pane-head rn-foot">
        <button class="btn" :disabled="busy || !undoInfo.available" :title="undoTitle" @click="undo">{{ t("undo") }}</button>
        <span v-if="message" :class="message.error ? 'danger' : 'ok'" class="msg" :title="message.text">{{ message.text }}</span>
        <span v-else-if="!inApp" class="muted msg">{{ t("needApp") }}</span>
        <span v-else-if="problems.length" class="danger msg">{{ t("blocked") }}</span>
        <span class="spacer" />
        <button class="btn primary" :disabled="!canRename" @click="apply">{{ busy ? t("renaming") : t("rename", { n: changedRows.length }) }}</button>
      </div>
    </div>
  </div>
</template>

<style scoped>
.rn {
  display: grid;
  grid-template-columns: 330px minmax(0, 1fr);
  gap: 12px;
}
.rn-rules,
.rn-files {
  min-height: 0;
}
.rn-rule-list {
  flex: 1;
  overflow: auto;
  padding: 8px;
  min-height: 0;
}
.add {
  max-width: 150px;
}
.rule {
  border: 1px solid var(--line);
  border-radius: 8px;
  padding: 8px 10px;
  margin-bottom: 8px;
  display: flex;
  flex-direction: column;
  gap: 6px;
  background: var(--soft);
}
.rule-head {
  display: flex;
  align-items: center;
  gap: 2px;
  font-size: 12px;
}
.rule-head .icon-btn {
  padding: 0 6px;
}
.rule input[type="text"],
.rule input[type="number"],
.rule select {
  width: 100%;
  min-width: 0;
  background: var(--panel);
  border: 1px solid var(--line);
  border-radius: 6px;
  padding: 3px 7px;
}
.rule label:not(.check) {
  display: flex;
  flex-direction: column;
  gap: 2px;
  font-size: 11px;
  color: var(--muted);
  min-width: 0;
}
.two {
  display: grid;
  grid-template-columns: 1fr 1fr;
  gap: 6px;
}
.four {
  display: grid;
  grid-template-columns: repeat(4, minmax(0, 1fr));
  gap: 6px;
}
.chips {
  display: flex;
  flex-wrap: wrap;
  gap: 4px 10px;
  align-items: center;
  font-size: 12px;
}
.chips select {
  width: auto;
}
.hint-end {
  padding: 4px 2px 8px;
}
.rn-table {
  flex: 1;
  overflow: auto;
  min-height: 0;
}
.rn-table.over,
.rn-table.file-drop-target-active {
  background: var(--accent-soft);
}
.empty {
  height: 100%;
  min-height: 140px;
  display: flex;
  align-items: center;
  justify-content: center;
  cursor: pointer;
  text-align: center;
  padding: 16px;
}
table.data td.nm {
  overflow-wrap: anywhere;
  user-select: text;
  max-width: 0;
  width: 46%;
}
table.data .idx {
  width: 38px;
}
table.data .x {
  width: 34px;
  padding: 2px;
}
tr.bad td {
  background: color-mix(in srgb, var(--danger) 10%, transparent);
}
tr.same td {
  opacity: 0.6;
}
.arrow {
  color: var(--muted);
}
.rn-foot {
  border-top: 1px solid var(--line);
  border-bottom: 0;
  gap: 8px;
  padding: 6px 10px;
}
.msg {
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
</style>
