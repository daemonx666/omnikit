<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref } from "vue";
import { locale } from "../../i18n/i18n";
import { call } from "./api";
interface Sample {
  time: string;
  cpu: number;
  memory: number;
  disk: number;
  download: number;
  upload: number;
  errors: string[];
}
interface Snapshot {
  current: Sample;
  history: Sample[];
}
const data = ref<Snapshot>();
const error = ref("");
let timer: ReturnType<typeof setInterval> | undefined;
const zh = () => locale.value === "zh-CN";
async function refresh() {
  try {
    data.value = await call<Snapshot>("System");
    error.value = "";
  } catch (e) {
    error.value = String(e);
  }
}
const points = computed(() => {
  const list = data.value?.history ?? [];
  return list
    .map((v, i) => `${list.length < 2 ? 0 : (i * 280) / (list.length - 1)},${50 - Math.max(0, Math.min(100, v.cpu)) * 0.5}`)
    .join(" ");
});
function pct(n?: number) {
  return n == null || n < 0 ? "—" : `${n.toFixed(1)}%`;
}
function rate(n?: number) {
  return n == null || n < 0 ? "—" : n >= 1048576 ? `${(n / 1048576).toFixed(1)} MB/s` : `${(n / 1024).toFixed(0)} KB/s`;
}
onMounted(() => {
  void refresh();
  timer = setInterval(refresh, 3000);
});
onUnmounted(() => {
  if (timer) clearInterval(timer);
});
</script>
<template>
  <section class="monitor">
    <header>
      <strong>{{ zh() ? "系统监控" : "System monitor" }}</strong
      ><small>{{ zh() ? "每 3 秒更新" : "Updates every 3 seconds" }}</small>
    </header>
    <div class="metrics">
      <div>
        <small>CPU</small><b>{{ pct(data?.current.cpu) }}</b>
      </div>
      <div>
        <small>{{ zh() ? "内存" : "Memory" }}</small
        ><b>{{ pct(data?.current.memory) }}</b>
      </div>
      <div>
        <small>{{ zh() ? "磁盘" : "Disk" }}</small
        ><b>{{ pct(data?.current.disk) }}</b>
      </div>
    </div>
    <div class="chart">
      <small>{{ zh() ? "CPU 趋势" : "CPU trend" }}</small
      ><svg viewBox="0 0 280 50" preserveAspectRatio="none" role="img" :aria-label="zh() ? 'CPU 使用率趋势' : 'CPU usage trend'">
        <polyline :points="points" fill="none" stroke="currentColor" stroke-width="2" vector-effect="non-scaling-stroke" />
      </svg>
    </div>
    <div class="network">
      <span>↓ {{ rate(data?.current.download) }}</span
      ><span>↑ {{ rate(data?.current.upload) }}</span>
    </div>
    <p v-if="error || data?.current.errors.length" class="error">{{ error || data?.current.errors.join("; ") }}</p>
  </section>
</template>
<style scoped>
.monitor {
  box-sizing: border-box;
  min-width: 0;
  padding: 14px;
  background: var(--panel);
  color: var(--text);
  font-size: 12px;
}
header {
  display: flex;
  justify-content: space-between;
  align-items: center;
}
header strong {
  font-size: 14px;
}
small {
  color: var(--muted);
}
.metrics {
  display: grid;
  grid-template-columns: repeat(3, 1fr);
  gap: 8px;
  margin: 14px 0;
}
.metrics div {
  display: flex;
  flex-direction: column;
  gap: 5px;
  padding: 10px;
  border: 1px solid var(--line);
  border-radius: 8px;
}
.metrics b {
  font-size: 18px;
}
.chart {
  padding: 9px 10px;
  border: 1px solid var(--line);
  border-radius: 8px;
}
svg {
  display: block;
  width: 100%;
  height: 50px;
  color: var(--accent);
  margin-top: 6px;
}
.network {
  display: flex;
  justify-content: space-between;
  margin-top: 12px;
  color: var(--muted);
}
.error {
  color: var(--danger);
  overflow-wrap: anywhere;
}
</style>
