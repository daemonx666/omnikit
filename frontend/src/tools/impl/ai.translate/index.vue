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
import messages from "./messages";
import { LANGS, defaultTarget, detectLang, langName, parseGlossary, relevantGlossary, translateSystem, translateUser, type Tone } from "./prompts";

const ID = "ai.translate";
const CHUNK = 6000;
const { t, locale } = useToolI18n(messages);

const input = ref(takePendingInput(ID) ?? "");
const source = usePersisted(ID, "source", "auto");
const target = usePersisted(ID, "target", "auto");
const tone = usePersisted<Tone>(ID, "tone", "neutral");
const glossaryText = usePersisted(ID, "glossary", "");
const showGlossary = ref(glossaryText.value.trim() !== "");

const task = useAiTask();
const label = (code: string) => LANGS.find((l) => l.code === code)?.label[locale.value] ?? code;

const detected = computed(() => detectLang(input.value));
const effectiveTarget = computed(() => (target.value === "auto" ? defaultTarget(detected.value) : target.value));
const glossary = computed(() => parseGlossary(glossaryText.value));
const applicable = computed(() => relevantGlossary(glossary.value.entries, input.value));
const chunks = computed(() => chunkText(input.value, CHUNK));
const chars = computed(() => input.value.trim().length);
const canRun = computed(() => aiConfigured.value && chars.value > 0 && !task.running.value);

async function translate() {
  if (!canRun.value) return;
  const parts = chunkText(input.value, CHUNK);
  const tgt = effectiveTarget.value;
  const src = source.value;
  const tn = tone.value;
  await task.run(async (h) => {
    for (let i = 0; i < parts.length; i++) {
      h.progress(i, parts.length);
      if (i > 0) h.append("\n\n");
      await h.ask(
        {
          toolId: ID,
          system: translateSystem({ source: src, target: tgt, tone: tn, glossary: relevantGlossary(glossary.value.entries, parts[i]) }),
          messages: [userMessage(translateUser(parts[i]))],
          temperature: 0.2,
        },
        { stream: true },
      );
    }
  });
}

function swap() {
  const from = source.value === "auto" ? detected.value || "en" : source.value;
  const to = effectiveTarget.value;
  source.value = to;
  target.value = from;
  if (task.text.value && !task.running.value) {
    input.value = task.text.value;
    task.text.value = "";
  }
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
    void translate();
  }
}

const sendNote = computed(() =>
  t("willSend", { n: chars.value.toLocaleString(locale.value), glossary: applicable.value.length ? t("withGlossary", { n: applicable.value.length }) : "" }),
);
const statusLine = computed(() => {
  if (task.progress.value && task.progress.value.total > 1) return t("progress", { done: task.progress.value.done + 1, total: task.progress.value.total });
  if (task.cancelled.value) return t("stopped");
  return "";
});
</script>

<template>
  <div class="tool-page">
    <AiSetup v-if="!aiConfigured" compact />
    <div class="opts-row">
      <label class="lang">
        <span class="muted">{{ t("from") }}</span>
        <select v-model="source">
          <option value="auto">{{ t("auto") }}</option>
          <option v-for="l in LANGS" :key="l.code" :value="l.code">{{ label(l.code) }}</option>
        </select>
      </label>
      <button class="btn" :title="t('swapTip')" @click="swap">⇄ {{ t("swap") }}</button>
      <label class="lang">
        <span class="muted">{{ t("to") }}</span>
        <select v-model="target">
          <option value="auto">{{ t("autoTarget") }}</option>
          <option v-for="l in LANGS" :key="l.code" :value="l.code">{{ label(l.code) }}</option>
        </select>
      </label>
      <span class="muted">{{ t("tone") }}</span>
      <div class="seg">
        <button v-for="k in ['neutral', 'formal', 'casual'] as const" :key="k" :class="{ on: tone === k }" @click="tone = k">{{ t(k) }}</button>
      </div>
      <button class="btn" :class="{ on: showGlossary }" @click="showGlossary = !showGlossary">
        {{ glossary.entries.length ? t("glossaryOn", { n: glossary.entries.length }) : t("glossary") }}
      </button>
      <span class="spacer" />
      <AiModelPicker :tool-id="ID" />
    </div>

    <div v-if="showGlossary" class="pane gloss">
      <textarea v-model="glossaryText" class="mono" spellcheck="false" :placeholder="t('glossaryPlaceholder')" />
      <small class="muted">{{ t("glossaryHint") }}</small>
      <small v-if="glossary.invalid.length" class="danger">{{ t("glossaryInvalid", { lines: glossary.invalid.join(", ") }) }}</small>
    </div>

    <div class="panes">
      <div class="pane">
        <div class="pane-head">
          {{ t("source") }}
          <small v-if="source === 'auto' && detected" class="muted">· {{ t("detected", { lang: label(detected), target: langName(effectiveTarget) }) }}</small>
          <span class="spacer" />
          <small class="muted">{{ t("chars", { n: chars.toLocaleString(locale) }) }}</small>
          <button class="icon-btn" @click="paste">{{ t("paste") }}</button>
          <button class="icon-btn" :disabled="!input" @click="input = ''">{{ t("clear") }}</button>
        </div>
        <textarea v-model="input" spellcheck="false" :placeholder="t('placeholder')" @keydown="onKey" />
      </div>
      <AiOutput
        :text="task.text.value"
        :running="task.running.value"
        :error="task.error.value"
        :usage="task.usage.value"
        :markdown="false"
        :placeholder="t('resultPlaceholder')"
        :can-regenerate="canRun"
        @stop="task.stop"
        @regenerate="translate"
      />
    </div>

    <div class="opts-row foot">
      <small class="muted">{{ sendNote }}</small>
      <small v-if="chunks.length > 1" class="muted">{{ t("parts", { n: chunks.length }) }}</small>
      <small v-if="statusLine" class="muted">{{ statusLine }}</small>
      <span class="spacer" />
      <button class="btn primary" :disabled="!canRun" @click="translate">{{ t("translate") }}</button>
    </div>
  </div>
</template>

<style scoped>
.lang {
  display: inline-flex;
  align-items: center;
  gap: 6px;
}
.btn.on {
  background: var(--accent-soft);
  color: var(--accent);
}
.gloss {
  padding: 8px 12px;
  gap: 4px;
}
.gloss textarea {
  height: 70px;
  resize: vertical;
  border: 1px solid var(--line);
  border-radius: 6px;
  background: transparent;
  padding: 6px 8px;
  font: 12.5px/1.5 var(--mono);
}
.panes {
  flex: 1;
  min-height: 0;
  display: grid;
  grid-template-columns: 1fr 1fr;
  gap: 12px;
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
.foot {
  flex-wrap: nowrap;
}
</style>
