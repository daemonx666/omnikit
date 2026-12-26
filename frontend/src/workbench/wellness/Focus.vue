<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref } from "vue";
import { dayKey, lang, records, tasks } from "../store";
import { currentFocus, duration, focusStats, pauseFocus, resumeFocus, startFocus, stopFocus } from "./wellness";
const now = ref(Date.now());
let ticker: ReturnType<typeof setInterval>;
onMounted(() => {
  ticker = setInterval(() => (now.value = Date.now()), 1000);
});
onUnmounted(() => clearInterval(ticker));
const current = computed(() => currentFocus());
const remaining = computed(() =>
  current.value?.data.paused ? Number(current.value.data.remainingMs) : Math.max(0, (current.value?.dueAt || 0) - now.value),
);
const minutes = ref(25),
  breakMinutes = ref(5),
  task = ref(""),
  busy = ref(false),
  error = ref("");
const today = computed(() => focusStats(dayKey(now.value))),
  all = computed(() => focusStats());
const history = computed(() =>
  records.value
    .filter((e) => e.kind === "focus")
    .sort((a, b) => b.updatedAt - a.updatedAt)
    .slice(0, 60),
);
async function run(fn: () => Promise<unknown>) {
  busy.value = true;
  error.value = "";
  try {
    await fn();
  } catch (e) {
    error.value = String(e);
  } finally {
    busy.value = false;
  }
}
function taskName(id: string) {
  return records.value.find((e) => e.id === id)?.title || "";
}
</script>
<template>
  <section class="focus">
    <div class="card timer">
      <template v-if="current"
        ><p class="eyebrow">
          {{ current.data.phase === "break" ? lang("休息中", "Break") : lang("专注中", "Focus") }}
          <span v-if="current.data.paused">· {{ lang("已暂停", "Paused") }}</span>
        </p>
        <div class="display">{{ duration(remaining) }}</div>
        <p v-if="current.data.taskId" class="muted">{{ taskName(current.data.taskId) }}</p>
        <p v-if="!current.data.paused && remaining === 0" class="muted">
          {{ lang("等待完成状态同步", "Waiting for completion status") }}
        </p>
        <div class="actions">
          <button
            class="btn primary"
            :disabled="busy || (!current.data.paused && remaining === 0)"
            @click="run(() => (current!.data.paused ? resumeFocus(current!) : pauseFocus(current!)))"
          >
            {{ current.data.paused ? lang("继续", "Resume") : lang("暂停", "Pause") }}</button
          ><button class="btn" :disabled="busy" @click="run(() => stopFocus(current!))">
            {{ lang("终止计时", "Stop timer") }}
          </button>
        </div></template
      ><template v-else
        ><p class="eyebrow">{{ lang("准备好开始了吗？", "Ready to focus?") }}</p>
        <div class="display">{{ duration(minutes * 60000) }}</div>
        <div class="setup">
          <label
            >{{ lang("专注时长（分钟）", "Focus minutes") }}
            <input v-model.number="minutes" type="number" min="1" max="480" /></label
          ><label
            >{{ lang("关联任务（可选）", "Linked task (optional)") }}
            <select v-model="task">
              <option value="">{{ lang("不关联", "None") }}</option>
              <option v-for="t in tasks.filter((x) => !x.done)" :key="t.id" :value="t.id">{{ t.title }}</option>
            </select></label
          >
        </div>
        <div class="actions">
          <button class="btn primary" :disabled="busy" @click="run(() => startFocus(minutes, 'work', task))">
            {{ lang("开始专注", "Start focus") }}</button
          ><label
            >{{ lang("休息分钟", "Break minutes") }} <input v-model.number="breakMinutes" type="number" min="1" max="480" /></label
          ><button class="btn" :disabled="busy" @click="run(() => startFocus(breakMinutes, 'break'))">
            {{ lang("开始休息", "Start break") }}
          </button>
        </div></template
      >
      <p v-if="error" class="error">{{ error }}</p>
    </div>
    <div class="stats">
      <div class="card">
        <small>{{ lang("今日完成", "Completed today") }}</small
        ><strong
          >{{ today.count }} <small>{{ lang("次", "sessions") }}</small></strong
        ><span>{{ Math.round(today.minutes) }} {{ lang("分钟", "min") }}</span>
      </div>
      <div class="card">
        <small>{{ lang("累计完成", "All-time completed") }}</small
        ><strong
          >{{ all.count }} <small>{{ lang("次", "sessions") }}</small></strong
        ><span>{{ Math.round(all.minutes) }} {{ lang("分钟", "min") }}</span>
      </div>
    </div>
    <div class="card history">
      <h2>{{ lang("历史记录", "History") }}</h2>
      <p v-if="!history.length" class="muted">{{ lang("暂无计时记录", "No sessions yet") }}</p>
      <div v-for="e in history" :key="e.id" class="row">
        <span
          >{{ e.data.phase === "break" ? lang("休息", "Break") : lang("专注", "Focus")
          }}<small v-if="e.data.taskId"> · {{ taskName(e.data.taskId) }}</small></span
        ><span>{{ Math.round((Number(e.data.durationMs) || 0) / 60000) }} {{ lang("分钟", "min") }}</span
        ><small>{{
          e.done
            ? lang("已完成", "Completed")
            : e.data.stopped
              ? lang("已终止", "Stopped")
              : e.data.paused
                ? lang("已暂停", "Paused")
                : lang("进行中", "Running")
        }}</small
        ><time>{{ new Date(e.createdAt).toLocaleString() }}</time>
      </div>
    </div>
  </section>
</template>
<style scoped>
.focus {
  min-width: 0;
  display: grid;
  gap: 14px;
}
.timer {
  text-align: center;
  padding: 24px;
}
.eyebrow,
.muted,
small,
time {
  font-size: 12px;
  color: var(--muted);
}
.display {
  font-size: 48px;
  font-weight: 650;
  letter-spacing: 0.03em;
  margin: 10px 0;
}
.setup,
.actions {
  display: flex;
  gap: 10px;
  justify-content: center;
  align-items: center;
  flex-wrap: wrap;
}
.setup {
  margin-bottom: 14px;
}
label {
  font-size: 12px;
  color: var(--muted);
}
input {
  width: 66px;
}
.stats {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 14px;
}
.stats .card {
  display: flex;
  flex-direction: column;
  gap: 7px;
  padding: 16px;
}
.stats strong {
  font-size: 23px;
}
.stats span {
  color: var(--muted);
  font-size: 12px;
}
.history {
  padding: 16px;
}
.history h2 {
  font-size: 16px;
}
.row {
  display: flex;
  justify-content: space-between;
  gap: 10px;
  flex-wrap: wrap;
  border-top: 1px solid var(--line);
  padding: 10px 0;
  font-size: 13px;
}
.error {
  color: var(--danger);
}
@media (max-width: 500px) {
  .stats {
    grid-template-columns: 1fr;
  }
}
</style>
