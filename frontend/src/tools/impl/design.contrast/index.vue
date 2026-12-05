<script setup lang="ts">
import { computed, ref } from "vue";
import { useToolI18n } from "../../toolkit/i18n";
import { usePersisted } from "../../toolkit/persisted";
import { takePendingInput } from "../../../stores/handoff";
import messages from "./messages";
import { LEVELS, checks, contrastRatio, formatRatio, over, parseRgb, suggestForeground, toHex, type LevelKey, type Rgb } from "./contrast";

const ID = "design.contrast";
const { t } = useToolI18n(messages);

const pending = takePendingInput(ID);
const fgText = ref(pending && parseRgb(pending) ? pending : "#767676");
const bgText = usePersisted(ID, "bg", "#ffffff");
const WHITE: Rgb = { r: 1, g: 1, b: 1, a: 1 };

const fg = computed(() => parseRgb(fgText.value));
const bg = computed(() => parseRgb(bgText.value));
const valid = computed(() => !!fg.value && !!bg.value);

const effBg = computed(() => (bg.value ? over(bg.value, WHITE) : WHITE));
const effFg = computed(() => (fg.value ? over(fg.value, effBg.value) : null));
const ratio = computed(() => (effFg.value ? contrastRatio(effFg.value, effBg.value) : 0));
const ok = computed(() => checks(ratio.value));
const rows: LevelKey[] = ["aaNormal", "aaLarge", "aaaNormal", "aaaLarge", "nonText"];

const sugAA = computed(() => (fg.value && bg.value && !ok.value.aaNormal ? suggestForeground(fg.value, bg.value, LEVELS.aaNormal) : null));
const sugAAA = computed(() => (fg.value && bg.value && !ok.value.aaaNormal ? suggestForeground(fg.value, bg.value, LEVELS.aaaNormal) : null));

function swap() {
  const f = fgText.value;
  fgText.value = bgText.value;
  bgText.value = f;
}
function pick(which: "fg" | "bg", e: Event) {
  const v = (e.target as HTMLInputElement).value;
  if (which === "fg") fgText.value = v;
  else bgText.value = v;
}
const hexOf = (c: Rgb | null) => (c ? toHex({ ...c, a: 1 }) : "#000000");
const css = (c: Rgb | null) => (c ? `rgb(${Math.round(c.r * 255)} ${Math.round(c.g * 255)} ${Math.round(c.b * 255)} / ${c.a})` : "transparent");
</script>

<template>
  <div class="calc">
    <div class="pane">
      <div class="field">
        <label>{{ t("foreground") }}</label>
        <div class="line">
          <input class="native" type="color" :value="hexOf(fg)" @input="pick('fg', $event)" />
          <input v-model="fgText" type="text" class="mono" spellcheck="false" />
        </div>
        <span v-if="!fg" class="danger">{{ t("invalid") }}</span>
      </div>
      <button class="btn swap" @click="swap">⇅ {{ t("swap") }}</button>
      <div class="field">
        <label>{{ t("background") }}</label>
        <div class="line">
          <input class="native" type="color" :value="hexOf(bg)" @input="pick('bg', $event)" />
          <input v-model="bgText" type="text" class="mono" spellcheck="false" />
        </div>
        <span v-if="!bg" class="danger">{{ t("invalid") }}</span>
      </div>
      <p class="hint">{{ t("alphaNote") }}</p>
      <p class="hint">{{ t("largeNote") }}</p>
    </div>
    <div class="pane right">
      <template v-if="valid">
        <div class="top">
          <div class="stat big">
            <small>{{ t("ratio") }}</small>
            <b>{{ t("ratioUnit", { ratio: formatRatio(ratio) }) }}</b>
          </div>
          <table class="data">
            <thead>
              <tr>
                <th>{{ t("level") }}</th>
                <th>{{ t("result") }}</th>
              </tr>
            </thead>
            <tbody>
              <tr v-for="k in rows" :key="k">
                <td>{{ t(k) }}</td>
                <td :class="ok[k] ? 'ok' : 'danger'">{{ ok[k] ? "✓ " + t("pass") : "✕ " + t("fail") }}</td>
              </tr>
            </tbody>
          </table>
        </div>
        <div class="section-title">{{ t("preview") }}</div>
        <div class="preview" :style="{ background: css(effBg), color: css(effFg) }">
          <div style="font-size: 16px">{{ t("sampleNormal") }}</div>
          <div style="font-size: 24px">{{ t("sampleLarge") }}</div>
          <div style="font-size: 19px; font-weight: 700">{{ t("sampleBold") }}</div>
        </div>
        <div class="section-title">{{ t("suggest") }}</div>
        <div class="sugs">
          <div v-for="s in [{ lbl: 'suggestAA', col: sugAA, pass: ok.aaNormal }, { lbl: 'suggestAAA', col: sugAAA, pass: ok.aaaNormal }]" :key="s.lbl" class="sug">
            <span class="grow">{{ t(s.lbl as "suggestAA") }}</span>
            <template v-if="s.pass"><span class="ok">✓ {{ t("passing") }}</span></template>
            <template v-else-if="s.col">
              <span class="chip" :style="{ background: css(s.col), borderColor: 'var(--line)' }"></span>
              <code class="mono selectable">{{ toHex(s.col) }}</code>
              <span class="muted">{{ formatRatio(contrastRatio(s.col, effBg)) }}</span>
              <button class="btn" @click="fgText = toHex(s.col)">{{ t("apply") }}</button>
            </template>
            <span v-else class="muted">{{ t("noSuggest") }}</span>
          </div>
        </div>
      </template>
    </div>
  </div>
</template>

<style scoped>
.line {
  display: flex;
  gap: 6px;
}
.line input[type="text"] {
  flex: 1;
  min-width: 0;
}
.native {
  width: 40px;
  height: 30px;
  padding: 2px;
  border: 1px solid var(--line);
  border-radius: 6px;
  background: var(--panel);
}
.swap {
  margin-bottom: 12px;
}
.top {
  display: grid;
  grid-template-columns: 200px minmax(0, 1fr);
  gap: 12px;
  align-items: start;
}
.big b {
  font-size: 26px;
}
.preview {
  border: 1px solid var(--line);
  border-radius: 8px;
  padding: 12px 16px;
  display: flex;
  flex-direction: column;
  gap: 4px;
}
.sugs {
  display: flex;
  flex-direction: column;
  gap: 6px;
}
.sug {
  display: flex;
  align-items: center;
  gap: 8px;
}
.grow {
  flex: 1;
  min-width: 0;
}
.chip {
  width: 22px;
  height: 22px;
  border-radius: 5px;
  border: 1px solid;
}
</style>
