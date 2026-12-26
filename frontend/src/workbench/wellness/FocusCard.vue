<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref } from "vue";
import { dayKey, lang } from "../store";
import { currentFocus, duration, focusStats, pauseFocus, resumeFocus, startFocus, stopFocus } from "./wellness";
const now = ref(Date.now());
let timer: ReturnType<typeof setInterval>;
onMounted(() => {
  timer = setInterval(() => (now.value = Date.now()), 1000);
});
onUnmounted(() => clearInterval(timer));
const focus = computed(() => currentFocus());
const remaining = computed(() =>
  focus.value?.data.paused ? Number(focus.value.data.remainingMs) : Math.max(0, (focus.value?.dueAt || 0) - now.value),
);
const stats = computed(() => focusStats(dayKey(now.value)));
const error = ref("");
async function start() {
  try {
    await startFocus(25, "work");
  } catch (e) {
    error.value = String(e);
  }
}
</script>
<template>
  <div class="focus-card">
    <template v-if="focus"
      ><div class="clock">{{ duration(remaining) }}</div>
      <small
        >{{ focus.data.phase === "break" ? lang("休息", "Break") : lang("专注", "Focus") }} ·
        {{ focus.data.paused ? lang("已暂停", "Paused") : lang("进行中", "Running") }}</small
      >
      <div class="actions">
        <button class="btn" @click="focus.data.paused ? resumeFocus(focus) : pauseFocus(focus)">
          {{ focus.data.paused ? lang("继续", "Resume") : lang("暂停", "Pause") }}</button
        ><button class="btn" @click="stopFocus(focus)">{{ lang("终止", "Stop") }}</button>
      </div></template
    ><template v-else
      ><div class="clock">
        {{ stats.count }} <small>{{ lang("次", "sessions") }}</small>
      </div>
      <small>{{ lang("今日完成", "Completed today") }} · {{ Math.round(stats.minutes) }} {{ lang("分钟", "min") }}</small>
      <div class="actions">
        <button class="btn primary" @click="start">{{ lang("开始 25 分钟", "Start 25 min") }}</button>
      </div></template
    >
    <p v-if="error">{{ error }}</p>
  </div>
</template>
<style scoped>
.focus-card {
  min-width: 0;
}
.clock {
  font-size: 25px;
  font-weight: 650;
  letter-spacing: 0.02em;
}
.clock small {
  font-size: 12px;
  font-weight: 400;
}
small {
  color: var(--muted);
}
.actions {
  display: flex;
  gap: 8px;
  margin-top: 10px;
}
p {
  color: var(--danger);
  font-size: 12px;
}
</style>
