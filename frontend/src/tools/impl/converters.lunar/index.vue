<script setup lang="ts">
import { computed, onMounted, ref, shallowRef } from "vue";
import CopyButton from "../../toolkit/CopyButton.vue";
import { useToolI18n } from "../../toolkit/i18n";
import { usePersisted } from "../../toolkit/persisted";
import messages from "./messages";
import {
  FESTIVAL_EN,
  leapMonthOf,
  loadLunarLib,
  lunarToSolar,
  MAX_YEAR,
  MIN_YEAR,
  solarToLunar,
  TERM_EN,
  tr,
  ZODIAC_EN,
  type LunarError,
  type LunarLib,
  type LunarResult,
} from "./lunar";

const ID = "converters.lunar";
const { t, locale } = useToolI18n(messages);
const zh = computed(() => locale.value.startsWith("zh"));

const lib = shallowRef<LunarLib | null>(null);
const loadError = ref(false);
onMounted(async () => {
  try {
    lib.value = await loadLunarLib();
  } catch {
    loadError.value = true;
  }
});

const mode = usePersisted<"solar" | "lunar">(ID, "mode", "solar");
const iso = (d: Date) => `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, "0")}-${String(d.getDate()).padStart(2, "0")}`;
const solarText = ref(iso(new Date()));
const lYear = ref(new Date().getFullYear());
const lMonth = ref(1);
const lLeap = ref(false);
const lDay = ref(1);

const MONTH_NAMES = ["正", "二", "三", "四", "五", "六", "七", "八", "九", "十", "冬", "腊"];
const DAY_NAMES = [
  "初一", "初二", "初三", "初四", "初五", "初六", "初七", "初八", "初九", "初十",
  "十一", "十二", "十三", "十四", "十五", "十六", "十七", "十八", "十九", "二十",
  "廿一", "廿二", "廿三", "廿四", "廿五", "廿六", "廿七", "廿八", "廿九", "三十",
];
const monthLabel = (m: number) => (zh.value ? `${MONTH_NAMES[m - 1]}月` : `${m} (${MONTH_NAMES[m - 1]})`);
const dayLabel = (d: number) => (zh.value ? DAY_NAMES[d - 1] : `${d} (${DAY_NAMES[d - 1]})`);

const result = computed<LunarResult | null>(() => {
  const l = lib.value;
  if (!l) return null;
  if (mode.value === "solar") {
    const m = solarText.value.match(/^(\d{4})-(\d{2})-(\d{2})$/);
    if (!m) return { ok: false, error: { code: "badSolar" } };
    return solarToLunar(l, Number(m[1]), Number(m[2]), Number(m[3]));
  }
  return lunarToSolar(l, Number(lYear.value), lMonth.value, lLeap.value, lDay.value);
});

function errorText(e: LunarError): string {
  switch (e.code) {
    case "solarRange":
    case "lunarRange":
      return t(e.code === "solarRange" ? "err_solarRange" : "err_lunarRange", { min: MIN_YEAR, max: MAX_YEAR });
    case "badSolar":
      return t("err_badSolar");
    case "badMonth":
      return t("err_badMonth");
    case "noLeap":
      return e.leap
        ? t("err_noLeapOther", { year: e.year, month: zh.value ? MONTH_NAMES[e.month - 1] : e.month, leap: zh.value ? MONTH_NAMES[e.leap - 1] : e.leap })
        : t("err_noLeapNone", { year: e.year, month: zh.value ? MONTH_NAMES[e.month - 1] : e.month });
    case "badDay":
      return t("err_badDay", { max: e.max });
  }
}

const info = computed(() => (result.value?.ok ? result.value.info : null));
const weekday = computed(() => (info.value ? t("weekdayFmt", { d: t("weekdays").split(",")[info.value.solar.weekday] }) : ""));
const solarString = computed(() => {
  const s = info.value?.solar;
  return s ? `${s.year}-${String(s.month).padStart(2, "0")}-${String(s.day).padStart(2, "0")}` : "";
});
const lunarString = computed(() => {
  const l = info.value?.lunar;
  return l ? `${l.yearText}年${l.monthText}${l.dayText}` : "";
});
const lunarNumbers = computed(() => {
  const l = info.value?.lunar;
  return l ? t("lunarLine", { year: l.year, leap: l.isLeap ? t("leapWord") : "", month: l.month, day: l.day }) : "";
});

function switchMode(m: "solar" | "lunar") {
  const i = info.value;
  if (i && m !== mode.value) {
    if (m === "lunar") {
      lYear.value = i.lunar.year;
      lMonth.value = i.lunar.month;
      lLeap.value = i.lunar.isLeap;
      lDay.value = i.lunar.day;
    } else {
      solarText.value = solarString.value;
    }
  }
  mode.value = m;
}
function today() {
  const d = new Date();
  if (mode.value === "solar") solarText.value = iso(d);
  else if (lib.value) {
    const r = solarToLunar(lib.value, d.getFullYear(), d.getMonth() + 1, d.getDate());
    if (r.ok) {
      lYear.value = r.info.lunar.year;
      lMonth.value = r.info.lunar.month;
      lLeap.value = r.info.lunar.isLeap;
      lDay.value = r.info.lunar.day;
    }
  }
}
const leapOfYear = computed(() => (lib.value ? leapMonthOf(lib.value, Number(lYear.value) || 0) : 0));
const note = computed(() => t("note", { min: MIN_YEAR, max: MAX_YEAR }));
</script>

