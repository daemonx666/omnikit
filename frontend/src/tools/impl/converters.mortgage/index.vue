<script setup lang="ts">
import { computed } from "vue";
import { useToolI18n } from "../../toolkit/i18n";
import { usePersisted } from "../../toolkit/persisted";
import { saveFile } from "../../toolkit/file";
import messages from "./messages";
import { computeMortgage, rateFromLpr, toCsv, type LoanType, type Method, type PrepayMode } from "./mortgage";

const ID = "converters.mortgage";
const { t, locale } = useToolI18n(messages);

interface Form {
  type: LoanType;
  method: Method;
  years: number;
  cAmount: number;
  cRateMode: "fixed" | "lpr";
  cRate: number;
  lpr: number;
  bp: number;
  fAmount: number;
  fRate: number;
  prepayOn: boolean;
  pMonth: number;
  pAmount: number;
  pMode: PrepayMode;
}
const form = usePersisted<Form>(ID, "form", {
  type: "commercial",
  method: "installment",
  years: 30,
  cAmount: 100,
  cRateMode: "fixed",
  cRate: 3.1,
  lpr: 3.5,
  bp: -40,
  fAmount: 50,
  fRate: 2.6,
  prepayOn: false,
  pMonth: 12,
  pAmount: 20,
  pMode: "shorten",
});

const WAN = 10000;
const cRateEff = computed(() => (form.value.cRateMode === "lpr" ? rateFromLpr(Number(form.value.lpr), Number(form.value.bp)) : Number(form.value.cRate)));
const showC = computed(() => form.value.type !== "fund");
const showF = computed(() => form.value.type !== "commercial");

const outcome = computed(() => {
  const f = form.value;
  return computeMortgage({
    type: f.type,
    method: f.method,
    years: Number(f.years),
    commercial: { amount: Number(f.cAmount) * WAN, rate: cRateEff.value },
    fund: { amount: Number(f.fAmount) * WAN, rate: Number(f.fRate) },
    prepay: f.prepayOn ? { month: Number(f.pMonth), amount: Number(f.pAmount) * WAN, mode: f.pMode } : null,
  });
});
const result = computed(() => (outcome.value.ok ? outcome.value.result : null));
const errorText = computed(() => {
  const o = outcome.value;
  if (o.ok) return "";
  const max = Math.max(1, Math.round(Number(form.value.years) * 12) - 1);
  return t(`err_${o.error}` as never, { max });
});

const money = (v: number) => v.toLocaleString(locale.value, { minimumFractionDigits: 2, maximumFractionDigits: 2 });
const summary = computed(() => result.value?.summary);
const monthsText = computed(() => {
  const n = summary.value?.months ?? 0;
  return t("monthsValue", { n, y: Math.floor(n / 12), m: n % 12 });
});
const saved = computed(() => {
  const r = result.value;
  if (!r || !r.baseline) return null;
  return {
    interest: r.baseline.totalInterest - r.summary.totalInterest,
    months: r.baseline.months - r.summary.months,
    newPayment: r.rows.find((x) => x.prepaid > 0) ? (r.rows[r.rows.findIndex((x) => x.prepaid > 0) + 1]?.payment ?? 0) : 0,
  };
});

async function exportCsv() {
  if (!result.value) return;
  const csv = toCsv(result.value.rows, [
    t("colMonth"),
    t("colPayment"),
    t("colPrincipal"),
    t("colInterest"),
    t("colPrepaid"),
    t("colBalance"),
  ]);
  await saveFile(t("csvName"), csv);
}

const TYPES: LoanType[] = ["commercial", "fund", "combined"];
const METHODS: Method[] = ["installment", "principal"];
</script>

