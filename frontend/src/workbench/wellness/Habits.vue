<script setup lang="ts">
import { computed, ref } from "vue";
import { dayKey, editEntry, entry, lang, persist, records } from "../store";
import { checkHabit, habits, pauseHabit, preset, streak, toggleReminder } from "./wellness";
const date = ref(dayKey());
const list = computed(() => habits());
const healthType = ref("sleep");
const healthValue = ref("");
const healthBody = ref("");
const healthDate = ref(dayKey());
const error = ref("");
const busy = ref(false);
const logs = computed(() =>
  records.value
    .filter((e) => e.kind === "log" && !e.archived && e.data.action === "health")
    .sort((a, b) => b.createdAt - a.createdAt)
    .slice(0, 60),
);
const healthTrend = computed(() =>
  logs.value
    .filter(
      (e) => healthType.value !== "condition" && e.data.type === healthType.value && /^\d+(?:\.\d+)?$/.test(String(e.data.value)),
    )
    .slice(0, 7)
    .reverse(),
);
const previous = computed(() =>
  Array.from({ length: 14 }, (_, i) => {
    const d = new Date();
    d.setHours(12, 0, 0, 0);
    d.setDate(d.getDate() - (13 - i));
    return dayKey(+d);
  }),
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
async function addHealth() {
  if (!healthValue.value.trim()) return;
  await run(async () => {
    await persist(
      entry(
        "log",
        healthType.value === "sleep"
          ? lang("睡眠", "Sleep")
          : healthType.value === "exercise"
            ? lang("锻炼", "Exercise")
            : lang("身体状况", "Wellbeing"),
        {
          body: healthBody.value,
          data: { action: "health", type: healthType.value, value: healthValue.value.trim(), date: healthDate.value },
        },
      ),
    );
    healthValue.value = "";
    healthBody.value = "";
  });
}
</script>
<template>
  <section class="habits">
    <div class="toolbar">
      <button class="btn primary" @click="editEntry('habit')">{{ lang("新建习惯", "New habit") }}</button
      ><span>{{ lang("快捷添加：", "Quick add:") }}</span
      ><button class="btn" :disabled="busy" @click="run(() => preset(lang('喝水', 'Drink water')))">
        {{ lang("喝水", "Water") }}</button
      ><button class="btn" :disabled="busy" @click="run(() => preset(lang('起身', 'Stand up')))">{{ lang("起身", "Stand") }}</button
      ><button class="btn" :disabled="busy" @click="run(() => preset(lang('护眼', 'Rest eyes')))">
        {{ lang("护眼", "Eyes") }}
      </button>
    </div>
    <p v-if="error" class="error">{{ error }}</p>
    <div class="card section">
      <div class="head">
        <h2>{{ lang("我的习惯", "My habits") }}</h2>
        <label>{{ lang("打卡日期", "Check-in date") }} <input v-model="date" type="date" /></label>
      </div>
      <p v-if="!list.length" class="muted">
        {{ lang("添加习惯，按自己的节奏打卡。", "Add habits and check in at your own pace.") }}
      </p>
      <article v-for="e in list" :key="e.id" class="habit">
        <div class="info">
          <strong>{{ e.title }}</strong
          ><small
            >{{ lang("连续", "Streak") }} {{ streak(e.data.days || []) }} {{ lang("天", "days") }} · {{ lang("总打卡", "Total") }}
            {{ (e.data.days || []).length }} ·
            {{
              e.data.remind
                ? e.data.paused
                  ? lang("提醒已暂停", "Reminder paused")
                  : lang("提醒已开启", "Reminder on")
                : lang("提醒关闭", "Reminder off")
            }}</small
          ><small v-if="e.data.remind"
            >{{ e.data.time || `${e.data.interval} ${lang("分钟", "min")}` }} · {{ e.data.start }}–{{ e.data.end }} ·
            {{ e.data.pause }}–{{ e.data.resume }} ·
            {{ e.data.weekdays ? lang("工作日", "Weekdays") : lang("每天", "Daily") }}</small
          >
        </div>
        <div class="actions">
          <button class="btn" @click="run(() => checkHabit(e, date))">
            {{ (e.data.days || []).includes(date) ? lang("取消打卡", "Undo") : lang("打卡", "Check in") }}</button
          ><button class="btn" @click="run(() => toggleReminder(e))">
            {{ e.data.remind ? lang("关闭提醒", "Turn off") : lang("开启提醒", "Enable") }}</button
          ><button v-if="e.data.remind" class="btn" @click="run(() => pauseHabit(e))">
            {{ e.data.paused ? lang("恢复", "Resume") : lang("暂停", "Pause") }}</button
          ><button class="btn" @click="editEntry('habit', e)">{{ lang("设置", "Settings") }}</button>
        </div>
        <div class="trend" :aria-label="lang('近 14 天打卡', 'Last 14 days')">
          <span v-for="d in previous" :key="d" :title="d" :class="{ checked: (e.data.days || []).includes(d) }"></span>
        </div>
      </article>
    </div>
    <div class="card section">
      <div class="head">
        <h2>{{ lang("个人健康记录", "Personal wellbeing log") }}</h2>
      </div>
      <form class="health-form" @submit.prevent="addHealth">
        <select v-model="healthType">
          <option value="sleep">{{ lang("睡眠", "Sleep") }}</option>
          <option value="exercise">{{ lang("锻炼", "Exercise") }}</option>
          <option value="condition">{{ lang("身体状况", "Wellbeing") }}</option></select
        ><input v-model="healthDate" type="date" required /><input
          v-model="healthValue"
          required
          :placeholder="
            healthType === 'sleep'
              ? lang('睡眠时长（小时）', 'Sleep duration (hours)')
              : healthType === 'exercise'
                ? lang('锻炼时长（分钟）', 'Exercise duration (minutes)')
                : lang('身体状况', 'How you feel')
          "
        /><input v-model="healthBody" :placeholder="lang('备注（可选）', 'Note (optional)')" /><button
          class="btn primary"
          :disabled="busy"
        >
          {{ lang("保存", "Save") }}
        </button>
      </form>
      <small v-if="healthTrend.length">{{
        healthType === "sleep"
          ? lang("近期睡眠时长（小时）", "Recent sleep duration (hours)")
          : lang("近期锻炼时长（分钟）", "Recent exercise duration (minutes)")
      }}</small>
      <div v-if="healthTrend.length" class="health-trend">
        <div v-for="log in healthTrend" :key="log.id">
          <b>{{ log.data.value }}</b
          ><span
            :style="{
              height: `${Math.max(4, Math.round((Number(log.data.value) / Math.max(...healthTrend.map((x) => Number(x.data.value)), 1)) * 40))}px`,
            }"
          ></span
          ><small>{{ String(log.data.date).slice(5) }}</small>
        </div>
      </div>
      <div v-for="log in logs" :key="log.id" class="log">
        <time>{{ log.data.date }}</time
        ><strong>{{ log.title }}</strong
        ><span>{{ log.data.value }}</span
        ><small>{{ log.body }}</small>
      </div>
      <p v-if="!logs.length" class="muted">{{ lang("暂无健康记录", "No wellbeing entries yet") }}</p>
    </div>
  </section>
