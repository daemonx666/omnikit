<script setup lang="ts">
import { computed, ref } from "vue";
import { useToolI18n } from "../../toolkit/i18n";
import { usePersisted } from "../../toolkit/persisted";
import { readText } from "../../toolkit/clipboard";
import { aiConfigured, userMessage } from "../../toolkit/ai";
import AiModelPicker from "../../toolkit/AiModelPicker.vue";
import AiOutput from "../../toolkit/AiOutput.vue";
import AiSetup from "../../toolkit/AiSetup.vue";
import { takePendingInput } from "../../../stores/handoff";
import { chunkText } from "../ai.summarize/chunk";
import { useAiTask } from "../ai.summarize/task";
import { computeDiff, inlineSpans } from "../text.diff/diff";
import messages from "./messages";
import { MODES, canPolish, cleanResult, polishSystem, polishUser, type PolishMode } from "./prompts";

const ID = "ai.polish";
const CHUNK = 6000;
const { t, locale } = useToolI18n(messages);

const input = ref(takePendingInput(ID) ?? "");
const mode = usePersisted<PolishMode>(ID, "mode", "fix");
const instruction = usePersisted(ID, "instruction", "");
const keepLanguage = usePersisted(ID, "keepLanguage", true);
const view = ref<"result" | "diff">("result");

const task = useAiTask();
const chars = computed(() => input.value.trim().length);
const opts = computed(() => ({ mode: mode.value, instruction: instruction.value, keepLanguage: keepLanguage.value }));
const canRun = computed(() => aiConfigured.value && chars.value > 0 && canPolish(opts.value) && !task.running.value);
const chunks = computed(() => chunkText(input.value, CHUNK));

// Text of the last run's input, so the diff stays right when the user edits the box afterwards.
const ranInput = ref("");
const shown = computed(() => (task.running.value ? task.text.value : cleanResult(task.text.value)));

async function polish() {
  if (!canRun.value) return;
  const parts = chunkText(input.value, CHUNK);
  const o = { ...opts.value };
  ranInput.value = input.value;
  view.value = "result";
  await task.run(async (h) => {
    for (let i = 0; i < parts.length; i++) {
      h.progress(i, parts.length);
      if (i > 0) h.append("\n\n");
      await h.ask({ toolId: ID, system: polishSystem(o), messages: [userMessage(polishUser(parts[i]))], temperature: 0.3 }, { stream: true });
    }
  });
}

const diff = computed(() => {
  if (task.running.value || !shown.value.trim()) return null;
  const d = computeDiff(ranInput.value, shown.value, { mode: "words", ignoreWhitespace: false, ignoreCase: false });
  return { spans: inlineSpans(d.segments), added: d.added, removed: d.removed, identical: d.identical };
});

function accept() {
  input.value = shown.value;
  task.text.value = "";
  view.value = "result";
}

async function paste() {
  try {
    input.value = await readText();
  } catch {
    /* clipboard unavailable */
  }
}
function onKey(e: KeyboardEvent) {
  if (e.key === "Enter" && (e.metaKey || e.ctrlKey)) {
    e.preventDefault();
    void polish();
  }
}
const statusLine = computed(() => {
  if (task.progress.value && task.progress.value.total > 1) return t("progress", { done: task.progress.value.done + 1, total: task.progress.value.total });
  if (task.cancelled.value) return t("stopped");
  if (mode.value === "custom" && !instruction.value.trim()) return t("needInstruction");
  return "";
});
</script>

