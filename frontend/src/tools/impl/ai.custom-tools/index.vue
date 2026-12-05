<script setup lang="ts">
// ai.custom-tools: create, edit, import and export prompt-template tools. Saved
// tools live in settings.aiCustomTools and show up in the palette and the AI
// category (see tools/custom.ts); Runner.vue runs them.
import { computed, ref, watch } from "vue";
import { useRoute } from "vue-router";
import { settings } from "../../../stores/settings";
import { useToolI18n } from "../../toolkit/i18n";
import { pickTextFile, saveFile } from "../../toolkit/file";
import { modelChoices } from "../../toolkit/ai";
import { customToolId } from "../../custom";
import messages from "./messages";
import ToolRun from "./ToolRun.vue";
import {
  KINDS,
  LIMITS,
  builtinTemplates,
  exportTools,
  extractVariables,
  fromTemplate,
  newVariable,
  parseImport,
  slugify,
  undeclared,
  validateTool,
  type AICustomTool,
  type Problem,
} from "./template";

const ID = "ai.custom-tools";
const { t, locale } = useToolI18n(messages);
const route = useRoute();

const tools = computed<AICustomTool[]>(() => settings.aiCustomTools ?? []);
const clone = <T,>(x: T): T => JSON.parse(JSON.stringify(x));
const blank = (): AICustomTool => ({ id: "", name: "", description: "", icon: "", system: "", prompt: "", variables: [], model: { provider: "", model: "" } });

// ---- editing state ----
const draft = ref<AICustomTool | null>(null);
const isNew = computed(() => !!draft.value && !draft.value.id);
const saved = ref("");
const dirty = computed(() => !!draft.value && JSON.stringify(draft.value) !== saved.value);
const tab = ref<"edit" | "try">("edit");
const problems = ref<Problem[]>([]);
const message = ref("");
const removing = ref("");
const pending = ref<null | (() => void)>(null);

function load(t0: AICustomTool | null) {
  draft.value = t0 ? clone({ ...t0, variables: t0.variables ?? [] }) : null;
  saved.value = t0 && t0.id ? JSON.stringify(draft.value) : "";
  problems.value = [];
  message.value = "";
  removing.value = "";
  pending.value = null;
  tab.value = "edit";
}
/** Run `go` now, or after the user decides what to do with unsaved changes. */
function guard(go: () => void) {
  if (dirty.value || (isNew.value && draft.value && (draft.value.name || draft.value.prompt))) pending.value = go;
  else go();
}
const select = (x: AICustomTool) => guard(() => load(x));
const create = () => guard(() => load(blank()));
const templateList = computed(() => builtinTemplates(locale.value));
const selectedTemplate = ref("");
watch(selectedTemplate, (k) => {
  const tpl = templateList.value.find((x) => x.key === k);
  if (tpl) guard(() => load(fromTemplate(tpl)));
  selectedTemplate.value = "";
});

// Open the tool named by ?edit=<id> (from the runner page's Edit button).
watch(
  () => route.query.edit,
  (id) => {
    const x = tools.value.find((y) => y.id === id);
    if (x) load(x);
  },
  { immediate: true },
);

// If the tool being edited is deleted elsewhere, close the editor.
watch(tools, (list) => {
  if (draft.value?.id && !list.some((x) => x.id === draft.value!.id)) load(null);
});

