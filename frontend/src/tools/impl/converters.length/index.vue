<script setup lang="ts">
import { computed, ref } from "vue";
import CopyButton from "../../toolkit/CopyButton.vue";
import { useToolI18n } from "../../toolkit/i18n";
import { usePersisted } from "../../toolkit/persisted";
import messages from "./messages";
import { LENGTH_GROUPS, LENGTH_UNITS, unitsOfGroup } from "./length";
import { convertAll, formatQuantity, parseNumber } from "./units";

const ID = "converters.length";
const { t, locale } = useToolI18n(messages);

const text = ref("1");
const unit = usePersisted(ID, "unit", "m");
const digits = usePersisted(ID, "digits", 10);

const value = computed(() => parseNumber(text.value));
const results = computed(() => (value.value === null ? null : convertAll(value.value, unit.value, LENGTH_UNITS)));

function display(id: string): string {
  if (id === unit.value) return text.value;
  return results.value ? formatQuantity(results.value[id], digits.value, locale.value) : "";
}
function raw(id: string): string {
  if (id === unit.value) return text.value;
  return results.value ? formatQuantity(results.value[id], digits.value, "en", false) : "";
}
function onRow(id: string, e: Event) {
  unit.value = id;
  text.value = (e.target as HTMLInputElement).value;
}
const unitName = (id: string) => t(`u_${id}` as never);
const groupName = (g: string) => t(`g_${g}` as never);
const DIGITS = [4, 6, 8, 10, 12, 15];
</script>

<template>
  <div class="calc">
    <div class="pane">
      <div class="field">
        <label for="len-v">{{ t("value") }}</label>
        <input id="len-v" v-model="text" type="text" class="mono" spellcheck="false" inputmode="decimal" />
      </div>
      <div class="field">
        <label for="len-u">{{ t("unit") }}</label>
        <select id="len-u" v-model="unit">
          <optgroup v-for="g in LENGTH_GROUPS" :key="g" :label="groupName(g)">
            <option v-for="u in unitsOfGroup(g)" :key="u.id" :value="u.id">{{ u.symbol }} · {{ unitName(u.id) }}</option>
          </optgroup>
        </select>
      </div>
      <div class="field">
        <label for="len-p">{{ t("precision") }}</label>
        <select id="len-p" v-model.number="digits">
          <option v-for="d in DIGITS" :key="d" :value="d">{{ t("digits", { n: d }) }}</option>
        </select>
      </div>
      <p v-if="value === null" class="danger">{{ t("invalid") }}</p>
      <p class="hint">{{ t("hint") }}</p>
      <p class="hint note">{{ t("chineseNote") }}</p>
      <p class="hint note">{{ t("astroNote") }}</p>
    </div>

    <div class="pane">
      <div class="scroller">
        <table class="data">
          <thead>
            <tr>
              <th>{{ t("unitCol") }}</th>
              <th>{{ t("valueCol") }}</th>
              <th></th>
            </tr>
          </thead>
          <template v-for="g in LENGTH_GROUPS" :key="g">
            <tbody>
              <tr class="group">
                <td colspan="3">{{ groupName(g) }}</td>
              </tr>
              <tr v-for="u in unitsOfGroup(g)" :key="u.id" :class="{ active: u.id === unit }">
                <td class="name">
                  <b>{{ u.symbol }}</b> <span class="muted">{{ unitName(u.id) }}</span>
                </td>
                <td>
                  <input
                    type="text"
                    class="mono cell"
                    :value="display(u.id)"
                    spellcheck="false"
                    @input="onRow(u.id, $event)"
                    @focus="($event.target as HTMLInputElement).select()"
                  />
                </td>
                <td class="copy"><CopyButton :text="raw(u.id)" /></td>
              </tr>
            </tbody>
          </template>
        </table>
      </div>
    </div>
  </div>
</template>

<style scoped>
.calc > .pane:last-child {
  padding: 0;
}
.scroller {
  overflow: auto;
  min-height: 0;
  flex: 1;
}
.note {
  margin-top: 8px;
}
tr.group td {
  background: var(--soft);
  font-size: 12px;
  font-weight: 600;
  color: var(--muted);
  padding: 3px 10px;
}
tr.active td {
  background: var(--accent-soft);
}
td.name {
  white-space: nowrap;
  width: 220px;
}
td.copy {
  width: 1%;
  text-align: right;
}
input.cell {
  width: 100%;
  border: 1px solid transparent;
  background: transparent;
  padding: 2px 6px;
}
input.cell:focus {
  border-color: var(--accent);
  background: var(--panel);
}
</style>
