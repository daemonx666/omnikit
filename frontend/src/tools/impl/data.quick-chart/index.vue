<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from "vue";
import { saveFile } from "../../toolkit/file";
import { useToolI18n } from "../../toolkit/i18n";
import { usePersisted } from "../../toolkit/persisted";
import { takePendingInput } from "../../../stores/handoff";
import messages from "./messages";
import { analyze, defaultSelection, detectHeader, parseTable } from "./table";
import { CHART_KINDS, buildConfig, isCircular, valueLabelsPlugin, type ChartKind, type ChartSpec } from "./chart";

const ID = "data.quick-chart";
const { t } = useToolI18n(messages);

const input = ref(takePendingInput(ID) ?? "");
const kind = usePersisted<ChartKind>(ID, "kind", "bar");
const legend = usePersisted(ID, "legend", true);
const dataLabels = usePersisted(ID, "dataLabels", false);
const bg = usePersisted<"white" | "transparent">(ID, "bg", "white");
const title = ref("");
const header = ref(false);
const labelCol = ref(0);
const valueCols = ref<number[]>([]);
const note = ref("");
const failed = ref(false);

const parsed = computed(() => parseTable(input.value));
watch(
  () => input.value,
  () => {
    header.value = detectHeader(parsed.value.rows);
  },
  { immediate: true },
);
const analysis = computed(() => analyze(parsed.value.rows, header.value));
watch(
  analysis,
  (a) => {
    const d = defaultSelection(a);
    labelCol.value = d.label;
    valueCols.value = d.values;
  },
  { immediate: true },
);
const colName = (i: number) => {
  const c = analysis.value.columns[i];
  return header.value && c ? c.name : t("columnN", { n: i + 1 });
};
const numericCols = computed(() => analysis.value.columns.map((c, i) => (c.numeric ? i : -1)).filter((i) => i >= 0));

const delimiterName = computed(() => {
  const d = parsed.value.delimiter;
  return d === "\t" ? t("delTab") : d === "," ? t("delComma") : d === ";" ? t("delSemicolon") : d === "|" ? t("delPipe") : t("delUnknown");
});
const summary = computed(() =>
  parsed.value.rows.length
    ? t("detected", { rows: analysis.value.rowCount, cols: analysis.value.columns.length, delimiter: delimiterName.value })
    : "",
);

const spec = computed<ChartSpec | null>(() => {
  const a = analysis.value;
  const cols = valueCols.value.filter((i) => a.columns[i]);
  if (!a.columns.length || !cols.length || !a.columns[labelCol.value]) return null;
  return {
    kind: kind.value,
    labels: a.columns[labelCol.value].text,
    series: cols.map((i) => ({ name: colName(i), values: a.columns[i].values })),
    title: title.value,
    legend: legend.value,
    dataLabels: dataLabels.value,
  };
});

function toggleValue(i: number) {
  const s = new Set(valueCols.value);
  if (s.has(i)) s.delete(i);
  else s.add(i);
  valueCols.value = [...s].sort((x, y) => x - y);
}

// ---- chart.js (lazy) ----
const canvas = ref<HTMLCanvasElement | null>(null);
let chart: { destroy(): void } | null = null;
let registered = false;
let token = 0;
let observer: MutationObserver | undefined;

const cssVar = (n: string) => getComputedStyle(document.documentElement).getPropertyValue(n).trim() || "#888";
const liveTheme = () => ({ text: cssVar("--text"), grid: cssVar("--line") });
const EXPORT_THEME = { text: "#1d1d1b", grid: "#d9d9d4" };

async function loadChartJs() {
  const mod = await import("chart.js");
  if (!registered) {
    mod.Chart.register(...mod.registerables);
    registered = true;
  }
  return mod.Chart;
}

function makeConfig(s: ChartSpec, theme: { text: string; grid: string }) {
  const { __valueLabels, __stacked, __horizontal, ...cfg } = buildConfig(s, theme);
  return { ...cfg, plugins: __valueLabels ? [valueLabelsPlugin(theme.text, __stacked, __horizontal)] : [] };
}

async function render() {
  const my = ++token;
  await nextTick();
  chart?.destroy();
  chart = null;
  const s = spec.value;
  if (!s || !canvas.value) return;
  try {
    const Chart = await loadChartJs();
    if (my !== token) return;
    chart = new Chart(canvas.value, makeConfig(s, liveTheme()) as never);
    failed.value = false;
  } catch {
    failed.value = true;
  }
}
watch([spec], render, { deep: true });
onMounted(() => {
  render();
  observer = new MutationObserver(render);
  observer.observe(document.documentElement, { attributes: true, attributeFilter: ["data-theme"] });
});
onBeforeUnmount(() => {
  token++;
  observer?.disconnect();
  chart?.destroy();
});