/** Validate and store the draft. Returns true when saved. */
function save(): boolean {
  const d = draft.value;
  if (!d) return false;
  const out = clone(d);
  out.name = out.name.trim();
  out.icon = out.icon.trim();
  out.variables = (out.variables ?? []).map((v) => ({ ...v, label: v.label.trim() || v.name, options: v.kind === "select" ? (v.options ?? []).map((o) => o.trim()).filter(Boolean) : [] }));
  const ps = validateTool(out);
  if (isNew.value && tools.value.length >= LIMITS.tools) ps.push({ code: "tooMany", at: "tools" });
  problems.value = ps;
  if (ps.length) return false;
  if (isNew.value) out.id = slugify(out.name, tools.value.map((x) => x.id));
  settings.aiCustomTools = isNew.value ? [...tools.value, out] : tools.value.map((x) => (x.id === out.id ? out : x));
  load(out);
  message.value = t("saved");
  return true;
}
function saveAndContinue() {
  const go = pending.value;
  if (save()) go?.();
  else pending.value = null;
}
function discardAndContinue() {
  const go = pending.value;
  pending.value = null;
  go?.();
}
function revert() {
  const d = draft.value;
  load(d?.id ? (tools.value.find((x) => x.id === d.id) ?? null) : null);
}

function duplicate(x: AICustomTool) {
  guard(() => {
    const copy = clone(x);
    copy.name = (x.name + t("copySuffix")).slice(0, LIMITS.name);
    copy.id = slugify(x.id, tools.value.map((y) => y.id));
    settings.aiCustomTools = [...tools.value, copy];
    load(copy);
  });
}
function remove(x: AICustomTool) {
  settings.aiCustomTools = tools.value.filter((y) => y.id !== x.id);
  removing.value = "";
  if (draft.value?.id === x.id) load(null);
}

// ---- variables ----
const optionsText = (v: { options: string[] | null }) => (v.options ?? []).join("\n");
function addVariable() {
  if (!draft.value) return;
  const names = new Set(draft.value.variables?.map((v) => v.name));
  let n = 1;
  while (names.has(`var${n}`)) n++;
  (draft.value.variables ??= []).push(newVariable(`var${n}`));
}
function detect() {
  const d = draft.value;
  if (!d) return;
  const used = new Set(extractVariables(d.system + "\n" + d.prompt));
  const missing = undeclared(d).filter((n) => used.has(n));
  for (const name of missing.slice(0, Math.max(0, LIMITS.variables - (d.variables?.length ?? 0)))) (d.variables ??= []).push(newVariable(name));
  message.value = missing.length ? t("detected", { n: missing.length }) : t("nothingDetected");
}
function move(i: number, d: number) {
  const vs = draft.value?.variables;
  if (!vs || i + d < 0 || i + d >= vs.length) return;
  [vs[i], vs[i + d]] = [vs[i + d], vs[i]];
}
const missingVars = computed(() => (draft.value ? undeclared(draft.value) : []));
const modelValue = computed({
  get: () => (draft.value?.model?.model ? `${draft.value.model.provider}\u0000${draft.value.model.model}` : ""),
  set: (v: string) => {
    if (!draft.value) return;
    const [provider, model] = v ? v.split("\u0000") : ["", ""];
    draft.value.model = { provider, model };
  },
});
const problemText = (p: Problem) =>
  p.code === "tooMany" && p.at === "tools" ? t("p.tooManyTools", { max: LIMITS.tools }) : t(`p.${p.code}` as "p.name", { at: p.at ?? "", max: LIMITS.variables });

// ---- import / export ----
async function importFile() {
  message.value = "";
  const f = await pickTextFile(".json,application/json");
  if (!f) return;
  const r = parseImport(f.text, tools.value.map((x) => x.id), tools.value.length);
  if (r.error) {
    message.value = r.error === "json" ? t("importJson") : r.error === "shape" ? t("importShape") : t("importTooMany", { max: LIMITS.tools });
    return;
  }
  if (!r.tools.length) {
    message.value = t("importNone", { skipped: r.skipped });
    return;
  }
  settings.aiCustomTools = [...tools.value, ...r.tools];
  message.value = r.skipped ? t("importSkipped", { n: r.tools.length, skipped: r.skipped }) : t("importDone", { n: r.tools.length });
}
async function doExport(list: AICustomTool[], name: string) {
  message.value = "";
  const path = await saveFile(name, exportTools(list));
  if (path) message.value = t("exported", { path });
}
const tryToolId = computed(() => (draft.value?.id ? customToolId(draft.value.id) : ID));
</script>