</template>
<style scoped>
.habits {
  min-width: 0;
  display: grid;
  gap: 14px;
}
.toolbar,
.head,
.actions,
.health-form {
  display: flex;
  align-items: center;
  gap: 8px;
  flex-wrap: wrap;
}
.toolbar span,
.muted,
small {
  font-size: 12px;
  color: var(--muted);
}
.section {
  padding: 16px;
}
.head {
  justify-content: space-between;
}
.head h2 {
  font-size: 16px;
  margin: 0;
}
.habit {
  display: grid;
  grid-template-columns: minmax(150px, 1fr) auto;
  gap: 10px;
  padding: 14px 0;
  border-bottom: 1px solid var(--line);
}
.info {
  display: flex;
  flex-direction: column;
  gap: 5px;
  min-width: 0;
}
.info strong {
  overflow-wrap: anywhere;
}
.trend {
  grid-column: 1/-1;
  display: flex;
  gap: 4px;
}
.trend span {
  width: 15px;
  height: 9px;
  background: var(--soft);
  border-radius: 3px;
}
.trend .checked {
  background: var(--accent);
}
.health-form {
  margin-top: 14px;
}
.health-form input:not([type="date"]) {
  min-width: 130px;
  flex: 1;
}
.health-trend {
  display: flex;
  gap: 12px;
  align-items: end;
  margin-top: 16px;
}
.health-trend div {
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: end;
  gap: 4px;
  font-size: 11px;
  min-width: 35px;
}
.health-trend span {
  width: 22px;
  background: var(--accent);
  border-radius: 4px 4px 0 0;
}
.log {
  display: flex;
  gap: 12px;
  align-items: baseline;
  flex-wrap: wrap;
  padding: 10px 0;
  border-bottom: 1px solid var(--line);
}
.log time,
.log small {
  color: var(--muted);
  font-size: 12px;
}
.error {
  color: var(--danger);
  white-space: pre-wrap;
}
@media (max-width: 650px) {
  .habit {
    grid-template-columns: 1fr;
  }
  .trend {
    grid-column: 1;
  }
}
</style>
