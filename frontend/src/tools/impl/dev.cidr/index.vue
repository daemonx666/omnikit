<script setup lang="ts">
import { computed, ref, watch } from "vue";
import { saveFile } from "../../toolkit/file";
import { useToolI18n } from "../../toolkit/i18n";
import CopyButton from "../../toolkit/CopyButton.vue";
import { takePendingInput } from "../../../stores/handoff";
import messages from "./messages";
import { CidrError, parseCidr, ipv4, splitNetwork, compareNetwork, subnetCsv } from "./cidr";
const { t, locale } = useToolI18n(messages);
const input = ref(takePendingInput("dev.cidr") ?? "192.168.10.25/24");
const target = ref(26),
  query = ref(""),
  tab = ref<"subnets" | "contains">("subnets");
const exportStatus = ref<"saved" | "exportError" | "">("");
const result = computed(() => {
  if (!input.value.trim()) return null;
  try {
    return { network: parseCidr(input.value), error: "" };
  } catch (e) {
    return { network: null, error: t(e instanceof CidrError ? e.code : "address") };
  }
});
const net = computed(() => result.value?.network);
watch(
  net,
  (n) => {
    if (n && target.value < n.prefix) target.value = Math.min(32, n.prefix + 2);
    exportStatus.value = "";
  },
  { immediate: true },
);
const split = computed(() => {
  if (!net.value) return null;
  try {
    return { value: splitNetwork(net.value, target.value), error: "" };
  } catch {
    return { value: null, error: t("subnet") };
  }
});
const comparisons = computed(() =>
  query.value
    .slice(0, 16000)
    .split(/\r?\n/)
    .filter((s) => s.trim())
    .slice(0, 100)
    .map((text) => {
      try {
        return { text, ...compareNetwork(net.value!, text.trim()), error: "" };
      } catch {
        return { text, cidr: "", relation: "outside" as const, error: t("address") };
      }
    }),
);
const count = (n: number) => n.toLocaleString(locale.value);
const details = computed(() =>
  net.value
    ? ([
        ["network", ipv4(net.value.network)],
        ["netmask", ipv4(net.value.mask)],
        ["wildcard", ipv4(net.value.wildcard)],
        ["broadcast", net.value.prefix >= 31 ? "—" : ipv4(net.value.broadcast)],
        ["first", ipv4(net.value.first)],
        ["last", ipv4(net.value.last)],
      ] as const)
    : ([] as const),
);
function example(s: string) {
  input.value = s;
  target.value = Math.min(32, parseCidr(s).prefix + 2);
}
const summary = computed(() =>
  net.value
    ? `${net.value.cidr}\n${Array.from(details.value)
        .map(([key, value]) => `${t(key)}: ${value}`)
        .join("\n")}\n${t("usable")}: ${net.value.usable}`
    : "",
);
async function download() {
  if (!split.value?.value) return;
  exportStatus.value = "";
  try {
    if (await saveFile("subnets.csv", subnetCsv(split.value.value.rows))) exportStatus.value = "saved";
  } catch {
    exportStatus.value = "exportError";
  }
}
</script>
<template>
  <div class="tool-page scroll cidr">
    <section class="pane input-card">
      <label for="cidr-input">{{ t("input") }}</label>
      <div class="input-row">
        <input
          id="cidr-input"
          v-model="input"
          class="mono address-input"
          type="text"
          spellcheck="false"
          maxlength="80"
          placeholder="192.168.10.25/24"
        /><CopyButton :text="summary" :label="t('copy')" />
      </div>
      <div class="samples">
        <button @click="example('192.168.10.25/24')">192.168.10.25/24</button
        ><button @click="example('10.0.0.0/255.255.0.0')">10.0.0.0/255.255.0.0</button
        ><button @click="example('172.16.0.0/31')">/31 {{ t("pointToPoint") }}</button>
      </div>
      <p v-if="result?.error" class="danger" role="alert">{{ result.error }}</p>
      <p v-else-if="net?.normalized" class="muted" role="status">
        {{ t("normalized") }} <b class="mono">{{ net.cidr }}</b>
      </p>
    </section>
    <template v-if="net"
      ><div class="metrics">
        <div class="metric">
          <span>{{ t("canonical") }}</span
          ><strong class="mono">{{ net.cidr }}</strong>
        </div>
        <div class="metric">
          <span>{{ t("total") }}</span
          ><strong>{{ count(net.total) }}</strong>
        </div>
        <div class="metric">
          <span>{{ t("usable") }}</span
          ><strong>{{ count(net.usable) }}</strong>
        </div>
        <div class="metric">
          <span>{{ t("networkPrefix") }}</span
          ><strong
            >/{{ net.prefix }} <small>· {{ 32 - net.prefix }} {{ t("hostBits") }}</small></strong
          >
        </div>
      </div>
      <section class="pane details">
        <div v-for="[key, value] in details" :key="key">
          <span>{{ t(key) }}</span
          ><code class="selectable">{{ value }}</code>
        </div>
      </section>
      <p v-if="net.prefix >= 31" class="convention">{{ net.prefix === 31 ? t("p31") : t("p32") }}</p>
      <section class="pane analysis">
        <div class="analysis-head">
          <div class="seg">
            <button :class="{ on: tab === 'subnets' }" @click="tab = 'subnets'">{{ t("split") }}</button
            ><button :class="{ on: tab === 'contains' }" @click="tab = 'contains'">{{ t("analyze") }}</button>
          </div>
          <template v-if="tab === 'subnets'"
            ><label
              >{{ t("newPrefix") }}
              <select v-model="target">
                <option v-for="p in 33 - net.prefix" :key="p" :value="net.prefix + p - 1">/{{ net.prefix + p - 1 }}</option>
              </select></label
            ><span class="spacer" /><button class="btn" :disabled="!split?.value" @click="download">
              {{ t("export") }}
            </button></template
          >
        </div>
        <template v-if="tab === 'subnets'"
          ><p v-if="exportStatus" class="notice" :class="exportStatus === 'exportError' ? 'danger' : 'ok'" role="status">
            {{ t(exportStatus) }}
          </p>
          <p v-if="split?.error" class="danger notice" role="alert">{{ split.error }}</p>
          <template v-if="split?.value"
            ><p class="notice muted">
              {{ t("subnetCount", { n: count(split.value.total) })
              }}<span v-if="split.value.total > 256"> · {{ t("limited") }}</span>
            </p>
            <div class="table-scroll">
              <table class="data">
                <thead>
                  <tr>
                    <th>CIDR</th>
                    <th>{{ t("first") }}</th>
                    <th>{{ t("last") }}</th>
                    <th>{{ t("usable") }}</th>
                  </tr>
                </thead>
                <tbody>
                  <tr v-for="row in split.value.rows" :key="row.cidr">
                    <td class="mono accent selectable">{{ row.cidr }}</td>
                    <td class="mono selectable">{{ ipv4(row.first) }}</td>
                    <td class="mono selectable">{{ ipv4(row.last) }}</td>
                    <td>{{ count(row.usable) }}</td>
                  </tr>
                </tbody>
              </table>
            </div></template
          ></template
        >
        <div v-else class="contain">
          <label for="cidr-query">{{ t("query") }}</label
          ><textarea
            id="cidr-query"
            v-model="query"
            class="input mono"
            maxlength="16000"
            spellcheck="false"
            placeholder="192.168.10.12&#10;192.168.10.128/25&#10;10.0.0.0/8"
          />
          <p class="muted">{{ t("queryLimit") }}</p>
          <div v-if="!comparisons.length" class="empty">{{ t("queryEmpty") }}</div>
          <div v-for="(row, i) in comparisons" :key="i" class="comparison">
            <code class="selectable">{{ row.text }}</code
            ><span :class="row.error ? 'danger' : row.relation === 'outside' ? 'muted' : 'ok'">{{
              row.error || t(row.relation)
            }}</span>
          </div>
        </div>
      </section></template
    >
    <section v-else-if="!input.trim()" class="pane empty-state">
      <span>⌘</span>
      <h3>{{ t("empty") }}</h3>
      <p>{{ t("intro") }}</p>
      <button class="btn primary" @click="example('192.168.10.25/24')">{{ t("sample") }}</button>
    </section>
  </div>
