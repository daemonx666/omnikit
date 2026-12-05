<script setup lang="ts">
// Runs one custom tool: a form for its variables, the filled prompt (what will be
// sent), and the streamed answer. Used by the runner page and by the editor's "Try it" tab.
import { computed, reactive, ref, watch } from "vue";
import { useToolI18n } from "../../toolkit/i18n";
import { aiConfigured, effectiveModel, userMessage, useAiRun } from "../../toolkit/ai";
import AiModelPicker from "../../toolkit/AiModelPicker.vue";
import AiOutput from "../../toolkit/AiOutput.vue";
import AiSetup from "../../toolkit/AiSetup.vue";
import messages from "./messages";
import { buildPrompt, defaultValues, undeclared, type AICustomTool } from "./template";

const props = defineProps<{ tool: AICustomTool; toolId: string }>();
const { t, locale } = useToolI18n(messages);

const values = reactive<Record<string, string>>({});
function resetValues() {
  for (const k of Object.keys(values)) delete values[k];
  Object.assign(values, defaultValues(props.tool.variables ?? []));
}
resetValues();
// Keep typed values when the tool is edited; only add defaults for new variables.
watch(
  () => (props.tool.variables ?? []).map((v) => `${v.name}\u0000${v.kind}\u0000${v.default}\u0000${(v.options ?? []).join("\u0001")}`).join("\u0002"),
  () => {
    const d = defaultValues(props.tool.variables ?? []);
    const names = new Set(Object.keys(d));
    for (const k of Object.keys(values)) if (!names.has(k)) delete values[k];
    for (const [k, v] of Object.entries(d)) if (!(k in values)) values[k] = v;
    // A select whose chosen option was removed falls back to the default.
    for (const v of props.tool.variables ?? []) if (v.kind === "select" && !(v.options ?? []).includes(values[v.name])) values[v.name] = d[v.name];
  },
);

const filled = computed(() => buildPrompt(props.tool, values));
const missing = computed(() => undeclared(props.tool));
const run = useAiRun();
const showPreview = ref(true);

const fixedModel = computed(() => (props.tool.model?.model ? `${props.tool.model.provider} · ${props.tool.model.model}` : ""));
const modelLabel = computed(() => fixedModel.value || effectiveModel(props.toolId)?.label || "");
const canRun = computed(() => aiConfigured.value && !!filled.value.prompt && !run.running.value);

async function go() {
  if (!canRun.value) return;
  await run.run({
    toolId: props.toolId,
    ...(props.tool.model?.model ? { model: props.tool.model } : {}),
    system: filled.value.system,
    messages: [userMessage(filled.value.prompt)],
  });
}
function onKey(e: KeyboardEvent) {
  if (e.key === "Enter" && (e.metaKey || e.ctrlKey)) {
    e.preventDefault();
    void go();
  }
}
defineExpose({ resetValues });
</script>

<template>
  <div class="tr">
    <div class="pane tr-form">
      <div class="pane-head">
        <b>{{ t("inputs") }}</b>
        <span class="spacer" />
        <button v-if="tool.variables?.length" class="icon-btn" @click="resetValues">{{ t("reset") }}</button>
      </div>
      <div class="tr-body">
        <AiSetup v-if="!aiConfigured" compact />
        <label v-for="v in tool.variables ?? []" :key="v.name" class="field">
          <span>{{ v.label || v.name }}</span>
          <select v-if="v.kind === 'select'" v-model="values[v.name]">
            <option v-for="o in v.options ?? []" :key="o" :value="o">{{ o }}</option>
          </select>
          <textarea v-else-if="v.kind === 'textarea'" v-model="values[v.name]" rows="5" spellcheck="false" @keydown="onKey" />
          <input v-else v-model="values[v.name]" type="text" @keydown.enter.meta.prevent="go" @keydown.enter.ctrl.prevent="go" />
        </label>

        <div class="tr-preview">
          <button class="tr-toggle" @click="showPreview = !showPreview">{{ showPreview ? "▾" : "▸" }} {{ t("preview") }}</button>
          <template v-if="showPreview">
            <template v-if="filled.system">
              <small class="muted">{{ t("previewSystem") }}</small>
              <pre class="selectable">{{ filled.system }}</pre>
            </template>
            <small class="muted">{{ t("previewPrompt") }} · {{ t("chars", { n: filled.prompt.length.toLocaleString(locale) }) }}</small>
            <pre class="selectable">{{ filled.prompt || t("previewEmpty") }}</pre>
          </template>
          <p v-if="missing.length" class="danger tr-note">{{ t("undeclaredWarn", { list: missing.join(", ") }) }}</p>
        </div>
      </div>
      <div class="tr-foot">
        <small class="muted tr-send">{{ modelLabel ? t("willSend", { model: modelLabel }) : t("willSendNoModel") }}</small>
        <button v-if="run.running.value" class="btn" @click="run.stop()">{{ t("stop") }}</button>
        <button v-else class="btn primary" :disabled="!canRun" @click="go">{{ t("run") }}</button>
      </div>
    </div>

    <div class="tr-out">
      <div class="opts-row">
        <small v-if="fixedModel" class="muted">{{ t("toolModel", { model: fixedModel }) }}</small>
        <AiModelPicker v-else :tool-id="toolId" />
        <span class="spacer" />
        <slot name="toolbar" />
      </div>
      <AiOutput
        :text="run.text.value"
        :running="run.running.value"
        :error="run.error.value"
        :usage="run.usage.value"
        :placeholder="t('resultPlaceholder')"
        :can-regenerate="canRun"
        class="tr-result"
        @stop="run.stop()"
        @regenerate="go"
      />
    </div>
  </div>
</template>

<style scoped>
.tr {
  flex: 1;
  min-height: 0;
  display: grid;
  grid-template-columns: minmax(300px, 380px) minmax(0, 1fr);
  gap: 12px;
}
.tr-form {
  min-height: 0;
}
.tr-body {
  flex: 1;
  overflow: auto;
  padding: 10px 12px;
  display: flex;
  flex-direction: column;
  gap: 10px;
  min-height: 0;
}
.tr-body > * {
  flex: none;
}
.tr-body textarea,
.tr-body input,
.tr-body select {
  width: 100%;
}
.tr-body textarea {
  background: var(--panel);
  border: 1px solid var(--line);
  border-radius: 6px;
  padding: 6px 8px;
  color: var(--text);
  font: inherit;
  resize: vertical;
}
.tr-note {
  margin: 0;
  font-size: 12px;
}
.tr-preview {
  display: flex;
  flex-direction: column;
  gap: 4px;
  padding: 8px;
  background: var(--soft);
  border-radius: 6px;
}
.tr-preview pre {
  margin: 0 0 4px;
  white-space: pre-wrap;
  word-break: break-word;
  font: 12px/1.5 var(--mono);
  max-height: 180px;
  overflow: auto;
}
.tr-toggle {
  align-self: flex-start;
  border: 0;
  background: none;
  padding: 0;
  color: var(--text);
  font-weight: 600;
  font-size: 12px;
}
.tr-foot {
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 8px 12px;
  border-top: 1px solid var(--line);
}
.tr-send {
  flex: 1;
  line-height: 1.4;
}
.tr-out {
  min-width: 0;
  min-height: 0;
  display: flex;
  flex-direction: column;
  gap: 8px;
}
.tr-result {
  flex: 1;
}
</style>
