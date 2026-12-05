<script setup lang="ts">
import { computed, ref, watch } from "vue";
import CopyButton from "../../toolkit/CopyButton.vue";
import { copyText } from "../../toolkit/clipboard";
import { useToolI18n } from "../../toolkit/i18n";
import { usePersisted } from "../../toolkit/persisted";
import messages from "./messages";
import { DEFAULT_OPTIONS, MAX_COUNT, MAX_LENGTH, MIN_LENGTH, buildSets, generate, strengthOf, type GenResult } from "./password";

const ID = "security.password-gen";
const { t } = useToolI18n(messages);

// Only options are persisted; generated passwords live in memory only.
const length = usePersisted(ID, "length", DEFAULT_OPTIONS.length);
const upper = usePersisted(ID, "upper", true);
const lower = usePersisted(ID, "lower", true);
const digits = usePersisted(ID, "digits", true);
const symbols = usePersisted(ID, "symbols", true);
const customSymbols = usePersisted(ID, "customSymbols", DEFAULT_OPTIONS.customSymbols);
const excludeAmbiguous = usePersisted(ID, "excludeAmbiguous", false);
const count = usePersisted(ID, "count", 5);

const result = ref<GenResult>({ ok: false, error: "noSets" });
const copiedAll = ref(false);

function run() {
  result.value = generate(
    {
      length: Number(length.value),
      upper: upper.value,
      lower: lower.value,
      digits: digits.value,
      symbols: symbols.value,
      customSymbols: customSymbols.value,
      excludeAmbiguous: excludeAmbiguous.value,
    },
    Number(count.value),
  );
}
watch([length, upper, lower, digits, symbols, customSymbols, excludeAmbiguous, count], run, { immediate: true });

const passwords = computed(() => (result.value.ok ? result.value.passwords : []));
const strength = computed(() => (result.value.ok ? strengthOf(result.value.entropyBits) : null));
const poolChars = computed(() => buildSets({ ...DEFAULT_OPTIONS, upper: upper.value, lower: lower.value, digits: digits.value, symbols: symbols.value, customSymbols: customSymbols.value, excludeAmbiguous: excludeAmbiguous.value }).flat().length);

async function copyAll() {
  await copyText(passwords.value.join("\n"));
  copiedAll.value = true;
  setTimeout(() => (copiedAll.value = false), 1200);
}
</script>

<template>
  <div class="calc">
    <div class="pane">
      <div class="field">
        <label>{{ t("length") }}: {{ length }}</label>
        <div class="line">
          <input v-model.number="length" type="range" :min="MIN_LENGTH" :max="MAX_LENGTH" />
          <input v-model.number="length" type="number" :min="MIN_LENGTH" :max="MAX_LENGTH" class="num" />
        </div>
      </div>
      <div class="field">
        <span class="label">{{ t("sets") }}</span>
        <label class="check"><input v-model="upper" type="checkbox" /> {{ t("upper") }}</label>
        <label class="check"><input v-model="lower" type="checkbox" /> {{ t("lower") }}</label>
        <label class="check"><input v-model="digits" type="checkbox" /> {{ t("digits") }}</label>
        <label class="check"><input v-model="symbols" type="checkbox" /> {{ t("symbols") }}</label>
      </div>
      <div v-if="symbols" class="field">
        <label>{{ t("customSymbols") }}</label>
        <input v-model="customSymbols" type="text" class="mono" spellcheck="false" />
      </div>
      <label class="check opt"><input v-model="excludeAmbiguous" type="checkbox" /> {{ t("ambiguous") }}</label>
      <div class="field">
        <label>{{ t("count") }}</label>
        <input v-model.number="count" type="number" min="1" :max="MAX_COUNT" />
      </div>
      <button class="btn primary" @click="run">{{ t("generate") }}</button>
      <p class="hint note">{{ t("note") }}</p>
    </div>
    <div class="pane">
      <div v-if="result.ok" class="stats top">
        <div class="stat">
          <small>{{ t("entropy") }}</small>
          <b>{{ t("bits", { n: Math.round(result.entropyBits) }) }}</b>
        </div>
        <div class="stat">
          <small>{{ t("strength") }}</small>
          <b :class="strength === 'veryWeak' || strength === 'weak' ? 'danger' : strength === 'fair' ? '' : 'ok'">{{ t(strength!) }}</b>
        </div>
        <div class="stat">
          <small>{{ t("pool") }}</small>
          <b>{{ t("poolSize", { n: poolChars }) }}</b>
        </div>
      </div>
      <p v-else class="danger">{{ t(result.error) }}</p>
      <div v-if="result.ok" class="bar">
        <span class="hint">{{ t("entropyNote") }}</span>
        <span class="spacer"></span>
        <button class="btn" @click="copyAll">{{ copiedAll ? t("copyAll") + " ✓" : t("copyAll") }}</button>
      </div>
      <div class="list">
        <div v-for="(p, i) in passwords" :key="i + p" class="row">
          <code class="pw mono selectable">{{ p }}</code>
          <CopyButton :text="p" />
        </div>
      </div>
    </div>
  </div>
</template>

<style scoped>
.line {
  display: flex;
  gap: 8px;
  align-items: center;
}
.line input[type="range"] {
  flex: 1;
  min-width: 0;
}
.num {
  width: 64px;
}
.field .check {
  margin-bottom: 2px;
}
.opt {
  margin-bottom: 12px;
}
.note {
  margin-top: 12px;
}
.top {
  margin-bottom: 8px;
}
.bar {
  display: flex;
  align-items: center;
  gap: 8px;
  margin-bottom: 8px;
}
.list {
  flex: 1;
  min-height: 0;
  overflow: auto;
  display: flex;
  flex-direction: column;
  gap: 4px;
}
.row {
  display: flex;
  align-items: center;
  gap: 8px;
}
.pw {
  flex: 1;
  min-width: 0;
  background: var(--soft);
  border-radius: 6px;
  padding: 4px 10px;
  overflow-wrap: anywhere;
  font-size: 14px;
}
</style>