<template>
  <div class="tool-page ct">
    <aside class="pane ct-list">
      <div class="pane-head">
        <b>{{ t("myTools") }}</b>
        <span class="spacer" />
        <button class="btn primary" @click="create">{{ t("newTool") }}</button>
      </div>
      <div class="ct-list-body">
        <ul v-if="tools.length">
          <li v-for="x in tools" :key="x.id" :class="{ on: draft?.id === x.id }">
            <button class="ct-item" @click="select(x)">
              <span class="ct-ic">{{ x.icon || "✨" }}</span>
              <span class="ct-txt">
                <b>{{ x.name }}</b>
                <small v-if="x.description" class="muted">{{ x.description }}</small>
              </span>
            </button>
            <div v-if="removing === x.id" class="ct-confirm">
              <small class="danger">{{ t("removeAsk", { name: x.name }) }}</small>
              <span>
                <button class="btn" @click="remove(x)">{{ t("confirmRemove") }}</button>
                <button class="btn" @click="removing = ''">{{ t("cancel") }}</button>
              </span>
            </div>
            <div v-else class="ct-row-actions">
              <RouterLink class="icon-btn" :to="`/tool/${customToolId(x.id)}`">{{ t("openRunner") }}</RouterLink>
              <button class="icon-btn" @click="duplicate(x)">{{ t("duplicate") }}</button>
              <button class="icon-btn" @click="removing = x.id">{{ t("remove") }}</button>
            </div>
          </li>
        </ul>
        <p v-else class="muted ct-hint">{{ t("noTools") }}</p>

        <label class="field">
          <span>{{ t("templates") }}</span>
          <select v-model="selectedTemplate">
            <option value="">{{ t("fromTemplate") }}…</option>
            <option v-for="x in templateList" :key="x.key" :value="x.key">{{ x.tool.icon }} {{ x.tool.name }}</option>
          </select>
        </label>
      </div>
      <div class="ct-list-foot">
        <button class="btn" @click="importFile">{{ t("import") }}</button>
        <button class="btn" :disabled="!tools.length" @click="doExport(tools, 'omnikit-ai-tools.json')">{{ t("exportAll") }}</button>
        <small class="muted ct-hint">{{ t("importNote") }}</small>
      </div>
    </aside>

    <section class="ct-main">
      <div v-if="pending" class="pane ct-pending">
        <span>{{ t("unsaved") }}</span>
        <span class="spacer" />
        <button class="btn primary" @click="saveAndContinue">{{ t("save") }}</button>
        <button class="btn" @click="discardAndContinue">{{ t("revert") }}</button>
        <button class="btn" @click="pending = null">{{ t("cancel") }}</button>
      </div>

      <template v-if="draft">
        <div class="opts-row">
          <div class="seg">
            <button :class="{ on: tab === 'edit' }" @click="tab = 'edit'">{{ t("tabEdit") }}</button>
            <button :class="{ on: tab === 'try' }" :disabled="!draft.prompt.trim()" @click="tab = 'try'">{{ t("tabTry") }}</button>
          </div>
          <small v-if="dirty" class="muted">● {{ t("unsaved") }}</small>
          <small v-if="draft.id" class="muted mono">{{ t("toolId", { id: customToolId(draft.id) }) }}</small>
          <span class="spacer" />
          <small v-if="message" class="ok">{{ message }}</small>
        </div>

        <div v-show="tab === 'edit'" class="pane ct-edit">
          <div class="ct-form">
            <div class="ct-two">
              <label class="field ct-grow">
                <span>{{ t("name") }}</span>
                <input v-model="draft.name" type="text" :placeholder="t('namePh')" :maxlength="LIMITS.name" />
              </label>
              <label class="field ct-icon">
                <span>{{ t("icon") }}</span>
                <input v-model="draft.icon" type="text" :placeholder="t('iconPh')" maxlength="8" />
              </label>
            </div>
            <label class="field">
              <span>{{ t("description") }}</span>
              <input v-model="draft.description" type="text" :placeholder="t('descriptionPh')" :maxlength="LIMITS.description" />
            </label>
            <label class="field">
              <span>{{ t("system") }}</span>
              <textarea v-model="draft.system" rows="3" spellcheck="false" :placeholder="t('systemPh')" />
            </label>
            <label class="field">
              <span>{{ t("prompt") }}</span>
              <textarea v-model="draft.prompt" rows="7" spellcheck="false" :placeholder="t('promptPh')" />
              <small class="muted">{{ t("promptHelp") }}</small>
            </label>
            <p v-if="missingVars.length" class="danger ct-hint">{{ t("undeclaredWarn", { list: missingVars.join(", ") }) }}</p>

            <div class="ct-vars-head">
              <b>{{ t("variables") }}</b>
              <span class="spacer" />
              <button class="btn" :disabled="!missingVars.length" @click="detect">{{ t("detect") }}</button>
              <button class="btn" :disabled="(draft.variables?.length ?? 0) >= LIMITS.variables" @click="addVariable">{{ t("addVariable") }}</button>
            </div>
            <div v-for="(v, i) in draft.variables" :key="i" class="ct-var">
              <div class="ct-two">
                <label class="field ct-grow"><span>{{ t("varName") }}</span><input v-model="v.name" type="text" class="mono" /></label>
                <label class="field ct-grow"><span>{{ t("varLabel") }}</span><input v-model="v.label" type="text" /></label>
                <label class="field">
                  <span>{{ t("varKind") }}</span>
                  <select v-model="v.kind">
                    <option v-for="k in KINDS" :key="k" :value="k">{{ t(k === "text" ? "kindText" : k === "textarea" ? "kindTextarea" : "kindSelect") }}</option>
                  </select>
                </label>
              </div>
              <div class="ct-two">
                <label v-if="v.kind === 'select'" class="field ct-grow">
                  <span>{{ t("varOptions") }}</span>
                  <textarea :value="optionsText(v)" rows="3" @input="v.options = ($event.target as HTMLTextAreaElement).value.split('\n')" />
                </label>
                <label class="field ct-grow">
                  <span>{{ t("varDefault") }}</span>
                  <input v-model="v.default" type="text" />
                </label>
                <span class="ct-var-btns">
                  <button class="icon-btn" :title="t('moveUp')" :disabled="i === 0" @click="move(i, -1)">↑</button>
                  <button class="icon-btn" :title="t('moveDown')" :disabled="i === (draft.variables?.length ?? 0) - 1" @click="move(i, 1)">↓</button>
                  <button class="icon-btn" :title="t('removeVar')" @click="draft.variables!.splice(i, 1)">✕</button>
                </span>
              </div>
            </div>

            <label class="field">
              <span>{{ t("model") }}</span>
              <select v-model="modelValue">
                <option value="">{{ t("modelDefault") }}</option>
                <option v-for="c in modelChoices" :key="c.label" :value="`${c.ref.provider}\u0000${c.ref.model}`">{{ c.label }}</option>
              </select>
            </label>
          </div>
          <div class="ct-foot">
            <ul v-if="problems.length" class="danger ct-problems">
              <li v-for="(p, i) in problems" :key="i">{{ problemText(p) }}</li>
            </ul>
            <span class="spacer" />
            <button v-if="draft.id" class="btn" @click="doExport([draft], `${draft.id}.json`)">{{ t("exportOne") }}</button>
            <button class="btn" :disabled="!dirty && !isNew" @click="revert">{{ t("revert") }}</button>
            <button class="btn primary" :disabled="!dirty && !isNew" @click="save">{{ t("save") }}</button>
          </div>
        </div>

        <ToolRun v-if="tab === 'try'" :key="draft.id || 'new'" :tool="draft" :tool-id="tryToolId" />
      </template>
      <div v-else class="pane ct-empty">
        <p class="muted">{{ t("pickOne") }}</p>
      </div>
    </section>
  </div>