<template>
  <div class="calc">
    <div class="pane">
      <div class="field">
        <span class="label">{{ t("type") }}</span>
        <div class="seg">
          <button v-for="x in TYPES" :key="x" :class="{ on: form.type === x }" @click="form.type = x">{{ t(x) }}</button>
        </div>
      </div>
      <div class="field">
        <span class="label">{{ t("method") }}</span>
        <div class="seg">
          <button v-for="x in METHODS" :key="x" :class="{ on: form.method === x }" @click="form.method = x">{{ t(x) }}</button>
        </div>
      </div>
      <div class="field">
        <label for="mg-y">{{ t("years") }}（{{ t("yearsUnit") }}）</label>
        <input id="mg-y" v-model.number="form.years" type="number" min="1" max="40" step="1" />
      </div>

      <fieldset v-if="showC">
        <legend>{{ t("commercialTitle") }}</legend>
        <div class="field">
          <label for="mg-ca">{{ t("amount") }}</label>
          <input id="mg-ca" v-model.number="form.cAmount" type="number" min="0" step="1" />
        </div>
        <div class="field">
          <span class="label">{{ t("rateMode") }}</span>
          <div class="seg">
            <button :class="{ on: form.cRateMode === 'fixed' }" @click="form.cRateMode = 'fixed'">{{ t("rateFixed") }}</button>
            <button :class="{ on: form.cRateMode === 'lpr' }" @click="form.cRateMode = 'lpr'">{{ t("rateLpr") }}</button>
          </div>
        </div>
        <div v-if="form.cRateMode === 'fixed'" class="field">
          <label for="mg-cr">{{ t("rate") }}</label>
          <input id="mg-cr" v-model.number="form.cRate" type="number" min="0" max="30" step="0.01" />
        </div>
        <template v-else>
          <div class="two">
            <div class="field">
              <label for="mg-lpr">{{ t("lpr") }}</label>
              <input id="mg-lpr" v-model.number="form.lpr" type="number" step="0.05" />
            </div>
            <div class="field">
              <label for="mg-bp">{{ t("bp") }}</label>
              <input id="mg-bp" v-model.number="form.bp" type="number" step="5" />
            </div>
          </div>
          <p class="hint tight">{{ t("rateIs", { rate: cRateEff }) }}</p>
          <p class="hint tight">{{ t("lprNote") }}</p>
        </template>
      </fieldset>

      <fieldset v-if="showF">
        <legend>{{ t("fundTitle") }}</legend>
        <div class="two">
          <div class="field">
            <label for="mg-fa">{{ t("amount") }}</label>
            <input id="mg-fa" v-model.number="form.fAmount" type="number" min="0" step="1" />
          </div>
          <div class="field">
            <label for="mg-fr">{{ t("rate") }}</label>
            <input id="mg-fr" v-model.number="form.fRate" type="number" min="0" max="30" step="0.01" />
          </div>
        </div>
      </fieldset>

      <fieldset>
        <legend>
          <label class="check"><input v-model="form.prepayOn" type="checkbox" /> {{ t("prepay") }}</label>
        </legend>
        <template v-if="form.prepayOn">
          <div class="two">
            <div class="field">
              <label for="mg-pm">{{ t("prepayMonth") }}</label>
              <input id="mg-pm" v-model.number="form.pMonth" type="number" min="1" step="1" />
            </div>
            <div class="field">
              <label for="mg-pa">{{ t("prepayAmount") }}</label>
              <input id="mg-pa" v-model.number="form.pAmount" type="number" min="0" step="1" />
            </div>
          </div>
          <div class="field">
            <span class="label">{{ t("prepayMode") }}</span>
            <label class="check"><input v-model="form.pMode" type="radio" value="shorten" /> {{ t("shorten") }}</label>
            <label class="check"><input v-model="form.pMode" type="radio" value="lower" /> {{ t("lower") }}</label>
          </div>
          <p v-if="form.type === 'combined'" class="hint tight">{{ t("prepayNote") }}</p>
        </template>
      </fieldset>
    </div>

    <div class="pane results">
      <p v-if="!result" class="danger pad">{{ errorText }}</p>
      <template v-else>
        <div class="top">
          <div class="stats">
            <div class="stat">
              <small>{{ t("firstPayment") }}</small>
              <b>{{ money(result.summary.firstPayment) }}</b>
            </div>
            <div class="stat">
              <small>{{ t("lastPayment") }}</small>
              <b>{{ money(result.summary.lastPayment) }}</b>
            </div>
            <div class="stat">
              <small>{{ t("totalInterest") }}</small>
              <b>{{ money(result.summary.totalInterest) }}</b>
            </div>
            <div class="stat">
              <small>{{ t("totalPaid") }}</small>
              <b>{{ money(result.summary.totalPaid) }}</b>
            </div>
          </div>
          <div class="line">
            <span class="muted">{{ t("months") }}：</span><span>{{ monthsText }}</span>
            <template v-if="saved">
              <span class="muted sep">|</span>
              <span class="muted">{{ t("saved") }}：</span>
              <span class="ok">{{ t("savedInterest") }} {{ money(saved.interest) }}</span>
              <span v-if="saved.months > 0" class="ok">· {{ t("savedMonths") }} {{ saved.months }}</span>
              <span v-if="form.pMode === 'lower' && saved.newPayment">· {{ t("newPayment") }} {{ money(saved.newPayment) }}</span>
            </template>
          </div>
        </div>
        <div class="pane-head">
          <span>{{ t("table") }}</span>
          <span class="spacer"></span>
          <span class="hint">{{ t("rounding") }}</span>
          <button class="btn" @click="exportCsv">{{ t("exportCsv") }}</button>
        </div>
        <div class="scroller">
          <table class="data">
            <thead>
              <tr>
                <th class="num">{{ t("colMonth") }}</th>
                <th class="num">{{ t("colPayment") }}</th>
                <th class="num">{{ t("colPrincipal") }}</th>
                <th class="num">{{ t("colInterest") }}</th>
                <th v-if="saved" class="num">{{ t("colPrepaid") }}</th>
                <th class="num">{{ t("colBalance") }}</th>
              </tr>
            </thead>
            <tbody>
              <tr v-for="r in result.rows" :key="r.month" :class="{ pre: r.prepaid > 0 }">
                <td class="num">{{ r.month }}</td>
                <td class="num">{{ money(r.payment) }}</td>
                <td class="num">{{ money(r.principal) }}</td>
                <td class="num">{{ money(r.interest) }}</td>
                <td v-if="saved" class="num">{{ r.prepaid ? money(r.prepaid) : "" }}</td>
                <td class="num">{{ money(r.balance) }}</td>
              </tr>
            </tbody>
          </table>
        </div>
      </template>
    </div>
  </div>
</template>

<style scoped>
fieldset {
  border: 1px solid var(--line);
  border-radius: 8px;
  margin: 0 0 12px;
  padding: 8px 10px 0;
}
legend {
  font-size: 12px;
  color: var(--muted);
  padding: 0 4px;
}
.two {
  display: grid;
  grid-template-columns: 1fr 1fr;
  gap: 8px;
}
.tight {
  margin: -4px 0 8px;
}
.calc > .pane.results {
  padding: 0;
  overflow: hidden;
}
.pad {
  padding: 12px;
}
.top {
  padding: 12px;
  display: grid;
  gap: 8px;
}
.stat b {
  font-size: 16px;
}
.line {
  display: flex;
  flex-wrap: wrap;
  gap: 4px 8px;
  align-items: baseline;
}
.sep {
  margin: 0 4px;
}
.pane-head .hint {
  max-width: 320px;
  line-height: 1.2;
}
.scroller {
  flex: 1;
  min-height: 0;
  overflow: auto;
}
tr.pre td {
  background: var(--accent-soft);
}
</style>