</template>
<style scoped>
.cidr {
  padding-bottom: 4px;
}
.hero {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
}
.eyebrow {
  color: var(--accent);
  font-size: 10px;
  letter-spacing: 0.12em;
  font-weight: 700;
}
h2 {
  font-size: 22px;
  letter-spacing: -0.5px;
  margin: 3px 0;
}
.hero p,
p {
  margin: 4px 0;
  color: var(--muted);
  font-size: 12px;
}
.local {
  color: var(--ok);
  font-size: 11px;
  white-space: nowrap;
}
.input-card {
  padding: 16px;
  gap: 10px;
  flex-shrink: 0;
}
.input-card > label {
  font-size: 12px;
  font-weight: 600;
}
.input-row {
  display: flex;
  gap: 8px;
}
.address-input {
  font: 22px var(--mono);
  min-width: 0;
  flex: 1;
  padding: 12px !important;
  background: var(--soft) !important;
}
.mono {
  font-family: var(--mono);
}
.samples {
  display: flex;
  flex-wrap: wrap;
  gap: 6px;
}
.samples button {
  color: var(--accent);
  background: var(--accent-soft);
  padding: 3px 8px;
  border: 0;
  border-radius: 5px;
  font: 11px var(--mono);
}
.metrics {
  display: grid;
  grid-template-columns: 1.5fr 1fr 1fr 1fr;
  gap: 10px;
}
.metric {
  background: var(--panel);
  border: 1px solid var(--line);
  border-radius: var(--radius);
  padding: 12px;
  display: flex;
  flex-direction: column;
  gap: 6px;
}
.metric > span {
  color: var(--muted);
  font-size: 11px;
}
.metric strong {
  font-size: 18px;
  font-weight: 600;
  overflow-wrap: anywhere;
}
.metric:first-child strong {
  color: var(--accent);
  font-size: 16px;
}
.metric small {
  color: var(--muted);
  font-size: 11px;
  font-weight: 400;
}
.details {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  padding: 4px 14px;
  flex-shrink: 0;
}
.details > div {
  display: flex;
  flex-direction: column;
  gap: 4px;
  padding: 9px 0;
}
.details span {
  font-size: 11px;
  color: var(--muted);
}
.details code {
  font: 13px var(--mono);
}
.convention {
  padding: 0 2px;
  font-size: 11px;
}
.analysis {
  min-height: 290px;
  flex: 1;
}
.analysis-head {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 12px;
  padding: 10px 12px;
  border-bottom: 1px solid var(--line);
}
.analysis-head label {
  font-size: 12px;
  color: var(--muted);
}
.notice {
  padding: 8px 12px;
  margin: 0;
  font-size: 11px;
}
.table-scroll {
  overflow: auto;
  max-height: 380px;
}
table {
  width: 100%;
  border-collapse: collapse;
  font-size: 12px;
}
th {
  position: sticky;
  top: 0;
  background: var(--panel);
  color: var(--muted);
  font-size: 11px;
  text-align: left;
  font-weight: 500;
}
th,
td {
  padding: 8px 14px;
  border-bottom: 1px solid var(--line);
  white-space: nowrap;
}
.accent {
  color: var(--accent);
}
.contain {
  padding: 14px;
}
.contain > label {
  display: block;
  font-size: 12px;
  margin-bottom: 8px;
}
.contain textarea {
  display: block;
  width: 100%;
  height: 95px;
  resize: vertical;
  background: var(--soft);
  border: 1px solid var(--line);
  border-radius: 6px;
  padding: 10px;
  color: var(--text);
}
.contain p {
  font-size: 11px;
}
.comparison {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  border-bottom: 1px solid var(--line);
  padding: 9px 0;
  font-size: 12px;
}
.comparison code {
  overflow-wrap: anywhere;
  min-width: 0;
}
.comparison span {
  flex-shrink: 0;
}
.empty {
  padding: 28px;
  text-align: center;
  color: var(--muted);
}
.empty-state {
  min-height: 260px;
  align-items: center;
  justify-content: center;
  gap: 8px;
  text-align: center;
}
.empty-state > span {
  font-size: 36px;
  color: var(--accent);
}
.empty-state h3 {
  margin: 0;
}
@media (max-width: 850px) {
  .metrics {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }
  .details {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }
  .address-input {
    font-size: 17px;
  }
  .local {
    display: none;
  }
}
@media (max-width: 500px) {
  .details {
    grid-template-columns: 1fr;
  }
  .metric strong {
    font-size: 16px;
  }
}
</style>
