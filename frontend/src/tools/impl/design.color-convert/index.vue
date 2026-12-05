<script setup lang="ts">
import { computed, ref } from "vue";
import CopyButton from "../../toolkit/CopyButton.vue";
import { useToolI18n } from "../../toolkit/i18n";
import { takePendingInput } from "../../../stores/handoff";
import messages from "./messages";
import { SAMPLE_COLOR, formatAll, parseColor, shades, toHex, type Rgba } from "./color";

const ID = "design.color-convert";
const { t } = useToolI18n(messages);

const initialText = takePendingInput(ID) ?? "#2f6bff";
const text = ref(initialText);
const color = ref<Rgba>(parseColor(initialText) ?? { r: 0.18, g: 0.42, b: 1, a: 1 });
const invalid = ref(!parseColor(initialText));

function onText() {
  const c = parseColor(text.value);
  invalid.value = !c && text.value.trim() !== "";
  if (c) color.value = c;
}
function load(c: Rgba) {
  color.value = c;
  text.value = toHex(c);
  invalid.value = false;
}
function onPick(e: Event) {
  const c = parseColor((e.target as HTMLInputElement).value);
  if (c) load({ ...c, a: color.value.a });
}
function onAlpha(e: Event) {
  const a = Math.min(1, Math.max(0, Number((e.target as HTMLInputElement).value) / 100));
  load({ ...color.value, a: Number.isFinite(a) ? a : 1 });
}
function useSample() {
  text.value = SAMPLE_COLOR;
  onText();
}

const formats = computed(() => formatAll(color.value));
const steps = computed(() => shades(color.value));
const pickValue = computed(() => toHex(color.value, false));
const alphaPct = computed(() => Math.round(color.value.a * 100));
const css = (c: Rgba) => `rgb(${Math.round(c.r * 255)} ${Math.round(c.g * 255)} ${Math.round(c.b * 255)} / ${c.a})`;
</script>

<template>
  <div class="calc">
    <div class="pane">
      <div class="field">
        <label>{{ t("input") }}</label>
        <input v-model="text" type="text" class="mono" spellcheck="false" :placeholder="t('placeholder')" @input="onText" />
        <span v-if="invalid" class="danger">{{ t("invalid") }}</span>
        <span v-else class="hint">{{ t("supported") }}</span>
      </div>
      <div class="field">
        <label>{{ t("pick") }}</label>
        <input class="native" type="color" :value="pickValue" @input="onPick" />
      </div>
      <div class="field">
        <label>{{ t("alpha") }}: {{ alphaPct }}%</label>
        <input type="range" min="0" max="100" :value="alphaPct" @input="onAlpha" />
      </div>
      <button class="btn" @click="useSample">{{ t("sample") }}</button>
    </div>
    <div class="pane">
      <div class="swatch checker"><div class="fill" :style="{ background: css(color) }"></div></div>
      <div class="section-title">{{ t("formats") }}</div>
      <div class="rows">
        <div v-for="f in formats" :key="f.key" class="row">
          <span class="muted key">{{ t(f.key) }}</span>
          <code class="mono val selectable">{{ f.value }}</code>
          <CopyButton :text="f.value" />
        </div>
      </div>
      <p class="hint note">{{ t("cmykNote") }}</p>
      <div class="section-title">{{ t("shades") }}</div>
      <div class="shades">
        <button
          v-for="(s, i) in steps"
          :key="i"
          class="shade checker"
          :title="toHex(s)"
          @click="load(s)"
        >
          <span class="fill" :style="{ background: css(s) }"></span>
        </button>
      </div>
    </div>
  </div>
</template>

<style scoped>
.native {
  width: 100%;
  height: 34px;
  padding: 2px;
  border: 1px solid var(--line);
  border-radius: 6px;
  background: var(--panel);
}
.swatch {
  height: 64px;
  border-radius: 8px;
  border: 1px solid var(--line);
  overflow: hidden;
}
.fill {
  display: block;
  width: 100%;
  height: 100%;
}
.checker {
  background-image: conic-gradient(var(--soft) 25%, var(--line) 0 50%, var(--soft) 0 75%, var(--line) 0);
  background-size: 12px 12px;
}
.rows {
  display: flex;
  flex-direction: column;
  gap: 4px;
}
.row {
  display: grid;
  grid-template-columns: 56px minmax(0, 1fr) auto;
  align-items: center;
  gap: 8px;
}
.val {
  background: var(--soft);
  border-radius: 6px;
  padding: 3px 8px;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.note {
  margin-top: 6px;
}
.shades {
  display: grid;
  grid-template-columns: repeat(11, minmax(0, 1fr));
  gap: 4px;
}
.shade {
  height: 36px;
  padding: 0;
  border: 1px solid var(--line);
  border-radius: 6px;
  overflow: hidden;
}
.shade:hover {
  border-color: var(--accent);
}
</style>
