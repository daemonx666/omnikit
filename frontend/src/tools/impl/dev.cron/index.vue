<script setup lang="ts">
import { computed, ref, watch } from "vue";
import { useToolI18n } from "../../toolkit/i18n";
import messages from "./messages";
import CopyButton from "../../toolkit/CopyButton.vue";
import { takePendingInput } from "../../../stores/handoff";
import { CronError, parseCron, parseStartDate, nextRuns } from "./cron";
const { t, locale } = useToolI18n(messages);
const expression = ref(takePendingInput("dev.cron") ?? "0 9 * * MON-FRI");
const zone = ref(Intl.DateTimeFormat().resolvedOptions().timeZone || "UTC");
const after = ref(new Date().toISOString());
const fieldNames = ["minute", "hour", "day", "month", "weekday"] as const;
const fieldBounds = ["0–59", "0–23", "1–31", "1–12", "0–7"];
const draft = ref(["0", "9", "*", "*", "MON-FRI"]);
const result = computed(() => {
  if (!expression.value.trim()) return null;
  try {
    const schedule = parseCron(expression.value);
    return { schedule, runs: nextRuns(schedule, zone.value.trim(), parseStartDate(after.value)), error: "" };
  } catch (e) {
    const err = e as CronError;
    return {
      schedule: null,
      runs: [],
      error: `${err.field >= 0 ? t("errorField") + " " + (err.field + 1) + ": " : ""}${t(err instanceof CronError ? err.code : "syntax")}`,
    };
  }
});
watch(
  () => result.value?.schedule?.expression,
  (value) => {
    if (value) draft.value = value.split(/\s+/);
  },
  { immediate: true },
);
function sample(s: string) {
  expression.value = s;
  draft.value = s.split(" ");
}
function apply() {
  expression.value = draft.value.join(" ");
}
const display = (d: Date) =>
  new Intl.DateTimeFormat(locale.value, {
    timeZone: zone.value.trim(),
    dateStyle: "medium",
    timeStyle: "long",
    hourCycle: "h23",
  }).format(d);
</script>
<template>
  <div
    class="tool-page scroll cron"
    @keydown.meta.enter.prevent="after = new Date().toISOString()"
    @keydown.ctrl.enter.prevent="after = new Date().toISOString()"
  >
    <section class="pane composer">
      <label for="cron-expression">{{ t("expression") }} · {{ t("dialect") }}</label>
      <div class="expression-row">
        <input
          id="cron-expression"
          v-model="expression"
          class="expression mono"
          type="text"
          spellcheck="false"
          maxlength="1024"
          placeholder="*/15 9-18 * * MON-FRI"
        /><CopyButton :text="result?.schedule?.expression ?? ''" :label="t('copy')" />
      </div>
      <div class="samples">
        <button class="preset" @click="sample('0 9 * * MON-FRI')">{{ t("example") }}</button
        ><button class="preset" @click="sample('*/15 * * * *')">{{ t("hourly") }}</button
        ><button class="preset" @click="sample('0 0 1 * *')">0 0 1 * *</button>
      </div>
      <div class="settings">
        <label
          >{{ t("zone") }}<input v-model="zone" type="text" list="cron-zones" spellcheck="false" /><datalist id="cron-zones">
            <option>UTC</option>
            <option>Asia/Shanghai</option>
            <option>Asia/Tokyo</option>
            <option>America/New_York</option>
            <option>Europe/London</option>
          </datalist></label
        ><label class="start">{{ t("start") }}<input v-model="after" type="text" spellcheck="false" /></label
        ><button class="btn" @click="after = new Date().toISOString()">{{ t("refresh") }}</button>
      </div>
      <p v-if="result?.error" class="feedback danger" role="alert">{{ result.error }}</p>
      <p v-else-if="result" class="feedback ok" role="status">✓ {{ t("valid") }}</p>
    </section>
    <div class="workspace">
      <section class="pane builder">
        <div class="section-head">
          <h3>{{ t("builder") }}</h3>
          <button class="btn" @click="apply">{{ t("apply") }}</button>
        </div>
        <div class="fields">
          <label v-for="(name, i) in fieldNames" :key="name"
            >{{ t(name)
            }}<input
              v-model="draft[i]"
              type="text"
              class="mono"
              :aria-label="t(name)"
              :placeholder="fieldBounds[i]"
              maxlength="128"
              spellcheck="false"
              @keydown.enter="apply"
            /><small>{{ fieldBounds[i] }}</small></label
          >
        </div>
        <p>{{ t("hint") }}</p>
        <div v-if="result?.schedule" class="field-summary">
          <div v-for="(field, i) in result.schedule.fields" :key="i">
            <span>{{ t(fieldNames[i]!) }}</span
            ><code :title="field.values.join(', ')">{{ field.source }}</code>
          </div>
        </div>
        <p class="note">{{ t("semantics") }}</p>
      </section>
      <section class="pane upcoming">
        <div class="section-head">
          <h3>{{ t("preview") }}</h3>
          <span class="muted">{{ zone }}</span>
        </div>
        <div v-if="result?.runs.length" class="runs">
          <div v-for="(run, i) in result.runs" :key="run.getTime()" class="run">
            <span class="run-number">{{ String(i + 1).padStart(2, "0") }}</span>
            <div class="selectable">
              <b>{{ display(run) }}</b
              ><time class="mono" :datetime="run.toISOString()">{{ run.toISOString() }}</time>
            </div>
          </div>
        </div>
        <div v-else class="empty">
          <span class="empty-symbol">◷</span>
          <p>{{ result?.schedule ? t("none") : t("empty") }}</p>
        </div>
        <p class="note">{{ t("dst") }}</p>
      </section>
    </div>
  </div>
