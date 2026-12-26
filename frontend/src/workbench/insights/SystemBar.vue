<script setup lang="ts">
import { ref, computed, onMounted, onUnmounted } from "vue";
import { call } from "./api";
import { lang } from "../store";
import { isInApp } from "../../stores/settings";
import Icon from "../Icon.vue";
type Sample = {
  time: string;
  cpu: number;
  memory: number;
  disk: number;
  diskFree: number;
  memoryTotal: number;
  download: number;
  upload: number;
  errors: string[];
};
const open = ref(false),
  box = ref<HTMLElement>(),
  error = ref(""),
  data = ref<{ current: Sample; history: Sample[] }>();
const c = computed(() => data.value?.current);
const pct = (v?: number) => (v == null || v < 0 ? "—" : v.toFixed(0) + "%");
const bytes = (b?: number) => (b == null ? "—" : (b / 1073741824).toFixed(1) + " GB");
const speed = (b?: number) =>
  b == null || b < 0 ? "—" : b >= 1048576 ? (b / 1048576).toFixed(1) + " MB/s" : (b / 1024).toFixed(0) + " KB/s";
function points(k: "cpu" | "memory") {
  const items = (data.value?.history || []).slice(-20);
  return items
    .map((x, i) => `${(i * 50) / Math.max(items.length - 1, 1)},${14 - Math.min(100, Math.max(0, x[k])) * 0.13}`)
    .join(" ");
}
let timer: ReturnType<typeof setInterval> | undefined,
  busy = false;
async function refresh() {
  if (!isInApp() || document.hidden || busy) return;
  busy = true;
  try {
    data.value = await call("System");
    error.value = "";
  } catch (e) {
    error.value = String(e);
  } finally {
    busy = false;
  }
}
function outside(e: MouseEvent) {
  if (box.value && !box.value.contains(e.target as Node)) open.value = false;
}
onMounted(() => {
  void refresh();
  timer = setInterval(refresh, 3000);
  window.addEventListener("mousedown", outside);
  document.addEventListener("visibilitychange", refresh);
});
onUnmounted(() => {
  clearInterval(timer);
  window.removeEventListener("mousedown", outside);
  document.removeEventListener("visibilitychange", refresh);
});
</script>
<template>
  <div ref="box" class="system" @keydown.esc="open = false">
    <button class="bar" :aria-expanded="open" @click="open = !open">
      <span v-for="k in ['cpu', 'memory'] as const" :key="k"
        ><Icon :name="k === 'cpu' ? 'cpu' : 'memory-stick'" :size="14" />{{ k === "cpu" ? "CPU" : lang("内存", "RAM") }}
        {{ pct(c?.[k]) }}
        <svg width="42" height="15" viewBox="0 0 50 15" aria-hidden="true">
          <polyline
            :points="points(k)"
            :stroke="k === 'cpu' ? '#4679e7' : '#19a589'"
            stroke-width="1.55"
            stroke-linejoin="round"
            fill="none"
          />
        </svg>
      </span>
      <span><Icon name="hard-drive" :size="14" />{{ bytes(c?.diskFree) }} {{ lang("可用", "free") }}</span>
      <span>↓ {{ speed(c?.download) }} ↑ {{ speed(c?.upload) }}</span>
    </button>
    <section v-if="open" class="pop">
      <div class="wb-between">
        <b>{{ lang("系统概览", "System overview") }}</b
        ><button class="wb-iconbtn" @click="open = false" :aria-label="lang('关闭', 'Close')"><Icon name="x" :size="15" /></button>
      </div>
      <div class="stats">
        <div v-for="k in ['cpu', 'memory', 'disk'] as const" :key="k">
          <small>{{ k === "cpu" ? "CPU" : k === "memory" ? lang("内存", "Memory") : lang("磁盘", "Disk") }}</small>
          <b>{{ pct(c?.[k]) }}</b>
          <progress max="100" :value="Math.max(0, c?.[k] ?? 0)" />
        </div>
      </div>
      <div class="wb-between">
        <span>{{ lang("总内存", "RAM") }}　{{ bytes(c?.memoryTotal) }}</span
        ><span>{{ lang("可用空间", "Disk free") }}　{{ bytes(c?.diskFree) }}</span>
      </div>
      <div class="wb-between">
        <span>↓ {{ speed(c?.download) }}</span
        ><span>↑ {{ speed(c?.upload) }}</span>
      </div>
      <p v-if="error || c?.errors?.length" class="danger">{{ error || c?.errors.join(" · ") }}</p>
      <small v-else>{{
        isInApp()
          ? lang("每 3 秒更新", "Refreshes every 3 seconds")
          : lang("仅桌面版提供设备指标", "Device metrics require the desktop app")
      }}</small>
    </section>
  </div>
</template>
<style scoped>
.system {
  min-width: 0;
  position: relative;
}
.bar,
.bar span {
  display: flex;
  align-items: center;
  white-space: nowrap;
}
.bar {
  min-width: 0;
  padding: 0;
  max-width: 100%;
  border: 0;
  background: none;
  color: var(--muted);
  gap: 14px;
  font-size: 11.5px;
  height: 30px;
  overflow: hidden;
}
.bar span {
  gap: 6px;
}
.bar span + span {
  border-left: 1px solid var(--line);
  padding-left: 13px;
}
.bar:hover {
  color: var(--accent);
}
.pop {
  position: absolute;
  bottom: 36px;
  left: 0;
  display: grid;
  gap: 14px;
  width: min(400px, 80vw);
  border: 1px solid var(--line);
  background: var(--panel);
  color: var(--text);
  box-shadow: 0 8px 32px #162c4822;
  padding: 16px 19px;
  border-radius: 14px;
  font-size: 13px;
  z-index: 9;
}
.pop small {
  color: var(--muted);
}
.stats {
  display: grid;
  grid-template-columns: repeat(3, 1fr);
  gap: 18px;
}
.stats b {
  display: block;
  font-size: 23px;
}
.stats progress {
  width: 100%;
  height: 6px;
  accent-color: var(--accent);
}
@media (max-width: 1150px) {
  .bar svg:not(.wb-icon) {
    display: none;
  }
  .bar {
    gap: 9px;
  }
  .bar span + span {
    padding-left: 9px;
  }
}
</style>
