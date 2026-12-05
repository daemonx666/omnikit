<script setup lang="ts">
import { computed, ref } from "vue";
import CopyButton from "../../toolkit/CopyButton.vue";
import { useToolI18n } from "../../toolkit/i18n";
import { usePersisted } from "../../toolkit/persisted";
import { formatQuantity, parseNumber } from "../converters.length/units";
import messages from "./messages";
import { belowAbsoluteZero, convertTemperature, TEMP_UNITS } from "./temperature";

const ID = "converters.temperature";
const { t, locale } = useToolI18n(messages);

const text = ref("25");
const unit = usePersisted(ID, "unit", "C");
const digits = usePersisted(ID, "digits", 8);

const value = computed(() => parseNumber(text.value));
const results = computed(() => (value.value === null ? null : convertTemperature(value.value, unit.value)));
const impossible = computed(() => value.value !== null && belowAbsoluteZero(value.value, unit.value));
const DIGITS = [4, 6, 8, 10, 12, 15];
const unitName = (id: string) => t(`u_${id}` as never);
const formula = (id: string) => t(`formula_${id}` as never);
const shown = (id: string) => (results.value ? formatQuantity(results.value[id], digits.value, locale.value) : "—");
const rawText = (id: string) => (results.value ? formatQuantity(results.value[id], digits.value, "en", false) : "");
</script>

<template>
  <div class="calc">
    <div class="pane">
      <div class="field">
        <label for="tp-v">{{ t("value") }}</label>
        <input id="tp-v" v-model="text" type="text" class="mono" spellcheck="false" inputmode="decimal" />
      </div>
      <div class="field">
        <label for="tp-u">{{ t("unit") }}</label>
        <select id="tp-u" v-model="unit">
          <option v-for="u in TEMP_UNITS" :key="u.id" :value="u.id">{{ u.symbol }} · {{ unitName(u.id) }}</option>
        </select>
      </div>
      <div class="field">
        <label for="tp-p">{{ t("precision") }}</label>
        <select id="tp-p" v-model.number="digits">
          <option v-for="d in DIGITS" :key="d" :value="d">{{ t("digits", { n: d }) }}</option>
        </select>
      </div>
      <p v-if="value === null" class="danger">{{ t("invalid") }}</p>
      <p v-else-if="impossible" class="danger">{{ t("belowZero") }}</p>
      <p class="hint">{{ t("hint") }}</p>
    </div>

    <div class="pane">
      <div class="cards">
        <div v-for="u in TEMP_UNITS" :key="u.id" class="stat" :class="{ active: u.id === unit }">
          <small>{{ unitName(u.id) }}</small>
          <b class="mono">{{ shown(u.id) }} {{ u.symbol }}</b>
          <div class="foot">
            <span class="hint">{{ formula(u.id) }}</span>
            <CopyButton :text="rawText(u.id)" />
          </div>
        </div>
      </div>
    </div>
  </div>
</template>

<style scoped>
.cards {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(260px, 1fr));
  gap: 10px;
  align-content: start;
}
.stat.active {
  outline: 2px solid var(--accent);
}
.foot {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  margin-top: 6px;
}
</style>
