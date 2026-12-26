<script setup lang="ts">
import { computed, ref } from "vue";
import { clock, editEntry, lang, dayKey, hm, today, finish, when, snooze, say, errorText, type Entry } from "./store";
import Icon from "./Icon.vue";
const props = defineProps<{ e: Entry; compact?: boolean; dated?: boolean }>();
const saving = ref(false);
const late = computed(
  () =>
    !props.e.done &&
    props.e.dueAt > 0 &&
    (props.e.data.allDay ? dayKey(props.e.dueAt) < today.value : props.e.dueAt < clock.value),
);
const category = computed(() => props.e.data.category || lang("个人", "Personal"));
const subs = computed(() => (Array.isArray(props.e.data.subtasks) ? props.e.data.subtasks : []));
const date = computed(() =>
  !props.e.dueAt
    ? ""
    : props.e.data.allDay
      ? dayKey(props.e.dueAt) === today.value
        ? lang("全天", "All day")
        : dayKey(props.e.dueAt).slice(5)
      : props.dated || dayKey(props.e.dueAt) !== today.value
        ? when(props.e.dueAt)
        : hm(props.e.dueAt),
);
async function toggle(skip = false) {
  if (saving.value) return;
  saving.value = true;
  try {
    await finish(props.e, skip);
  } catch (e) {
    say(errorText(e));
  } finally {
    saving.value = false;
  }
}
</script>
<template>
  <div class="task-row" :class="{ done: e.done, compact }">
    <button class="check" :disabled="saving" role="checkbox" :aria-checked="e.done" :aria-label="e.title" @click="toggle()">
      <Icon v-if="e.done" name="check" :size="13" />
    </button>
    <button class="name wb-grow" :title="e.title" @click="editEntry('task', e)">
      <i v-if="e.data.priority && !e.done" :class="{ red: e.data.priority > 1 }" />
      <span class="wb-clip">{{ e.title }}</span>
      <small v-if="subs.length">{{ subs.filter((s) => s.done).length }}/{{ subs.length }}</small>
      <Icon v-if="e.data.repeat && e.data.repeat !== 'none'" name="refresh-cw" :size="12" />
    </button>
    <span class="wb-badge wb-clip" :class="['生活', 'Personal'].includes(category) ? 'green' : 'blue'">{{ category }}</span>
    <time :class="{ danger: late }">{{ date }}</time>
    <template v-if="!compact && !e.done">
      <button
        v-if="e.data.repeat && e.data.repeat !== 'none'"
        class="wb-iconbtn"
        :title="lang('跳过本次', 'Skip occurrence')"
        @click="toggle(true)"
      >
        <Icon name="skip-forward" :size="15" />
      </button>
      <button class="wb-iconbtn" :title="lang('10 分钟后提醒', 'Remind in 10 min')" @click="snooze(e, 10)">
        <Icon name="clock-3" :size="16" />
      </button>
    </template>
  </div>
</template>
<style scoped>
.task-row {
  display: flex;
  align-items: center;
  min-height: 48px;
  gap: 10px;
  color: var(--wb-ink);
}
.task-row + .task-row {
  border-top: 1px solid var(--line);
}
.task-row.compact {
  height: var(--task-h, 43px);
  min-height: 0;
}
.name {
  display: flex;
  align-items: center;
  text-align: left;
  gap: 7px;
  align-self: stretch;
  min-width: 0;
}
.name i {
  width: 6px;
  height: 6px;
  border-radius: 50%;
  background: #eeb148;
  flex: none;
}
.name i.red {
  background: #dc5444;
}
.check {
  display: grid;
  place-items: center;
  width: 17px;
  height: 17px;
  flex: none;
  border-radius: 50%;
  border: 1.5px solid color-mix(in srgb, var(--muted) 58%, var(--line));
}
.check:hover {
  border-color: var(--accent);
  background: var(--accent-soft);
}
.done .check {
  background: var(--ok);
  border-color: var(--ok);
  color: var(--panel);
}
.done .name {
  color: var(--muted);
  text-decoration: line-through;
}
.done .wb-badge,
.done time {
  opacity: 0.68;
}
time {
  min-width: 39px;
  text-align: right;
  white-space: nowrap;
  font-size: 12px;
  color: var(--muted);
}
time.danger {
  color: var(--danger);
}
.wb-badge {
  max-width: 76px;
}
@media (max-width: 1020px) {
  .task-row {
    font-size: 13px;
    gap: 8px;
  }
  .task-row:not(.compact) .wb-badge {
    display: none;
  }
}
.task-row.compact {
  gap: 11px;
  font-size: 13.5px;
}
.task-row.compact .wb-badge {
  background: var(--bg);
  color: var(--muted);
  padding: 2px 7px;
  border: 1px solid var(--line);
  font-size: 11px;
}
.task-row .name:hover {
  color: var(--accent);
}
.task-row .check {
  transition:
    background-color 0.19s var(--ease),
    border-color 0.19s var(--ease),
    transform 0.19s var(--ease);
}
.task-row .check:hover {
  transform: scale(1.13);
}
.task-row .check:active {
  transform: scale(0.88);
}
.done .check :deep(svg) {
  stroke-width: 2.7;
  stroke-dasharray: 28;
  animation: trace 0.33s var(--ease);
}
@keyframes trace {
  from {
    stroke-dashoffset: 28;
  }
  to {
    stroke-dashoffset: 0;
  }
}
</style>
