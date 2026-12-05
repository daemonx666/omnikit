<script setup lang="ts">
import { computed, onMounted, ref, shallowRef } from "vue";
import CopyButton from "../../toolkit/CopyButton.vue";
import { useToolI18n } from "../../toolkit/i18n";
import { usePersisted } from "../../toolkit/persisted";
import messages from "./messages";

type Lib = typeof import("./workday");

const ID = "office.workday";
const { t, locale } = useToolI18n(messages);
const zh = computed(() => locale.value.startsWith("zh"));

const lib = shallowRef<Lib | null>(null);
const loadError = ref(false);
onMounted(async () => {
  try {
    lib.value = await import("./workday");
  } catch {
    loadError.value = true;
  }
});

const iso = (d: Date) => `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, "0")}-${String(d.getDate()).padStart(2, "0")}`;
const todayIso = () => iso(new Date());
const plus = (days: number) => {
  const d = new Date();
  d.setDate(d.getDate() + days);
  return iso(d);
};

const mode = usePersisted<"count" | "add">(ID, "mode", "count");
const includeStart = usePersisted(ID, "includeStart", true);
const includeEnd = usePersisted(ID, "includeEnd", true);
const start = ref(todayIso());
const end = ref(plus(30));
const base = ref(todayIso());
const offset = ref(10);

const cov = computed(() => lib.value?.coverage() ?? null);
const covText = computed(() => (cov.value ? { from: cov.value.from, to: cov.value.to } : { from: "", to: "" }));

const range = computed(() => (lib.value ? lib.value.countWorkdays(start.value, end.value, { includeStart: includeStart.value, includeEnd: includeEnd.value }) : null));
const added = computed(() => (lib.value ? lib.value.addWorkdays(base.value, Number(offset.value)) : null));

const outside = computed(() => {
  const l = lib.value;
  const c = cov.value;
  if (!l || !c) return false;
  const dates = mode.value === "count" ? [start.value, end.value] : [base.value, added.value?.ok ? added.value.date : base.value];
  return dates.some((d) => /^\d{4}-/.test(d) && l.outsideCoverage(d, c));
});

const weekdayName = (wd: number) => t("weekdayFmt", { d: t("weekdays").split(",")[wd] });
const nameOf = (s: { zh: string; en: string }) => (zh.value ? s.zh : s.en);
</script>