<template>
  <div class="calc">
    <div class="pane">
      <div class="field">
        <div class="seg">
          <button :class="{ on: mode === 'solar' }" @click="switchMode('solar')">{{ t("modeSolar") }}</button>
          <button :class="{ on: mode === 'lunar' }" @click="switchMode('lunar')">{{ t("modeLunar") }}</button>
        </div>
      </div>
      <template v-if="mode === 'solar'">
        <div class="field">
          <label for="ln-s">{{ t("solarDate") }}</label>
          <input id="ln-s" v-model="solarText" type="date" min="1900-01-01" max="2100-12-31" />
        </div>
      </template>
      <template v-else>
        <div class="field">
          <label for="ln-y">{{ t("lunarYear") }}</label>
          <input id="ln-y" v-model.number="lYear" type="number" :min="MIN_YEAR" :max="MAX_YEAR" />
        </div>
        <div class="field">
          <label for="ln-m">{{ t("lunarMonth") }}</label>
          <select id="ln-m" v-model.number="lMonth">
            <option v-for="m in 12" :key="m" :value="m">{{ monthLabel(m) }}</option>
          </select>
          <label class="check">
            <input v-model="lLeap" type="checkbox" /> {{ t("leap") }}
            <span v-if="leapOfYear" class="muted">({{ lYear }}: {{ monthLabel(leapOfYear) }})</span>
          </label>
        </div>
        <div class="field">
          <label for="ln-d">{{ t("lunarDay") }}</label>
          <select id="ln-d" v-model.number="lDay">
            <option v-for="d in 30" :key="d" :value="d">{{ dayLabel(d) }}</option>
          </select>
        </div>
      </template>
      <button class="btn" @click="today">{{ t("today") }}</button>
      <p class="hint note">{{ note }}</p>
    </div>

    <div class="pane">
      <p v-if="loadError" class="danger">{{ t("loadFailed") }}</p>
      <p v-else-if="!lib" class="muted">{{ t("loading") }}</p>
      <p v-else-if="result && !result.ok" class="danger">{{ errorText(result.error) }}</p>
      <template v-else-if="info">
        <div class="stats two">
          <div class="stat">
            <small>{{ t("lunarDate") }}</small>
            <b>{{ lunarString }}</b>
            <span class="hint">{{ lunarNumbers }}</span>
          </div>
          <div class="stat">
            <small>{{ t("solarDate2") }}</small>
            <b class="mono">{{ solarString }}</b>
            <span class="hint">{{ weekday }}</span>
          </div>
        </div>

        <div class="section-title">{{ t("ganzhi") }}</div>
        <div class="stats">
          <div class="stat">
            <small>{{ t("yearPillar") }}</small>
            <b>{{ info.ganzhi.year }}</b>
          </div>
          <div class="stat">
            <small>{{ t("monthPillar") }}</small>
            <b>{{ info.ganzhi.month }}</b>
          </div>
          <div class="stat">
            <small>{{ t("dayPillar") }}</small>
            <b>{{ info.ganzhi.day }}</b>
          </div>
          <div class="stat">
            <small>{{ t("zodiac") }}</small>
            <b>{{ zh ? info.zodiac : `${ZODIAC_EN[info.zodiac] ?? ""} (${info.zodiac})` }}</b>
          </div>
        </div>

        <div class="section-title">{{ t("terms") }}</div>
        <ul class="plain">
          <li v-if="info.termToday" class="ok">{{ t("termToday", { name: tr(TERM_EN, info.termToday, zh) }) }}</li>
          <li>{{ t("nextTerm", { name: tr(TERM_EN, info.nextTerm.name, zh), date: info.nextTerm.date, days: info.nextTerm.days }) }}</li>
          <li class="muted">{{ t("prevTerm", { name: tr(TERM_EN, info.prevTerm.name, zh), date: info.prevTerm.date }) }}</li>
        </ul>

        <div class="section-title">{{ t("festivals") }}</div>
        <p v-if="!info.festivals.length" class="muted">{{ t("noFestival") }}</p>
        <div v-else class="chips">
          <span v-for="f in info.festivals" :key="f" class="chip">{{ tr(FESTIVAL_EN, f, zh) }}</span>
        </div>
        <template v-if="info.solarFestivals.length">
          <div class="section-title">{{ t("solarFestivals") }}</div>
          <div class="chips">
            <span v-for="f in info.solarFestivals" :key="f" class="chip">{{ tr(FESTIVAL_EN, f, zh) }}</span>
          </div>
        </template>
        <div class="foot">
          <CopyButton :text="`${lunarString}  ${solarString}  ${info.ganzhi.year}年 ${info.zodiac}年`" />
        </div>
      </template>
    </div>
  </div>
</template>

<style scoped>
.stats.two {
  grid-template-columns: repeat(auto-fit, minmax(220px, 1fr));
}
.stat b {
  font-size: 20px;
}
.plain {
  margin: 0;
  padding-left: 18px;
}
.chips {
  display: flex;
  flex-wrap: wrap;
  gap: 6px;
}
.chip {
  background: var(--accent-soft);
  border-radius: 12px;
  padding: 2px 10px;
}
.note {
  margin-top: 12px;
}
.foot {
  margin-top: 16px;
}
</style>