</template>

<style scoped>
.ct {
  flex-direction: row;
  gap: 12px;
}
.ct-list {
  width: 260px;
  flex: none;
}
.ct-list-body {
  flex: 1;
  overflow: auto;
  padding: 8px;
  display: flex;
  flex-direction: column;
  gap: 10px;
  min-height: 0;
}
.ct-list ul {
  list-style: none;
  margin: 0;
  padding: 0;
  display: flex;
  flex-direction: column;
  gap: 6px;
}
.ct-list li {
  border: 1px solid var(--line);
  border-radius: 8px;
  background: var(--panel);
}
.ct-list li.on {
  border-color: var(--accent);
  background: var(--accent-soft);
}
.ct-item {
  display: flex;
  gap: 8px;
  align-items: center;
  width: 100%;
  text-align: left;
  border: 0;
  background: none;
  padding: 6px 8px 2px;
  min-width: 0;
}
.ct-ic {
  font-size: 18px;
}
.ct-txt {
  display: flex;
  flex-direction: column;
  min-width: 0;
}
.ct-txt b,
.ct-txt small {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.ct-row-actions {
  display: flex;
  gap: 2px;
  padding: 0 4px 4px;
  font-size: 12px;
}
.ct-row-actions a {
  text-decoration: none;
}
.ct-confirm {
  display: flex;
  flex-direction: column;
  gap: 4px;
  padding: 4px 8px 8px;
}
.ct-confirm span {
  display: flex;
  gap: 6px;
}
.ct-list-foot {
  display: flex;
  flex-wrap: wrap;
  gap: 6px;
  padding: 8px;
  border-top: 1px solid var(--line);
}
.ct-hint {
  margin: 0;
  font-size: 12px;
  line-height: 1.5;
}
.ct-main {
  flex: 1;
  min-width: 0;
  display: flex;
  flex-direction: column;
  gap: 8px;
  min-height: 0;
}
.ct-pending {
  flex-direction: row;
  align-items: center;
  gap: 8px;
  padding: 8px 12px;
  border-color: var(--accent);
}
.ct-edit {
  flex: 1;
  min-height: 0;
}
.ct-form {
  flex: 1;
  overflow: auto;
  padding: 12px;
  display: flex;
  flex-direction: column;
  gap: 10px;
  min-height: 0;
}
.ct-form > *,
.ct-list-body > * {
  flex: none;
}
.ct-form input,
.ct-form select,
.ct-form textarea {
  width: 100%;
}
.ct-form textarea {
  background: var(--panel);
  border: 1px solid var(--line);
  border-radius: 6px;
  padding: 6px 8px;
  color: var(--text);
  font: 13px/1.5 var(--mono);
  resize: vertical;
}
.ct-two {
  display: flex;
  gap: 8px;
  align-items: flex-end;
}
.ct-grow {
  flex: 1;
  min-width: 0;
}
.ct-icon {
  width: 64px;
}
.ct-vars-head {
  display: flex;
  align-items: center;
  gap: 6px;
  margin-top: 4px;
}
.ct-var {
  display: flex;
  flex-direction: column;
  gap: 6px;
  padding: 8px;
  background: var(--soft);
  border-radius: 8px;
}
.ct-var-btns {
  display: flex;
}
.ct-foot {
  display: flex;
  align-items: flex-start;
  gap: 8px;
  padding: 8px 12px;
  border-top: 1px solid var(--line);
}
.ct-problems {
  margin: 0;
  padding-left: 16px;
  font-size: 12px;
}
.ct-empty {
  flex: 1;
  align-items: center;
  justify-content: center;
}
</style>