<template>
  <div class="calc">
    <div class="pane">
      <div class="field">
        <div class="seg">
          <button :class="{ on: mode === 'count' }" @click="mode = 'count'">{{ t("modeCount") }}</button>
          <button :class="{ on: mode === 'add' }" @click="mode = 'add'">{{ t("modeAdd") }}</button>
        </div>
      </div>
      <template v-if="mode === 'count'">
        <div class="field">
          <label for="wd-s">{{ t("start") }}</label>
          <div class="row">
            <input id="wd-s" v-model="start" type="date" />
            <button class="btn" @click="start = todayIso()">{{ t("today") }}</button>
          </div>
        </div>
        <div class="field">
          <label for="wd-e">{{ t("end") }}</label>
          <div class="row">
            <input id="wd-e" v-model="end" type="date" />
            <button class="btn" @click="end = todayIso()">{{ t("today") }}</button>
          </div>
        </div>
        <div class="field">
          <label class="check"><input v-model="includeStart" type="checkbox" /> {{ t("includeStart") }}</label>
          <label class="check"><input v-model="includeEnd" type="checkbox" /> {{ t("includeEnd") }}</label>
        </div>
      </template>
      <template v-else>
        <div class="field">
          <label for="wd-b">{{ t("baseDate") }}</label>
          <div class="row">
            <input id="wd-b" v-model="base" type="date" />
            <button class="btn" @click="base = todayIso()">{{ t("today") }}</button>
          </div>
        </div>
        <div class="field">
          <label for="wd-n">{{ t("offset") }}</label>
          <input id="wd-n" v-model.number="offset" type="number" step="1" />
        </div>
        <p class="hint">{{ t("addNote") }}</p>
      </template>
      <p v-if="cov" class="hint cov">{{ t("coverage", covText) }}</p>
    </div>

    <div class="pane">
      <p v-if="loadError" class="danger">{{ t("loadFailed") }}</p>
      <p v-else-if="!lib" class="muted">{{ t("loading") }}</p>
      <template v-else>
        <p v-if="outside" class="warn">⚠ {{ t("outside", covText) }}</p>

        <template v-if="mode === 'count'">
          <p v-if="range && !range.ok" class="danger">{{ t(range.error === "tooLong" ? "err_tooLong" : "err_invalid") }}</p>
          <template v-else-if="range && range.ok">
            <p v-if="range.stats.swapped" class="hint">{{ t("swapped") }}</p>
            <div class="stats">
              <div class="stat main">
                <small>{{ t("workdays") }}</small>
                <b>{{ range.stats.workdays.toLocaleString(locale) }}</b>
              </div>
              <div class="stat">
                <small>{{ t("days") }}</small>
                <b>{{ range.stats.days.toLocaleString(locale) }}</b>
              </div>
              <div class="stat">
                <small>{{ t("restDays") }}</small>
                <b>{{ range.stats.restDays.toLocaleString(locale) }}</b>
              </div>
              <div class="stat">
                <small>{{ t("weekdayHolidays") }}</small>
                <b>{{ range.stats.weekdayHolidays }}</b>
              </div>
              <div class="stat">
                <small>{{ t("makeupDays") }}</small>
                <b>{{ range.stats.makeupDays }}</b>
              </div>
            </div>
            <div class="section-title">{{ t("specials") }}</div>
            <p v-if="!range.stats.specials.length" class="muted">{{ t("noSpecials") }}</p>
            <table v-else class="data">
              <thead>
                <tr>
                  <th>{{ t("colDate") }}</th>
                  <th>{{ t("colWeekday") }}</th>
                  <th>{{ t("colName") }}</th>
                  <th>{{ t("colType") }}</th>
                </tr>
              </thead>
              <tbody>
                <tr v-for="s in range.stats.specials" :key="s.date">
                  <td class="mono">{{ s.date }}</td>
                  <td>{{ weekdayName(s.weekday) }}</td>
                  <td>{{ nameOf(s) }}</td>
                  <td :class="s.work ? 'danger' : 'ok'">{{ s.work ? t("typeMakeup") : t("typeHoliday") }}</td>
                </tr>
              </tbody>
            </table>
          </template>
        </template>

        <template v-else>
          <p v-if="added && !added.ok" class="danger">{{ t(added.error === "tooLong" ? "err_tooLong" : "err_invalid") }}</p>
          <template v-else-if="added && added.ok">
            <div class="stats one">
              <div class="stat main">
                <small>{{ t("result") }}</small>
                <b class="mono">{{ added.date }} · {{ weekdayName(added.weekday) }}</b>
                <CopyButton :text="added.date" />
              </div>
            </div>
            <div class="section-title">{{ t("skipped") }}</div>
            <p v-if="!added.skipped.length" class="muted">{{ t("noSkipped") }}</p>
            <table v-else class="data">
              <thead>
                <tr>
                  <th>{{ t("colDate") }}</th>
                  <th>{{ t("colWeekday") }}</th>
                  <th>{{ t("colName") }}</th>
                </tr>
              </thead>
              <tbody>
                <tr v-for="s in added.skipped" :key="s.date">
                  <td class="mono">{{ s.date }}</td>
                  <td>{{ weekdayName(s.weekday) }}</td>
                  <td>{{ nameOf(s) }}</td>
                </tr>
              </tbody>
            </table>
          </template>
        </template>
      </template>
    </div>
  </div>
</template>

<style scoped>
.row {
  display: flex;
  gap: 6px;
}
.row input {
  flex: 1;
  min-width: 0;
}
.field .check {
  margin-bottom: 4px;
}
.cov {
  margin-top: 8px;
}
.warn {
  color: var(--danger);
  margin: 0 0 8px;
}
.stats.one {
  grid-template-columns: 1fr;
}
.stat.main b {
  font-size: 24px;
}
</style>
