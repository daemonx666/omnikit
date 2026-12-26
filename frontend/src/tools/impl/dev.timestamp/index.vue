<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref } from "vue";
import CopyButton from "../../toolkit/CopyButton.vue";
import { useToolI18n } from "../../toolkit/i18n";
import { usePersisted } from "../../toolkit/persisted";
import { takePendingInput } from "../../../stores/handoff";
import messages from "./messages";
import {
  currentTimestamp,
  formatInZone,
  listTimeZones,
  localZone,
  parseLocalDateTime,
  parseTimestamp,
  relativeTime,
  toInputValue,
  toIso8601,
  toLocalized,
  toRfc2822,
  zonedToMs,
  type TsUnit,
} from "./timestamp";

const ID = "dev.timestamp";
const { t, locale } = useToolI18n(messages);

const now = ref(Date.now());
let timer: ReturnType<typeof setInterval> | undefined;
onMounted(() => (timer = setInterval(() => (now.value = Date.now()), 100)));
onBeforeUnmount(() => clearInterval(timer));

const LOCAL = localZone();
const zones = listTimeZones();
const zoneSel = usePersisted(ID, "zone", "local");
const zone = computed(() => (zoneSel.value === "local" || !zones.includes(zoneSel.value) ? LOCAL : zoneSel.value));
const unitSel = usePersisted<TsUnit | "auto">(ID, "unit", "auto");

const tsText = ref(takePendingInput(ID)?.trim() ?? currentTimestamp(unitSel.value));
const dtText = ref(toInputValue(Date.now(), zone.value));

const nowSec = computed(() => String(Math.floor(now.value / 1000)));
const nowMs = computed(() => String(now.value));

const parsed = computed(() => (tsText.value.trim() ? parseTimestamp(tsText.value, unitSel.value) : null));
const unitName = (u: TsUnit) => t(({ s: "unitS", ms: "unitMs", us: "unitUs", ns: "unitNs" } as const)[u]);

interface Row {
  label: string;
  value: string;
}
const rows = computed<Row[]>(() => {
  const p = parsed.value;
  if (!p) return [];
  const ms = p.ms;
  return [
    { label: t("rowZone"), value: formatInZone(ms, zone.value) },
    { label: t("rowUtc"), value: formatInZone(ms, "UTC") },
    { label: t("rowIso"), value: toIso8601(ms, zone.value) },
    { label: t("rowRfc"), value: toRfc2822(ms, zone.value) },
    { label: t("rowLocalized"), value: toLocalized(ms, zone.value, locale.value) },
    { label: t("rowRelative"), value: relativeTime(ms, now.value, locale.value) },
  ];
});
const stampError = computed(() => (tsText.value.trim() && !parsed.value ? t("badStamp") : ""));

const dtMs = computed(() => {
  const p = parseLocalDateTime(dtText.value);
  return p ? zonedToMs(p.y, p.mo, p.d, p.h, p.mi, p.s, zone.value, p.ms) : null;
});
const dtRows = computed<Row[]>(() =>
  dtMs.value === null
    ? []
    : [
        { label: t("rowSeconds"), value: String(Math.floor(dtMs.value / 1000)) },
        { label: t("rowMillis"), value: String(dtMs.value) },
      ],
);

function useNowStamp() {
  tsText.value = currentTimestamp(unitSel.value);
}
function useNowDate() {
  dtText.value = toInputValue(Date.now(), zone.value);
}
const UNITS: (TsUnit | "auto")[] = ["auto", "s", "ms", "us", "ns"];
const unitLabel = (u: TsUnit | "auto") => (u === "auto" ? t("auto") : u === "us" ? "µs" : u);
</script>

<template>
  <div class="calc">
    <div class="pane">
      <div class="field">
        <span class="label">{{ t("now") }}</span>
        <div class="live">
          <span class="muted">{{ t("seconds") }}</span>
          <b class="mono">{{ nowSec }}</b>
          <CopyButton :text="nowSec" />
        </div>
        <div class="live">
          <span class="muted">{{ t("millis") }}</span>
          <b class="mono">{{ nowMs }}</b>
          <CopyButton :text="nowMs" />
        </div>
      </div>
      <div class="field">
        <label for="ts-zone">{{ t("zone") }}</label>
        <select id="ts-zone" v-model="zoneSel">
          <option value="local">{{ t("zoneLocal", { zone: LOCAL }) }}</option>
          <option v-for="z in zones" :key="z" :value="z">{{ z }}</option>
        </select>
      </div>
      <div class="field">
        <label for="ts-input">{{ t("tsLabel") }}</label>
        <div class="row">
          <input
            id="ts-input"
            v-model="tsText"
            type="text"
            class="mono"
            :placeholder="t('tsPlaceholder')"
            spellcheck="false"
          />
          <button class="btn" @click="useNowStamp">{{ t("useNow") }}</button>
        </div>
        <div class="seg">
          <button v-for="u in UNITS" :key="u" :class="{ on: unitSel === u }" @click="unitSel = u">{{ unitLabel(u) }}</button>
        </div>
      </div>
      <div class="field">
        <label for="ts-dt">{{ t("dtLabel") }}</label>
        <div class="row">
          <input id="ts-dt" v-model="dtText" type="datetime-local" step="1" />
          <button class="btn" @click="useNowDate">{{ t("useNow") }}</button>
        </div>
      </div>
      <p class="hint">{{ t("note") }}</p>
    </div>

    <div class="pane">
      <div class="section-title">{{ t("toDate") }}</div>
      <p v-if="stampError" class="danger">{{ stampError }}</p>
      <p v-else-if="!parsed" class="muted">{{ t("emptyStamp") }}</p>
      <template v-else>
        <p v-if="parsed.auto" class="hint detected">{{ t("detected", { unit: unitName(parsed.unit) }) }}</p>
        <table class="data">
          <tbody>
            <tr v-for="r in rows" :key="r.label">
              <td class="muted label-col">{{ r.label }}</td>
              <td class="mono selectable">{{ r.value }}</td>
              <td class="copy-col"><CopyButton :text="r.value" /></td>
            </tr>
          </tbody>
        </table>
      </template>

      <div class="section-title">{{ t("toStamp") }}</div>
      <p v-if="dtMs === null" class="danger">{{ t("badDate") }}</p>
      <table v-else class="data">
        <tbody>
          <tr v-for="r in dtRows" :key="r.label">
            <td class="muted label-col">{{ r.label }}</td>
            <td class="mono selectable">{{ r.value }}</td>
            <td class="copy-col"><CopyButton :text="r.value" /></td>
          </tr>
        </tbody>
      </table>
    </div>
  </div>
</template>

<style scoped>
.live {
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 4px 0;
}
.live span {
  width: 84px;
  flex: none;
}
.live b {
  flex: 1;
  font-size: 15px;
}
.row {
  display: flex;
  gap: 6px;
}
.row input {
  flex: 1;
  min-width: 0;
}
.label-col {
  width: 110px;
  white-space: nowrap;
}
.copy-col {
  width: 1%;
  text-align: right;
}
.detected {
  margin-bottom: 6px;
}
</style>
