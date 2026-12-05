<script setup lang="ts">
import { computed, onMounted, ref } from "vue";
import CopyButton from "../../toolkit/CopyButton.vue";
import { useToolI18n } from "../../toolkit/i18n";
import { networkAllowed } from "../../toolkit/network";
import { usePersisted } from "../../toolkit/persisted";
import { parseNumber } from "../converters.length/units";
import messages from "./messages";
import {
  amountDigits,
  COMMON_CODES,
  CURRENCIES,
  currencyName,
  fetchRates,
  getRate,
  manualKey,
  type ManualRates,
  type RateTable,
} from "./currency";

const ID = "converters.currency";
const { t, locale } = useToolI18n(messages);

const amountText = ref("100");
const from = usePersisted(ID, "from", "CNY");
const to = usePersisted(ID, "to", "USD");
const table = usePersisted<RateTable | null>(ID, "rates", null);
const manual = usePersisted<ManualRates>(ID, "manual", {});

const allowed = computed(() => networkAllowed(ID));
const loading = ref(false);
const failure = ref("");

async function refresh() {
  if (!allowed.value || loading.value) return;
  loading.value = true;
  failure.value = "";
  try {
    table.value = await fetchRates();
  } catch (e) {
    const m = e instanceof Error ? e.message : String(e);
    failure.value = t("fetchFailed", { message: m === "timeout" ? t("timeout") : m });
  } finally {
    loading.value = false;
  }
}
onMounted(() => {
  const stale = !table.value || Date.now() - table.value.fetchedAt > 6 * 3600 * 1000;
  if (stale) void refresh();
});

const amount = computed(() => parseNumber(amountText.value));
const rate = computed(() => getRate(from.value, to.value, table.value, manual.value));

const fmt = (v: number, code: string, grouping = true) => {
  const d = amountDigits(code);
  const a = Math.abs(v);
  const frac = a !== 0 && a < 1 ? Math.max(d, 6) : d;
  return new Intl.NumberFormat(grouping ? locale.value : "en", {
    minimumFractionDigits: d,
    maximumFractionDigits: frac,
    useGrouping: grouping,
  }).format(v);
};
const converted = computed(() => (amount.value !== null && rate.value ? amount.value * rate.value.rate : null));
const rateText = computed(() =>
  rate.value
    ? new Intl.NumberFormat(locale.value, { maximumSignificantDigits: 8 }).format(rate.value.rate)
    : "",
);

const manualText = computed({
  get: () => String(manual.value[manualKey(from.value, to.value)] ?? ""),
  set: (s: string) => {
    const k = manualKey(from.value, to.value);
    const n = parseNumber(s);
    const next = { ...manual.value };
    if (n !== null && n > 0) next[k] = n;
    else delete next[k];
    manual.value = next;
  },
});
const hasManual = computed(() => !!manual.value[manualKey(from.value, to.value)]);

function swap() {
  [from.value, to.value] = [to.value, from.value];
}

const common = computed(() =>
  COMMON_CODES.filter((c) => c !== from.value).map((code) => {
    const r = getRate(from.value, code, table.value, manual.value);
    return { code, value: amount.value !== null && r ? amount.value * r.rate : null, manual: r?.source === "manual" };
  }),
);
const opts = computed(() => CURRENCIES.map((c) => ({ code: c.code, label: `${c.code} · ${currencyName(c.code, locale.value)}` })));
const dateOf = computed(() => table.value?.date ?? "");
const fetchedText = computed(() => (table.value ? new Date(table.value.fetchedAt).toLocaleString(locale.value) : ""));
</script>

