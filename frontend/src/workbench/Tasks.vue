<script setup lang="ts">
import { computed, ref } from "vue";
import { isInApp } from "../stores/settings";
import {
  lang,
  dayKey,
  today,
  clock,
  plusDays,
  tasks,
  parseTask,
  editEntry,
  entry,
  persist,
  say,
  errorText,
  agenda,
  hm,
  permissions,
  type Entry,
} from "./store";
import Icon from "./Icon.vue";
import TaskRow from "./TaskRow.vue";
const tab = ref("today"),
  section = ref(""),
  query = ref(""),
  quick = ref(""),
  saving = ref(false);
const upcoming = computed(() => dayKey(plusDays(clock.value, 7)));
const tabs = computed(() => [
  ["today", lang("今天", "Today")],
  ["next", lang("未来七天", "Next 7 days")],
  ["late", lang("逾期", "Overdue")],
  ["all", lang("全部", "All")],
  ["done", lang("已完成", "Completed")],
]);
const visible = (e: Entry) => {
  const date = e.dueAt ? dayKey(e.dueAt) : "";
  switch (tab.value) {
    case "today":
      return date === today.value;
    case "next":
      return !e.done && date > today.value && date <= upcoming.value;
    case "late":
      return !e.done && date && (date < today.value || (!e.data.allDay && e.dueAt < clock.value));
    case "done":
      return e.done;
    default:
      return true;
  }
};
const groups = computed(() => Array.from(new Set(tasks.value.map((t) => t.data.category).filter(Boolean))));
const daily = computed(() => tasks.value.filter((t) => t.dueAt && dayKey(t.dueAt) === today.value));
const done = computed(() => daily.value.filter((t) => t.done).length);
const list = computed(() =>
  tasks.value.filter(
    (e) =>
      visible(e) &&
      (!section.value || e.data.category === section.value) &&
      [e.title, e.body, e.data.tags, e.data.category].join(" ").toLowerCase().includes(query.value.trim().toLowerCase()),
  ),
);
const parsed = computed(() => parseTask(quick.value));
async function add() {
  if (!parsed.value.title || saving.value) return;
  saving.value = true;
  try {
    const p = parsed.value;
    const notificationsOff = p.remind && isInApp() && !(await permissions(true).catch(() => false));
    await persist(
      entry("task", p.title, {
        dueAt: p.dueAt,
        nextAt: p.remind ? p.dueAt : 0,
        data: { category: section.value || lang("工作", "Work"), priority: 0, repeat: "none", allDay: !p.remind, remind: p.remind },
      }),
    );
    tab.value = dayKey(p.dueAt) === today.value ? "today" : "all";
    quick.value = "";
    query.value = "";
    say(notificationsOff
      ? lang("待办已添加。系统通知未启用，提醒保留在应用内。", "Task added. System notifications are off; the reminder remains in the app.")
      : lang("待办已添加", "Task added"));
  } catch (e) {
    say(errorText(e));
  } finally {
    saving.value = false;
  }
}
</script>
<template>
  <section class="wb-page">
    <div class="wb-page-title">
      <h1>{{ lang("任务中心", "Tasks") }}</h1>
      <div class="wb-actions">
        <RouterLink class="btn" to="/workspace/focus"><Icon name="timer" :size="16" />{{ lang("专注", "Focus") }}</RouterLink
        ><button class="btn primary" @click="editEntry('task')">
          <Icon name="plus" :size="16" />{{ lang("添加待办", "New task") }}
        </button>
      </div>
    </div>
    <div class="wb-grid">
      <div class="wb-stack">
        <form class="card quick-add" @submit.prevent="add">
          <Icon name="plus" /><input
            class="wb-grow"
            v-model="quick"
            maxlength="200"
            :placeholder="lang('快速新建，如「明天下午3点项目评审」', 'Add a task, e.g. tomorrow 15:00 project review')"
          /><small v-if="quick.trim() && parsed.title !== quick.trim()"
            >{{ dayKey(parsed.dueAt) }} {{ parsed.remind ? hm(parsed.dueAt) : "" }}</small
          ><button class="wb-action" :disabled="saving || !parsed.title">{{ lang("添加", "Add") }} ↵</button>
        </form>
        <section class="card wb-panel">
          <div class="wb-tabs">
            <button v-for="[k, label] in tabs" :key="k" :class="{ active: tab === k }" @click="tab = k">{{ label }}</button>
          </div>
          <div class="wb-row filters">
            <input
              class="wb-grow"
              type="search"
              v-model="query"
              :placeholder="lang('搜索标题、备注或标签', 'Search tasks and tags')"
            /><select v-model="section" :aria-label="lang('分类', 'List')">
              <option value="">{{ lang("全部分类", "All lists") }}</option>
              <option v-for="name in groups" :key="name">{{ name }}</option>
            </select>
          </div>
          <TaskRow v-for="task in list" :key="task.id" :e="task" :dated="tab !== 'today'" />
          <div v-if="!list.length" class="wb-empty">
            <Icon name="circle-check-big" :size="26" />{{ lang("这里没有待办", "No tasks here") }}
          </div>
        </section>
      </div>
      <div class="wb-stack">
        <section class="card wb-panel wb-stack">
          <div class="wb-between">
            <h2>{{ lang("今日进度", "Today") }}</h2>
            <small>{{ done }} / {{ daily.length }}</small>
          </div>
          <progress :value="done" :max="daily.length || 1" />
          <div v-for="t in daily.filter((t) => t.data.priority && !t.done).slice(0, 4)" :key="t.id" class="wb-between">
            <button class="wb-clip" @click="editEntry('task', t)">{{ t.title }}</button><small>{{ hm(t.dueAt) }}</small>
          </div>
          <RouterLink to="/workspace/summary">{{ lang("查看今日简报", "Open daily brief") }} →</RouterLink>
        </section>
        <section class="card wb-panel wb-stack">
          <div class="wb-between">
            <h2>{{ lang("今日日程", "Agenda") }}</h2>
            <RouterLink to="/workspace/calendar"><Icon name="calendar-days" /></RouterLink>
          </div>
          <button v-for="e in agenda" :key="e.id" class="wb-row" @click="editEntry('event', e)">
            <small>{{ hm(e.dueAt) }}</small
            ><span class="wb-clip">{{ e.title }}</span>
          </button>
          <button class="wb-action" @click="editEntry('event')">＋ {{ lang("新建日程", "Add event") }}</button>
        </section>
      </div>
    </div>
  </section>
</template>
<style scoped>
.quick-add {
  display: flex;
  gap: 8px;
  align-items: center;
  padding: 8px 15px;
  color: var(--muted);
}
.quick-add input {
  border: none;
  box-shadow: none;
}
.quick-add small {
  white-space: nowrap;
}
.filters {
  margin: 15px 0 8px;
}
.filters select {
  max-width: 38%;
}
progress {
  width: 100%;
  height: 8px;
  accent-color: var(--accent);
}
</style>