async function exportPng() {
  const s = spec.value;
  if (!s || !canvas.value) return;
  try {
    const Chart = await loadChartJs();
    const W = 1200;
    const H = Math.max(300, Math.round((W * canvas.value.clientHeight) / Math.max(1, canvas.value.clientWidth)));
    const off = document.createElement("canvas");
    off.width = W;
    off.height = H;
    const cfg = makeConfig(s, EXPORT_THEME) as any;
    cfg.options = { ...cfg.options, responsive: false, devicePixelRatio: 1 };
    const c = new Chart(off, cfg);
    const out = document.createElement("canvas");
    out.width = W;
    out.height = H;
    const ctx = out.getContext("2d")!;
    if (bg.value === "white") {
      ctx.fillStyle = "#ffffff";
      ctx.fillRect(0, 0, W, H);
    }
    ctx.drawImage(off, 0, 0);
    c.destroy();
    const blob = await new Promise<Blob>((res, rej) => out.toBlob((b) => (b ? res(b) : rej(new Error("toBlob"))), "image/png"));
    const p = await saveFile("chart.png", blob);
    note.value = p ? t("saved", { path: p }) : "";
  } catch (e) {
    note.value = t("exportFailed", { message: e instanceof Error ? e.message : String(e) });
  }
}

const KIND_LABEL: Record<ChartKind, "bar" | "barH" | "stacked" | "line" | "area" | "pie" | "doughnut"> = {
  bar: "bar", barH: "barH", stacked: "stacked", line: "line", area: "area", pie: "pie", doughnut: "doughnut",
};
</script>

<template>
  <div class="qc">
    <div class="pane left">
      <div class="pane-head">
        <span>{{ t("data") }}</span>
        <span class="spacer"></span>
        <button class="btn" @click="input = t('sampleData')">{{ t("sample") }}</button>
        <button class="btn" :disabled="!input" @click="input = ''">{{ t("clear") }}</button>
      </div>
      <textarea v-model="input" class="input src mono" spellcheck="false" :placeholder="t('placeholder')"></textarea>
      <div class="ctl">
        <template v-if="analysis.columns.length">
          <span class="hint">{{ summary }}</span>
          <label class="check"><input v-model="header" type="checkbox" /> {{ t("header") }}</label>
          <div class="field">
            <label>{{ t("labelCol") }}</label>
            <select v-model.number="labelCol">
              <option v-for="(_, i) in analysis.columns" :key="i" :value="i">{{ colName(i) }}</option>
            </select>
          </div>
          <div class="field">
            <span class="label">{{ t("valueCols") }}</span>
            <div v-if="numericCols.length" class="vals">
              <label v-for="i in numericCols" :key="i" class="check">
                <input type="checkbox" :checked="valueCols.includes(i)" :disabled="i === labelCol" @change="toggleValue(i)" />
                {{ colName(i) }}
              </label>
            </div>
            <span v-else class="danger">{{ t("noNumeric") }}</span>
          </div>
        </template>
      </div>
    </div>
    <div class="pane right">
      <div class="pane-head opts">
        <select v-model="kind" :aria-label="t('type')">
          <option v-for="k in CHART_KINDS" :key="k" :value="k">{{ t(KIND_LABEL[k]) }}</option>
        </select>
        <input v-model="title" type="text" class="ttl" :placeholder="t('titlePlaceholder')" />
        <label class="check"><input v-model="legend" type="checkbox" /> {{ t("legend") }}</label>
        <label class="check"><input v-model="dataLabels" type="checkbox" /> {{ t("dataLabels") }}</label>
        <span class="spacer"></span>
        <select v-model="bg">
          <option value="white">{{ t("bgWhite") }}</option>
          <option value="transparent">{{ t("bgTransparent") }}</option>
        </select>
        <button class="btn primary" :disabled="!spec" @click="exportPng">{{ t("export") }}</button>
      </div>
      <div class="stage">
        <div v-show="spec" class="cv"><canvas ref="canvas"></canvas></div>
        <div v-if="!spec" class="empty muted">{{ t("empty") }}</div>
        <div v-if="failed" class="empty danger">{{ t("loadFailed") }}</div>
      </div>
      <div class="foot hint">
        <span v-if="isCircular(kind)">{{ t("pieNote") }} </span>
        <span>{{ t("exportNote") }}</span>
        <span v-if="note" class="ok"> {{ note }}</span>
      </div>
    </div>
  </div>
</template>

<style scoped>
.qc {
  flex: 1;
  min-height: 0;
  display: grid;
  grid-template-columns: 320px minmax(0, 1fr);
  gap: 12px;
}
.left {
  overflow: hidden;
}
.src {
  flex: 1;
  min-height: 120px;
  border: 0;
  border-bottom: 1px solid var(--line);
  border-radius: 0;
  resize: none;
  padding: 8px 12px;
  background: transparent;
  font-size: 12px;
  white-space: pre;
}
.ctl {
  padding: 10px 12px 0;
  max-height: 55%;
  overflow: auto;
}
.vals {
  display: flex;
  flex-direction: column;
  gap: 3px;
  max-height: 110px;
  overflow: auto;
}
.opts {
  flex-wrap: wrap;
  color: var(--text);
}
.ttl {
  width: 160px;
}
.stage {
  flex: 1;
  min-height: 0;
  position: relative;
  padding: 10px;
}
.cv {
  position: absolute;
  inset: 10px;
}
.empty {
  position: absolute;
  inset: 0;
  display: flex;
  align-items: center;
  justify-content: center;
}
.foot {
  padding: 4px 12px 8px;
}
</style>
