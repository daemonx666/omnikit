<script setup lang="ts">
import { computed, onBeforeUnmount, ref, shallowRef, watch } from "vue";
import CopyButton from "../../toolkit/CopyButton.vue";
import { useToolI18n } from "../../toolkit/i18n";
import { usePersisted } from "../../toolkit/persisted";
import { takePendingInput } from "../../../stores/handoff";
import messages from "./messages";
import { toPieces, type FindResult } from "./find";
import { createFindRunner, FindSupersededError, FindTimeoutError } from "./runner";

const ID = "text.find-replace";
const { t } = useToolI18n(messages);

const text = ref(takePendingInput(ID) ?? "");
const pattern = ref("");
const replacement = ref("");
const regex = usePersisted(ID, "regex", false);
const caseSensitive = usePersisted(ID, "caseSensitive", false);
const wholeWord = usePersisted(ID, "wholeWord", false);
const multiline = usePersisted(ID, "multiline", false);

const runner = createFindRunner(1000);
const result = shallowRef<Extract<FindResult, { ok: true }> | null>(null);
const error = ref("");
const busy = ref(false);
let seq = 0;
let timer: ReturnType<typeof setTimeout> | undefined;

async function run() {
  const id = ++seq;
  busy.value = true;
  try {
    const r = await runner.run({
      id,
      text: text.value,
      pattern: pattern.value,
      replacement: replacement.value,
      options: { regex: regex.value, caseSensitive: caseSensitive.value, wholeWord: wholeWord.value, multiline: multiline.value },
    });
    if (id !== seq) return;
    busy.value = false;
    if (r.ok) {
      result.value = r;
      error.value = "";
    } else {
      result.value = null;
      error.value = regex.value || /regular expression|Invalid|Unterminated|Nothing to repeat/i.test(r.error) ? t("invalid", { message: r.error }) : t("error", { message: r.error });
    }
  } catch (e) {
    if (e instanceof FindSupersededError || id !== seq) return;
    busy.value = false;
    result.value = null;
    error.value = e instanceof FindTimeoutError ? t("timeout") : t("error", { message: e instanceof Error ? e.message : String(e) });
  }
}
watch(
  [text, pattern, replacement, regex, caseSensitive, wholeWord, multiline],
  () => {
    clearTimeout(timer);
    timer = setTimeout(run, text.value.length > 200000 ? 350 : 120);
  },
  { immediate: true },
);
onBeforeUnmount(() => {
  clearTimeout(timer);
  seq++;
  runner.dispose();
});

const pieces = computed(() => toPieces(text.value, result.value?.ranges ?? []));
const output = computed(() => (result.value ? result.value.replaced : text.value));
const status = computed(() => {
  if (error.value) return error.value;
  if (busy.value) return t("working");
  if (!pattern.value || !result.value) return "";
  if (result.value.count === 0) return t("noMatches");
  const n = result.value.count.toLocaleString();
  return t("matches", { n }) + (result.value.truncated ? t("truncated", { n: result.value.ranges.length.toLocaleString() }) : "");
});
function sample() {
  text.value = t("sampleText");
  pattern.value = t("samplePattern");
  replacement.value = t("sampleReplacement");
  regex.value = true;
}
</script>

<template>
  <div class="tool-page">
    <div class="fields">
      <label class="field">
        <span class="label">{{ t("find") }}</span>
        <input v-model="pattern" type="text" class="mono" spellcheck="false" autocomplete="off" :placeholder="t('findPlaceholder')" />
      </label>
      <label class="field">
        <span class="label">{{ t("replace") }}</span>
        <input v-model="replacement" type="text" class="mono" spellcheck="false" autocomplete="off" :placeholder="t('replacePlaceholder')" />
      </label>
    </div>
    <div class="opts-row">
      <label class="check"><input v-model="regex" type="checkbox" /> {{ t("regex") }}</label>
      <label class="check"><input v-model="caseSensitive" type="checkbox" /> {{ t("caseSensitive") }}</label>
      <label class="check"><input v-model="wholeWord" type="checkbox" /> {{ t("wholeWord") }}</label>
      <label class="check"><input v-model="multiline" type="checkbox" :disabled="!regex" /> {{ t("multiline") }}</label>
      <span class="spacer" />
      <span v-if="status" class="status" :class="error ? 'danger' : busy || !result?.count ? 'muted' : 'ok'" :title="status">{{ status }}</span>
    </div>
    <div class="grid2">
      <div class="pane">
        <div class="pane-head">
          {{ t("input") }}<span class="spacer" />
          <button class="icon-btn" @click="sample">{{ t("sample") }}</button>
          <button class="icon-btn" :disabled="!text" @click="text = ''">{{ t("clear") }}</button>
        </div>
        <textarea v-model="text" class="mono" spellcheck="false" autocomplete="off" :placeholder="t('inputPlaceholder')" />
      </div>
      <div class="col">
        <div class="pane">
          <div class="pane-head">{{ t("preview") }}</div>
          <pre class="out selectable mono"><template v-if="pattern"><template v-for="(p, i) in pieces" :key="i"><mark v-if="p.hit">{{ p.text }}</mark><template v-else>{{ p.text }}</template></template></template><template v-else>{{ text }}</template></pre>
        </div>
        <div class="pane">
          <div class="pane-head">
            {{ t("result") }}<span class="spacer" />
            <button class="icon-btn" :disabled="!result || output === text" @click="text = output">{{ t("swap") }}</button>
            <CopyButton :text="output" />
          </div>
          <pre class="out selectable mono">{{ output }}</pre>
        </div>
      </div>
    </div>
  </div>
</template>

<style scoped>
.fields {
  display: grid;
  grid-template-columns: 1fr 1fr;
  gap: 12px;
}
.fields .field {
  margin: 0;
}
.status {
  max-width: 60%;
  overflow: hidden;
  white-space: nowrap;
  text-overflow: ellipsis;
}
.grid2 {
  flex: 1;
  min-height: 0;
  display: grid;
  grid-template-columns: 1fr 1fr;
  gap: 12px;
}
.col {
  min-height: 0;
  min-width: 0;
  display: grid;
  grid-template-rows: 1fr 1fr;
  gap: 12px;
}
textarea,
.out {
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
  white-space: pre-wrap;
  word-break: break-word;
}
mark {
  background: color-mix(in srgb, var(--accent) 35%, transparent);
  color: inherit;
  border-radius: 2px;
}
</style>