<template>
  <div class="tool-page">
    <AiSetup v-if="!aiConfigured" compact />
    <div class="opts-row">
      <div class="seg">
        <button v-for="m in MODES" :key="m" :class="{ on: mode === m }" @click="mode = m">{{ t(m) }}</button>
      </div>
      <input v-if="mode === 'custom'" v-model="instruction" type="text" class="instr" :aria-label="t('instruction')" :placeholder="t('instructionPlaceholder')" />
      <label class="check"><input v-model="keepLanguage" type="checkbox" /> {{ t("keepLanguage") }}</label>
      <span class="spacer" />
      <AiModelPicker :tool-id="ID" />
    </div>

    <div class="panes">
      <div class="pane">
        <div class="pane-head">
          {{ t("original") }}
          <span class="spacer" />
          <small class="muted">{{ t("chars", { n: chars.toLocaleString(locale) }) }}</small>
          <button class="icon-btn" @click="paste">{{ t("paste") }}</button>
          <button class="icon-btn" :disabled="!input" @click="input = ''">{{ t("clear") }}</button>
        </div>
        <textarea v-model="input" spellcheck="false" :placeholder="t('placeholder')" @keydown="onKey" />
      </div>

      <div class="col">
        <div class="tabs">
          <div class="seg">
            <button :class="{ on: view === 'result' }" @click="view = 'result'">{{ t("result") }}</button>
            <button :class="{ on: view === 'diff' }" :disabled="!diff" @click="view = 'diff'">{{ t("diff") }}</button>
          </div>
          <small v-if="view === 'diff' && diff && !diff.identical" class="muted">{{ t("diffSummary", { added: diff.added, removed: diff.removed }) }}</small>
          <span class="spacer" />
          <button class="btn" :disabled="!diff || diff.identical" :title="t('acceptTip')" @click="accept">{{ t("accept") }}</button>
        </div>
        <AiOutput
          v-show="view === 'result'"
          :text="shown"
          :running="task.running.value"
          :error="task.error.value"
          :usage="task.usage.value"
          :markdown="false"
          :placeholder="t('resultPlaceholder')"
          :can-regenerate="canRun"
          @stop="task.stop"
          @regenerate="polish"
        />
        <div v-show="view === 'diff'" class="pane diff selectable">
          <p v-if="!diff" class="muted pad">{{ t("diffEmpty") }}</p>
          <p v-else-if="diff.identical" class="ok pad">{{ t("identical") }}</p>
          <div v-else class="text-diff">
            <template v-for="(s, i) in diff.spans" :key="i"
              ><del v-if="s.type === 'del'">{{ s.text }}</del><ins v-else-if="s.type === 'add'">{{ s.text }}</ins><span v-else>{{ s.text }}</span></template
            >
          </div>
        </div>
      </div>
    </div>

    <div class="opts-row foot">
      <small class="muted">{{ t("willSend", { n: chars.toLocaleString(locale) }) }}</small>
      <small v-if="chunks.length > 1" class="muted">{{ t("parts", { n: chunks.length }) }}</small>
      <small v-if="statusLine" class="muted">{{ statusLine }}</small>
      <span class="spacer" />
      <button class="btn primary" :disabled="!canRun" @click="polish">{{ t("polish") }}</button>
    </div>
  </div>
</template>

<style scoped>
.instr {
  flex: 1;
  min-width: 180px;
  max-width: 380px;
}
.panes {
  flex: 1;
  min-height: 0;
  display: grid;
  grid-template-columns: 1fr 1fr;
  gap: 12px;
}
.col {
  display: flex;
  flex-direction: column;
  gap: 6px;
  min-height: 0;
  min-width: 0;
}
.col > .pane {
  flex: 1;
}
.tabs {
  display: flex;
  align-items: center;
  gap: 8px;
  min-height: 28px;
}
.panes textarea {
  flex: 1;
  min-height: 0;
  margin: 0;
  padding: 10px 12px;
  border: 0;
  background: transparent;
  resize: none;
  outline: none;
  font-size: 13px;
  line-height: 1.6;
}
.diff {
  overflow: auto;
}
.pad {
  margin: 0;
  padding: 12px 14px;
}
.text-diff {
  padding: 10px 14px;
  white-space: pre-wrap;
  word-break: break-word;
  line-height: 1.7;
  font-size: 13px;
}
del {
  background: color-mix(in srgb, var(--danger) 25%, transparent);
  color: var(--danger);
  text-decoration: line-through;
}
ins {
  background: color-mix(in srgb, var(--ok) 25%, transparent);
  color: var(--ok);
  text-decoration: none;
}
.foot {
  flex-wrap: nowrap;
}
</style>
