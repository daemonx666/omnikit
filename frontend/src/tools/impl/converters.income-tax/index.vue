<script setup lang="ts">
import { computed } from "vue";
import { useToolI18n } from "../../toolkit/i18n";
import { usePersisted } from "../../toolkit/persisted";
import messages from "./messages";
import {
  bonusTrapRanges,
  compareBonus,
  inTrap,
  monthlyWithholding,
  socialFromBase,
  specialDeductionMonthly,
  type Elderly,
  type Housing,
} from "./tax";

const ID = "converters.income-tax";
const { t, locale } = useToolI18n(messages);

interface Form {
  salary: number;
  socialMode: "direct" | "base";
  socialDirect: number;
  base: number;
  fundBase: number;
  pension: number;
  medical: number;
  unemployment: number;
  fundRate: number;
  children: number;
  infants: number;
  continuing: boolean;
  housing: Housing;
  elderly: Elderly;
  elderlyShare: number;
  pensionAnnual: number;
  bonus: number;
}
const form = usePersisted<Form>(ID, "form", {
  salary: 20000,
  socialMode: "base",
  socialDirect: 3000,
  base: 20000,
  fundBase: 20000,
  pension: 8,
  medical: 2,
  unemployment: 0.5,
  fundRate: 12,
  children: 0,
  infants: 0,
  continuing: false,
  housing: "none",
  elderly: "none",
  elderlyShare: 0,
  pensionAnnual: 0,
  bonus: 0,
});

const n = (v: unknown) => (Number.isFinite(Number(v)) ? Number(v) : 0);

const breakdown = computed(() =>
  socialFromBase(n(form.value.base), n(form.value.fundBase), {
    pension: n(form.value.pension),
    medical: n(form.value.medical),
    unemployment: n(form.value.unemployment),
    fund: n(form.value.fundRate),
  }),
);
const social = computed(() => (form.value.socialMode === "direct" ? n(form.value.socialDirect) : breakdown.value.total));
const special = computed(() =>
  specialDeductionMonthly({
    children: n(form.value.children),
    infants: n(form.value.infants),
    continuing: form.value.continuing,
    housing: form.value.housing,
    elderly: form.value.elderly,
    elderlyShare: n(form.value.elderlyShare),
  }),
);
const input = computed(() => ({
  salary: Math.max(0, n(form.value.salary)),
  social: Math.max(0, social.value),
  special: special.value,
  pensionAnnual: n(form.value.pensionAnnual),
}));
const year = computed(() => monthlyWithholding(input.value));
const bonus = computed(() => Math.max(0, n(form.value.bonus)));
const cmp = computed(() => (bonus.value > 0 ? compareBonus(input.value, bonus.value) : null));
const trap = computed(() => (bonus.value > 0 ? inTrap(bonus.value) : null));
const traps = bonusTrapRanges();

const money = (v: number) => v.toLocaleString(locale.value, { minimumFractionDigits: 2, maximumFractionDigits: 2 });
const int = (v: number) => v.toLocaleString(locale.value, { maximumFractionDigits: 2 });
const pct = (v: number) => `${Math.round(v * 1000) / 10}%`;
const effective = computed(() => (input.value.salary * 12 > 0 ? year.value.totalTax / (input.value.salary * 12) : 0));
const wayText = computed(() => (cmp.value ? t(cmp.value.best) : ""));

const sumText = computed(() =>
  t("socialSum", {
    n: int(breakdown.value.total),
    p: int(breakdown.value.pension),
    m: int(breakdown.value.medical),
    u: int(breakdown.value.unemployment),
    f: int(breakdown.value.fund),
  }),
);
const HOUSING: Housing[] = ["none", "loan", "rent1500", "rent1100", "rent800"];
const housingKey = (h: Housing) => `housing${h === "none" ? "None" : h === "loan" ? "Loan" : "Rent" + h.slice(4)}` as never;
const ELDERLY: Elderly[] = ["none", "only", "shared"];
const elderlyKey = (e: Elderly) => `elderly${e === "none" ? "None" : e === "only" ? "Only" : "Shared"}` as never;
</script>