</template>
<style scoped>
.cron {
  padding-bottom: 4px;
}
.hero {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 16px;
}
.eyebrow {
  font-size: 10px;
  letter-spacing: 0.12em;
  font-weight: 700;
  color: var(--accent);
}
h2 {
  font-size: 22px;
  letter-spacing: -0.5px;
  margin: 3px 0;
}
h3 {
  font-size: 13px;
  margin: 0;
}
.hero p,
p {
  margin: 4px 0;
  color: var(--muted);
  font-size: 12px;
}
.local-badge {
  font-size: 11px;
  color: var(--ok);
  white-space: nowrap;
}
.composer {
  padding: 16px;
  gap: 10px;
  flex-shrink: 0;
}
.composer > label {
  font-size: 12px;
  font-weight: 600;
}
.expression-row {
  display: flex;
  gap: 8px;
}
.expression {
  flex: 1;
  min-width: 0;
  font: 22px var(--mono);
  padding: 12px !important;
  background: var(--soft) !important;
  border-color: var(--line);
}
.samples {
  display: flex;
  gap: 8px;
  flex-wrap: wrap;
}
.preset {
  border: 0;
  color: var(--accent);
  background: var(--accent-soft);
  border-radius: 5px;
  padding: 3px 8px;
  font-size: 11px;
}
.settings {
  display: flex;
  gap: 10px;
  align-items: end;
  flex-wrap: wrap;
}
.settings label {
  display: flex;
  flex-direction: column;
  gap: 4px;
  font-size: 11px;
  color: var(--muted);
}
.settings input {
  min-width: 150px;
}
.settings .start {
  flex: 1;
}
.feedback {
  margin: 0;
  font-size: 12px;
}
.workspace {
  display: grid;
  grid-template-columns: minmax(280px, 0.9fr) minmax(320px, 1.1fr);
  gap: 12px;
  min-height: 380px;
}
.section-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
  padding: 12px 14px;
  border-bottom: 1px solid var(--line);
  font-size: 11px;
}
.fields {
  display: grid;
  grid-template-columns: repeat(5, minmax(0, 1fr));
  gap: 7px;
  padding: 14px 14px 0;
}
.fields label {
  display: flex;
  flex-direction: column;
  gap: 5px;
  font-size: 11px;
}
.fields input {
  width: 100%;
  padding: 7px 5px;
  text-align: center;
}
.fields small {
  color: var(--muted);
  font-size: 10px;
  text-align: center;
}
.builder > p {
  padding: 10px 14px;
}
.field-summary {
  margin: 0 14px;
  border-top: 1px solid var(--line);
}
.field-summary > div {
  display: flex;
  justify-content: space-between;
  padding: 7px 0;
  gap: 12px;
  border-bottom: 1px solid var(--line);
  font-size: 12px;
}
.field-summary span {
  color: var(--muted);
}
.field-summary code {
  color: var(--accent);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  max-width: 70%;
}
.note {
  font-size: 11px !important;
  color: var(--muted);
  padding: 12px 14px !important;
  margin-top: auto !important;
  line-height: 1.65;
}
.runs {
  padding: 0 14px;
}
.run {
  display: flex;
  align-items: center;
  gap: 14px;
  padding: 10px 0;
  border-bottom: 1px solid var(--line);
}
.run-number {
  font: 11px var(--mono);
  color: var(--accent);
  background: var(--accent-soft);
  padding: 5px;
  border-radius: 5px;
}
.run b {
  font-size: 12px;
  font-weight: 500;
}
.run time {
  display: block;
  font: 10px/1.8 var(--mono);
  color: var(--muted);
}
.empty {
  display: flex;
  flex: 1;
  min-height: 210px;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  padding: 20px;
  text-align: center;
}
.empty-symbol {
  font-size: 40px;
  color: var(--accent);
}
.mono {
  font-family: var(--mono);
}
@media (max-width: 850px) {
  .workspace {
    grid-template-columns: 1fr;
  }
  .hero h2 {
    font-size: 19px;
  }
  .expression {
    font-size: 17px;
  }
  .local-badge {
    display: none;
  }
}
@media (prefers-reduced-motion: reduce) {
  * {
    scroll-behavior: auto;
  }
}
</style>
