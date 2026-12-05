<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from "vue";
import { useToolI18n } from "../../toolkit/i18n";
import { takePendingInput } from "../../../stores/handoff";
import messages from "./messages";
import { charClasses, durationParts, loadChecker, type StrengthResult } from "./strength";

const ID = "security.password-strength";
const { t, locale } = useToolI18n(messages);

type Key = Parameters<typeof t>[0];
const pw = ref(takePendingInput(ID) ?? "");
const visible = ref(false);
const result = ref<StrengthResult | null>(null);
const state = ref<"loading" | "ready" | "failed">("loading");
let check: ((p: string) => StrengthResult) | null = null;

function run() {
  result.value = check && pw.value ? check(pw.value) : null;
}
onMounted(async () => {
  try {
    check = await loadChecker();
    state.value = "ready";
    run();
  } catch {
    state.value = "failed";
  }
});
watch(pw, run);
onBeforeUnmount(() => {
  pw.value = "";
  result.value = null;
});

const cls = computed(() => charClasses(pw.value));
const classNames = computed(() => {
  const c = cls.value;
  const out: string[] = [];
  if (c.lower) out.push(t("lowerCls"));
  if (c.upper) out.push(t("upperCls"));
  if (c.digit) out.push(t("digitCls"));
  if (c.symbol) out.push(t("symbolCls"));
  if (c.other) out.push(t("otherCls"));
  return out.length ? out.join(" · ") : t("none");
});
const fmtTime = (s: number) => {
  const d = durationParts(s);
  return t(`time_${d.unit}` as Key, { n: d.n.toLocaleString(locale.value) });
};
const times = computed(() => {
  const r = result.value;
  if (!r) return [];
  return [
    { label: t("onlineThrottled"), s: r.crackSeconds.onlineThrottled },
    { label: t("onlineFast"), s: r.crackSeconds.onlineFast },
    { label: t("offlineSlow"), s: r.crackSeconds.offlineSlow },
    { label: t("offlineFast"), s: r.crackSeconds.offlineFast },
  ];
});
const msg = (k: string) => (k in messages.en ? t(k as Key) : k);
const scoreColor = (s: number) => (s <= 1 ? "var(--danger)" : s === 2 ? "#e0a100" : "var(--ok)");
</script>

<template>
  <div class="calc">
    <div class="pane">
      <div class="field">
        <label>{{ t("password") }}</label>
        <div class="line">
          <input
            v-model="pw"
            :type="visible ? 'text' : 'password'"
            class="mono"
            autocomplete="off"
            spellcheck="false"
            :placeholder="t('placeholder')"
          />
          <button class="btn" @click="visible = !visible">{{ visible ? t("hide") : t("show") }}</button>
        </div>
      </div>
      <button class="btn" :disabled="!pw" @click="pw = ''">{{ t("clear") }}</button>
      <p class="hint priv">🔒 {{ t("privacy") }}</p>
    </div>
    <div class="pane">
      <p v-if="state === 'loading'" class="muted">{{ t("loading") }}</p>
      <p v-else-if="state === 'failed'" class="danger">{{ t("loadFailed") }}</p>
      <p v-else-if="!result" class="muted">{{ t("empty") }}</p>
      <template v-else>
        <div class="meter-row">
          <div class="meter">
            <span v-for="i in 5" :key="i" :style="{ background: i - 1 <= result.score ? scoreColor(result.score) : 'var(--soft)' }"></span>
          </div>
          <b :style="{ color: scoreColor(result.score) }">{{ t(`score${result.score}` as Key) }}</b>
        </div>
        <div class="stats">
          <div class="stat">
            <small>{{ t("length") }}</small>
            <b>{{ cls.length }}</b>
          </div>
          <div class="stat">
            <small>{{ t("entropy") }}</small>
            <b>{{ t("bits", { n: Math.round(result.entropyBits) }) }}</b>
          </div>
          <div class="stat wide">
            <small>{{ t("classes") }}</small>
            <b class="cls">{{ classNames }}</b>
          </div>
        </div>
        <p class="hint">{{ t("entropyNote") }}</p>
        <div class="section-title">{{ t("crackTimes") }}</div>
        <table class="data">
          <tbody>
            <tr v-for="r in times" :key="r.label">
              <td>{{ r.label }}</td>
              <td class="num">{{ fmtTime(r.s) }}</td>
            </tr>
          </tbody>
        </table>
        <div class="section-title">{{ t("feedback") }}</div>
        <ul v-if="result.warning || result.suggestions.length" class="fb">
          <li v-if="result.warning" class="danger">{{ msg(result.warning) }}</li>
          <li v-for="s in result.suggestions" :key="s">{{ msg(s) }}</li>
        </ul>
        <p v-else class="ok">{{ t("noFeedback") }}</p>
      </template>
    </div>
  </div>
</template>

<style scoped>
.line {
  display: flex;
  gap: 6px;
}
.line input {
  flex: 1;
  min-width: 0;
}
.priv {
  margin-top: 14px;
}
.meter-row {
  display: flex;
  align-items: center;
  gap: 12px;
  margin-bottom: 12px;
}
.meter {
  display: flex;
  gap: 4px;
  flex: 1;
  max-width: 320px;
}
.meter span {
  flex: 1;
  height: 10px;
  border-radius: 5px;
}
.meter-row b {
  font-size: 18px;
}
.stat.wide {
  grid-column: span 2;
}
.cls {
  font-size: 14px;
}
.fb {
  margin: 0;
  padding-left: 18px;
  display: flex;
  flex-direction: column;
  gap: 4px;
}
</style>