<template>
  <div class="calc">
    <div class="pane">
      <div class="field">
        <label for="fx-a">{{ t("amount") }}</label>
        <input id="fx-a" v-model="amountText" type="text" class="mono" inputmode="decimal" spellcheck="false" />
      </div>
      <div class="field">
        <label for="fx-f">{{ t("from") }}</label>
        <select id="fx-f" v-model="from">
          <option v-for="o in opts" :key="o.code" :value="o.code">{{ o.label }}</option>
        </select>
      </div>
      <div class="swap">
        <button class="btn" @click="swap">⇅ {{ t("swap") }}</button>
      </div>
      <div class="field">
        <label for="fx-t">{{ t("to") }}</label>
        <select id="fx-t" v-model="to">
          <option v-for="o in opts" :key="o.code" :value="o.code">{{ o.label }}</option>
        </select>
      </div>
      <div class="field">
        <label for="fx-m">{{ t("manualTitle") }} · {{ t("manualLabel", { from, to }) }}</label>
        <div class="row">
          <input id="fx-m" v-model.lazy="manualText" type="text" class="mono" inputmode="decimal" spellcheck="false" />
          <button class="btn" :disabled="!hasManual" @click="manualText = ''">{{ t("manualClear") }}</button>
        </div>
        <span class="hint">{{ t("manualHint") }}</span>
      </div>
    </div>

    <div class="pane results">
      <p v-if="amount === null" class="danger">{{ t("invalid") }}</p>
      <p v-else-if="!rate" class="danger">{{ t("noRate", { from, to }) }}</p>
      <template v-else>
        <div class="stats big">
          <div class="stat">
            <small>{{ t("result") }}</small>
            <b class="mono">{{ converted !== null ? fmt(converted, to) : "—" }} {{ to }}</b>
          </div>
        </div>
        <div class="line">
          <span class="mono">{{ t("rateLine", { from, to, rate: rateText }) }}</span>
          <span class="muted">· {{ rate.source === "manual" ? t("sourceManual") : t("sourceEcb") }}</span>
          <CopyButton v-if="converted !== null" :text="fmt(converted, to, false)" />
        </div>
      </template>

      <div class="section-title">{{ t("ratesTitle") }}</div>
      <div class="meta">
        <template v-if="table">
          <span class="muted">{{ t("rateDate") }}</span>
          <span class="mono">{{ dateOf }} <span class="muted">{{ allowed ? "" : t("cached") }}</span></span>
          <span class="muted">{{ t("source") }}</span>
          <span>{{ t("sourceName") }}</span>
          <span class="muted">{{ t("fetchedAt") }}</span>
          <span>{{ fetchedText }}</span>
        </template>
        <span v-else class="muted span2">{{ t("noData") }}</span>
      </div>
      <div class="opts-row">
        <button class="btn" :disabled="!allowed || loading" @click="refresh">{{ loading ? t("loading") : t("refresh") }}</button>
        <span v-if="failure" class="danger">{{ failure }}</span>
      </div>
      <p v-if="!allowed" class="hint">{{ t("offlineNote") }}</p>

      <div class="section-title">{{ t("commonTitle") }}</div>
      <table class="data">
        <thead>
          <tr>
            <th>{{ t("colCurrency") }}</th>
            <th class="num">{{ t("colValue") }}</th>
          </tr>
        </thead>
        <tbody>
          <tr v-for="r in common" :key="r.code" class="click" :class="{ active: r.code === to }" @click="to = r.code">
            <td>
              <b>{{ r.code }}</b> <span class="muted">{{ currencyName(r.code, locale) }}</span>
            </td>
            <td class="num mono">
              <template v-if="r.value !== null">{{ fmt(r.value, r.code) }}<span v-if="r.manual" class="muted"> *</span></template>
              <span v-else class="muted">—</span>
            </td>
          </tr>
        </tbody>
      </table>
      <p class="hint ref">{{ t("reference") }}</p>
    </div>
  </div>
</template>

<style scoped>
.swap {
  margin: -4px 0 12px;
}
.row {
  display: flex;
  gap: 6px;
}
.row input {
  flex: 1;
  min-width: 0;
}
.stats.big {
  grid-template-columns: 1fr;
}
.stat b {
  font-size: 24px;
}
.line {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 8px;
  margin-top: 8px;
}
.meta {
  display: grid;
  grid-template-columns: auto 1fr;
  gap: 2px 14px;
  margin-bottom: 8px;
}
.span2 {
  grid-column: span 2;
}
tr.click {
  cursor: pointer;
}
tr.click:hover td,
tr.active td {
  background: var(--accent-soft);
}
.ref {
  margin-top: 8px;
}
</style>