<template>
  <div class="calc">
    <div class="pane">
      <div class="field">
        <label for="tx-s">{{ t("salary") }}</label>
        <input id="tx-s" v-model.number="form.salary" type="number" min="0" step="100" />
      </div>

      <fieldset>
        <legend>{{ t("socialTitle") }}</legend>
        <div class="field">
          <div class="seg">
            <button :class="{ on: form.socialMode === 'direct' }" @click="form.socialMode = 'direct'">{{ t("socialDirect") }}</button>
            <button :class="{ on: form.socialMode === 'base' }" @click="form.socialMode = 'base'">{{ t("socialBase") }}</button>
          </div>
        </div>
        <div v-if="form.socialMode === 'direct'" class="field">
          <label for="tx-sd">{{ t("socialTotal") }}</label>
          <input id="tx-sd" v-model.number="form.socialDirect" type="number" min="0" step="100" />
        </div>
        <template v-else>
          <div class="two">
            <div class="field">
              <label for="tx-b">{{ t("base") }}</label>
              <input id="tx-b" v-model.number="form.base" type="number" min="0" step="100" />
            </div>
            <div class="field">
              <label for="tx-fb">{{ t("fundBase") }}</label>
              <input id="tx-fb" v-model.number="form.fundBase" type="number" min="0" step="100" />
            </div>
          </div>
          <div class="three">
            <div class="field">
              <label for="tx-p">{{ t("pension") }}</label>
              <input id="tx-p" v-model.number="form.pension" type="number" min="0" step="0.5" />
            </div>
            <div class="field">
              <label for="tx-m">{{ t("medical") }}</label>
              <input id="tx-m" v-model.number="form.medical" type="number" min="0" step="0.5" />
            </div>
            <div class="field">
              <label for="tx-u">{{ t("unemployment") }}</label>
              <input id="tx-u" v-model.number="form.unemployment" type="number" min="0" step="0.1" />
            </div>
          </div>
          <div class="field">
            <label for="tx-f">{{ t("fundRate") }}</label>
            <select id="tx-f" v-model.number="form.fundRate">
              <option v-for="r in [5, 6, 7, 8, 9, 10, 11, 12]" :key="r" :value="r">{{ r }}%</option>
            </select>
          </div>
          <p class="hint tight">{{ sumText }}</p>
        </template>
      </fieldset>

      <fieldset>
        <legend>{{ t("specialTitle") }}</legend>
        <div class="two">
          <div class="field">
            <label for="tx-c">{{ t("children") }}</label>
            <input id="tx-c" v-model.number="form.children" type="number" min="0" step="1" />
          </div>
          <div class="field">
            <label for="tx-i">{{ t("infants") }}</label>
            <input id="tx-i" v-model.number="form.infants" type="number" min="0" step="1" />
          </div>
        </div>
        <label class="check gap"><input v-model="form.continuing" type="checkbox" /> {{ t("continuing") }}</label>
        <div class="field">
          <label for="tx-h">{{ t("housing") }}</label>
          <select id="tx-h" v-model="form.housing">
            <option v-for="h in HOUSING" :key="h" :value="h">{{ t(housingKey(h)) }}</option>
          </select>
        </div>
        <div class="field">
          <label for="tx-e">{{ t("elderly") }}</label>
          <select id="tx-e" v-model="form.elderly">
            <option v-for="e in ELDERLY" :key="e" :value="e">{{ t(elderlyKey(e)) }}</option>
          </select>
        </div>
        <div v-if="form.elderly === 'shared'" class="field">
          <label for="tx-es">{{ t("elderlyShare") }}</label>
          <input id="tx-es" v-model.number="form.elderlyShare" type="number" min="0" max="1500" step="100" />
        </div>
        <p class="hint tight">{{ t("specialSum", { n: int(special) }) }}</p>
      </fieldset>

      <div class="field">
        <label for="tx-pa">{{ t("pensionAnnual") }}</label>
        <input id="tx-pa" v-model.number="form.pensionAnnual" type="number" min="0" max="12000" step="1000" />
      </div>
      <div class="field">
        <label for="tx-bn">{{ t("bonus") }}</label>
        <input id="tx-bn" v-model.number="form.bonus" type="number" min="0" step="1000" />
        <span class="hint">{{ t("bonusHint") }}</span>
      </div>
    </div>

    <div class="pane">
      <div class="stats">
        <div class="stat">
          <small>{{ t("annualTax") }}</small>
          <b>{{ money(year.totalTax) }}</b>
        </div>
        <div class="stat">
          <small>{{ t("annualTakeHome") }}</small>
          <b>{{ money(year.totalTakeHome) }}</b>
        </div>
        <div class="stat">
          <small>{{ t("avgTakeHome") }}</small>
          <b>{{ money(year.totalTakeHome / 12) }}</b>
        </div>
        <div class="stat">
          <small>{{ t("effectiveRate") }}</small>
          <b>{{ pct(effective) }}</b>
        </div>
      </div>

      <div class="section-title">{{ t("monthTable") }}</div>
      <table class="data">
        <thead>
          <tr>
            <th>{{ t("colMonth") }}</th>
            <th class="num">{{ t("colCumIncome") }}</th>
            <th class="num">{{ t("colCumDeduction") }}</th>
            <th class="num">{{ t("colCumTaxable") }}</th>
            <th class="num">{{ t("colRate") }}</th>
            <th class="num">{{ t("colCumTax") }}</th>
            <th class="num">{{ t("colTax") }}</th>
            <th class="num">{{ t("colTakeHome") }}</th>
          </tr>
        </thead>
        <tbody>
          <tr v-for="r in year.rows" :key="r.month">
            <td>{{ t("monthN", { n: r.month }) }}</td>
            <td class="num">{{ int(r.cumIncome) }}</td>
            <td class="num">{{ int(r.cumDeduction) }}</td>
            <td class="num">{{ int(r.cumTaxable) }}</td>
            <td class="num">{{ pct(r.rate) }}</td>
            <td class="num">{{ money(r.cumTax) }}</td>
            <td class="num strong">{{ money(r.tax) }}</td>
            <td class="num">{{ money(r.takeHome) }}</td>
          </tr>
        </tbody>
      </table>

      <template v-if="cmp">
        <div class="section-title">{{ t("bonusTitle") }}</div>
        <table class="data">
          <thead>
            <tr>
              <th>{{ t("colMethod") }}</th>
              <th class="num">{{ t("colBonusTax") }}</th>
              <th class="num">{{ t("colTotalTax") }}</th>
              <th class="num">{{ t("colBonusNet") }}</th>
            </tr>
          </thead>
          <tbody>
            <tr :class="{ best: cmp.best === 'separate' }">
              <td>{{ t("separate") }}</td>
              <td class="num">{{ money(cmp.separateBonusTax) }}</td>
              <td class="num">{{ money(cmp.separateTotal) }}</td>
              <td class="num">{{ money(cmp.bonus - cmp.separateBonusTax) }}</td>
            </tr>
            <tr :class="{ best: cmp.best === 'combined' }">
              <td>{{ t("combined") }}</td>
              <td class="num">{{ money(cmp.combinedBonusTax) }}</td>
              <td class="num">{{ money(cmp.combinedTotal) }}</td>
              <td class="num">{{ money(cmp.bonus - cmp.combinedBonusTax) }}</td>
            </tr>
          </tbody>
        </table>
        <p class="rec ok">
          {{ cmp.saving > 0 ? t("recommend", { way: wayText, n: money(cmp.saving) }) : t("recommendTie") }}
        </p>
        <p v-if="trap" class="danger">{{ t("inTrap", { bonus: int(bonus), from: int(trap.from), to: int(trap.to) }) }}</p>
      </template>

      <div class="section-title">{{ t("trapTitle") }}</div>
      <p class="hint">{{ t("trapNote") }}</p>
      <ul class="traps hint">
        <li v-for="r in traps" :key="r.from" class="mono">{{ int(r.from) }} – {{ int(r.to) }}</li>
      </ul>
      <p class="hint note">{{ t("note") }}</p>
      <p class="hint">{{ t("note2") }}</p>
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
.three {
  display: grid;
  grid-template-columns: 1fr 1fr 1fr;
  gap: 6px;
}
.tight {
  margin: -4px 0 8px;
}
.gap {
  margin-bottom: 12px;
}
.stat b {
  font-size: 16px;
}
td.strong {
  font-weight: 600;
}
tr.best td {
  background: var(--accent-soft);
}
.rec {
  margin: 8px 0 0;
  font-weight: 600;
}
.traps {
  margin: 4px 0 0;
  padding-left: 18px;
  columns: 2;
}
.note {
  margin-top: 12px;
}
</style>
