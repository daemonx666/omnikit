<script setup lang="ts">
import { computed, onBeforeUnmount, ref, watch } from "vue";
import { useToolI18n } from "../../toolkit/i18n";
import { readText } from "../../toolkit/clipboard";
import { takePendingInput } from "../../../stores/handoff";
import messages from "./messages";
import { countText, type TextStats } from "./counter";

const ID = "text.counter";
const { t, locale } = useToolI18n(messages);

const input = ref(takePendingInput(ID) ?? "");
const stats = ref<TextStats>(countText(input.value));
const pending = ref(false);
let timer: ReturnType<typeof setTimeout> | undefined;

// Small text updates instantly; large text is debounced so typing stays responsive.
watch(input, (v) => {
  clearTimeout(timer);
  if (v.length < 20000) {
    pending.value = false;
    stats.value = countText(v);
    return;
  }
  pending.value = true;
  timer = setTimeout(() => {
    stats.value = countText(input.value);
    pending.value = false;
  }, v.length > 300000 ? 450 : 200);
});
onBeforeUnmount(() => clearTimeout(timer));

const fmt = (n: number) => n.toLocaleString(locale.value);
const reading = computed(() => {
  const s = stats.value.readingSeconds;
  if (s <= 0) return stats.value.chars ? t("readingLess") : "0";
  if (s < 60) return t("readingSec", { s });
  const m = Math.floor(s / 60);
  const r = s % 60;
  return r ? t("readingMin", { m, s: r }) : t("readingMinOnly", { m });
});
const items = computed(() => {
  const s = stats.value;
  return [
    { k: "chars", v: fmt(s.chars) },
    { k: "charsNoSpace", v: fmt(s.charsNoSpace) },
    { k: "chinese", v: fmt(s.chinese) },
    { k: "words", v: fmt(s.words) },
    { k: "numbers", v: fmt(s.numbers) },
    { k: "punctuation", v: fmt(s.punctuation) },
    { k: "lines", v: fmt(s.lines) },
    { k: "nonEmptyLines", v: fmt(s.nonEmptyLines) },
    { k: "paragraphs", v: fmt(s.paragraphs) },
    { k: "bytes", v: fmt(s.bytes) },
    { k: "reading", v: reading.value },
  ] as const;
});
async function paste() {
  input.value = await readText();
}
</script>

<template>
  <div class="tool-page">
    <div class="stats" :class="{ stale: pending }">
      <div v-for="it in items" :key="it.k" class="stat">
        <small>{{ t(it.k) }}</small>
        <b>{{ it.v }}</b>
      </div>
    </div>
    <div class="pane grow">
      <div class="pane-head">
        {{ t("input") }}<span v-if="pending" class="muted">· {{ t("calculating") }}</span><span class="spacer" />
        <button class="icon-btn" @click="paste">{{ t("paste") }}</button>
        <button class="icon-btn" @click="input = t('sampleText')">{{ t("sample") }}</button>
        <button class="icon-btn" :disabled="!input" @click="input = ''">{{ t("clear") }}</button>
      </div>
      <textarea v-model="input" spellcheck="false" autocomplete="off" :placeholder="t('placeholder')" autofocus />
    </div>
    <p class="hint">{{ t("note") }}</p>
  </div>
</template>

<style scoped>
.grow {
  flex: 1;
}
.stale {
  opacity: 0.6;
}
textarea {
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
  white-space: pre-wrap;
  word-break: break-word;
}
</style>
