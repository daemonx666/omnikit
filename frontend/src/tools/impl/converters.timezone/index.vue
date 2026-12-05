<script setup lang="ts">
import { computed, ref } from "vue";
import CopyButton from "../../toolkit/CopyButton.vue";
import { useToolI18n } from "../../toolkit/i18n";
import { usePersisted } from "../../toolkit/persisted";
import { localZone, toInputValue } from "../dev.timestamp/timestamp";
import messages from "./messages";
import ZonePicker from "./ZonePicker.vue";
import { convertTime, DEFAULT_TARGETS, dayDiffLabel, zoneName, type ZoneRow } from "./timezone";

const ID = "converters.timezone";
const { t, locale } = useToolI18n(messages);

const LOCAL = localZone();
const source = usePersisted(ID, "source", LOCAL);
const targets = usePersisted<string[]>(ID, "targets", [...DEFAULT_TARGETS]);
const dt = ref(toInputValue(Date.now(), source.value));

const result = computed(() => convertTime(dt.value, source.value, targets.value));
const atMs = computed(() => (result.value.ok ? result.value.ms : Date.now()));
const zh = computed(() => locale.value.startsWith("zh"));

function setNow() {
  dt.value = toInputValue(Date.now(), source.value);
}
function setSource(id: string) {
  // Keep the same instant when changing the source zone.
  const r = result.value;
  source.value = id;
  if (r.ok) dt.value = toInputValue(r.ms, id);
}
function addTarget(id: string) {
  if (!targets.value.includes(id)) targets.value = [...targets.value, id];
}
function removeTarget(id: string) {
  targets.value = targets.value.filter((z) => z !== id);
}
const weekdayText = (r: ZoneRow) => {
  const d = new Date(Date.UTC(2024, 0, 7 + r.weekday)); // 2024-01-07 is a Sunday
  return new Intl.DateTimeFormat(locale.value, { weekday: "short", timeZone: "UTC" }).format(d);
};
const lineOf = (r: ZoneRow) => `${zoneName(r.zone, locale.value)} (${r.zone}) ${r.date} ${r.time} ${r.offset}`;
const allText = computed(() => (result.value.ok ? result.value.rows.map(lineOf).join("\n") : ""));
</script>

<template>
  <div class="calc">
    <div class="pane">
      <div class="field">
        <label for="tz-dt">{{ t("dateTime") }}</label>
        <div class="row">
          <input id="tz-dt" v-model="dt" type="datetime-local" step="1" />
          <button class="btn" @click="setNow">{{ t("useNow") }}</button>
        </div>
      </div>
      <div class="field">
        <span class="label">{{ t("sourceZone") }}</span>
        <div class="current">
          <b>{{ zoneName(source, locale) }}</b>
          <span class="muted mono">{{ source }}</span>
          <span v-if="source === LOCAL" class="muted">· {{ t("local") }}</span>
        </div>
        <ZonePicker :placeholder="t('searchSource')" :at-ms="atMs" @pick="setSource" />
      </div>
      <p class="hint">{{ t("dstNote") }}</p>
    </div>

    <div class="pane">
      <div class="pane-head">
        <span>{{ t("targets") }}</span>
        <span class="spacer"></span>
        <button class="btn" @click="targets = [...DEFAULT_TARGETS]">{{ t("reset") }}</button>
        <CopyButton :text="allText" :label="t('copyAll')" />
      </div>
      <div class="body">
        <ZonePicker :placeholder="t('addZone')" :exclude="targets" :at-ms="atMs" @pick="addTarget" />
        <p v-if="!result.ok" class="danger">{{ t("invalid") }}</p>
        <template v-else>
          <p v-if="!targets.length" class="muted">{{ t("emptyTargets") }}</p>
          <table v-else class="data">
            <thead>
              <tr>
                <th>{{ t("colZone") }}</th>
                <th>{{ t("colTime") }}</th>
                <th>{{ t("colOffset") }}</th>
                <th>{{ t("dayDiff") }}</th>
                <th></th>
              </tr>
            </thead>
            <tbody>
              <tr>
                <td>
                  <b>{{ zoneName(source, locale) }}</b> <span class="muted">· {{ t("asSource") }}</span>
                </td>
                <td class="mono">{{ result.source.date }} {{ weekdayText(result.source) }} {{ result.source.time }}</td>
                <td class="mono">{{ result.source.offset }}</td>
                <td></td>
                <td></td>
              </tr>
              <tr v-for="r in result.rows" :key="r.zone">
                <td>
                  <b>{{ zoneName(r.zone, locale) }}</b>
                  <div class="muted id">{{ r.zone }}</div>
                </td>
                <td class="mono">{{ r.date }} {{ weekdayText(r) }} {{ r.time }}</td>
                <td class="mono">{{ r.offset }}</td>
                <td :class="r.dayDiff ? 'diff' : 'muted'">{{ dayDiffLabel(r.dayDiff, zh) || t("sameDay") }}</td>
                <td class="x"><button class="icon-btn" :title="t('remove')" @click="removeTarget(r.zone)">✕</button></td>
              </tr>
            </tbody>
          </table>
        </template>
      </div>
    </div>
  </div>
</template>

<style scoped>
.calc > .pane:last-child {
  padding: 0;
}
.body {
  padding: 10px 12px;
  overflow: auto;
  min-height: 0;
  display: flex;
  flex-direction: column;
  gap: 10px;
}
.row {
  display: flex;
  gap: 6px;
}
.row input {
  flex: 1;
  min-width: 0;
}
.current {
  display: flex;
  flex-wrap: wrap;
  gap: 4px 8px;
  align-items: baseline;
}
.id {
  font-size: 11px;
}
.diff {
  color: var(--accent);
  font-weight: 600;
  white-space: nowrap;
}
td.x {
  width: 1%;
  text-align: right;
}
</style>
