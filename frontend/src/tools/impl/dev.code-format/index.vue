<script setup lang="ts">
import { computed, ref, watch } from "vue";
import TextPanes from "../../toolkit/TextPanes.vue";
import { useToolI18n } from "../../toolkit/i18n";
import { usePersisted } from "../../toolkit/persisted";
import { takePendingInput } from "../../../stores/handoff";
import messages from "./messages";
import { formatCode, LANGS, SAMPLES, type CodeResult, type Lang } from "./code";

const ID = "dev.code-format";
const { t } = useToolI18n(messages);

const input = ref(takePendingInput(ID) ?? "");
const lang = usePersisted<Lang>(ID, "lang", "js");
const printWidth = usePersisted(ID, "printWidth", 80);
const tabWidth = usePersisted<number>(ID, "tabWidth", 2);
const semi = usePersisted(ID, "semi", true);
const singleQuote = usePersisted(ID, "singleQuote", false);

const result = ref<CodeResult | null>(null);
const busy = ref(false);
let seq = 0;
let timer: ReturnType<typeof setTimeout> | undefined;
watch(
  [input, lang, printWidth, tabWidth, semi, singleQuote],
  () => {
    clearTimeout(timer);
    const my = ++seq;
    if (!input.value.trim()) {
      result.value = null;
      busy.value = false;
      return;
    }
    busy.value = true;
    timer = setTimeout(async () => {
      const width = Math.min(500, Math.max(20, Math.round(Number(printWidth.value)) || 80));
      const r = await formatCode(input.value, lang.value, {
        printWidth: width,
        tabWidth: tabWidth.value,
        semi: semi.value,
        singleQuote: singleQuote.value,
      });
      if (my === seq) {
        result.value = r;
        busy.value = false;
      }
    }, 200);
  },
  { immediate: true },
);

const output = computed(() => (result.value?.ok ? result.value.output : ""));
const status = computed(() => {
  const r = result.value;
  if (busy.value && !r) return t("loading");
  if (!r) return "";
  if (r.ok) return t("done");
  const e = r.error;
  return e.line ? t("errorAt", { line: e.line, column: e.column ?? 1, message: e.message }) : t("error", { message: e.message });
});
const frame = computed(() => (result.value && !result.value.ok ? result.value.error.frame : undefined));
const TABS = [2, 4, 8];
</script>

<template>
  <TextPanes
    v-model="input"
    :output="output"
    :status="status"
    :error="result ? !result.ok : false"
    :sample="SAMPLES[lang]"
    :placeholder="t('empty')"
  >
    <template #options>
      <span class="muted">{{ t("language") }}</span>
      <select v-model="lang">
        <option v-for="l in LANGS" :key="l.id" :value="l.id">{{ l.name }}</option>
      </select>
      <span class="muted">{{ t("printWidth") }}</span>
      <input v-model.number="printWidth" type="number" min="20" max="500" step="10" style="width: 64px" />
      <span class="muted">{{ t("tabWidth") }}</span>
      <div class="seg">
        <button v-for="n in TABS" :key="n" :class="{ on: tabWidth === n }" @click="tabWidth = n">{{ n }}</button>
      </div>
      <label v-if="lang !== 'json' && lang !== 'css' && lang !== 'scss' && lang !== 'less' && lang !== 'yaml' && lang !== 'graphql' && lang !== 'markdown'" class="check"
        ><input v-model="semi" type="checkbox" /> {{ t("semi") }}</label
      >
      <label class="check"><input v-model="singleQuote" type="checkbox" /> {{ t("singleQuote") }}</label>
    </template>
    <template v-if="frame" #output>
      <pre class="frame mono selectable">{{ frame }}</pre>
    </template>
    <template #footer>
      <p class="hint">{{ t("note") }}</p>
    </template>
  </TextPanes>
</template>

<style scoped>
.frame {
  flex: 1;
  min-height: 0;
  margin: 0;
  padding: 10px 12px;
  overflow: auto;
  color: var(--danger);
  white-space: pre;
  font: 12.5px/1.55 var(--mono);
}
</style>
