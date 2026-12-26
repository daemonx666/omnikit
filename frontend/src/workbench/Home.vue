<script setup lang="ts">
import { computed, ref } from "vue";

import Launchpad from "./tools/Launchpad.vue";
import SmartBar from "./tools/SmartBar.vue";

import { entry, parseTask, persist, errorText, say, permissions } from "./store";
import { locale } from "../i18n/i18n";
import { isInApp } from "../stores/settings";
import { def, prefs, pathFor } from "./preferences";
import { agenda, tasks, lang, dayKey, hm, today, editEntry, clock, openReview, byKind, reviews, when, ready } from "./store";
import Panorama from "./Panorama.vue";
import Icon from "./Icon.vue";
import TaskRow from "./TaskRow.vue";
import Resume from "./Resume.vue";
import Brief from "./Brief.vue";
import Weather from "./insights/Weather.vue";
import AIServiceCard from "./ai/AIServiceCard.vue";
import FocusCard from "./wellness/FocusCard.vue";
import HabitsCard from "./wellness/HabitsCard.vue";

const daily = computed(() =>
  tasks.value.filter((t) => t.dueAt && (dayKey(t.dueAt) === today.value || (!t.done && dayKey(t.dueAt) < today.value))),
);
const done = computed(() => daily.value.filter((e) => e.done).length);
const name = computed(() => prefs.name.trim());
const greeting = computed(() => {
  const h = new Date(clock.value).getHours();
  return h < 6
    ? lang("夜深了", "Good evening")
    : h < 11
      ? lang("早上好", "Good morning")
      : h < 14
        ? lang("中午好", "Good afternoon")
        : h < 18
          ? lang("下午好", "Good afternoon")
          : lang("晚上好", "Good evening");
});

const bookIndex = ref(0);
const book = computed(() => reviews.value[bookIndex.value % reviews.value.length]);
const upNext = computed(
  () =>
    byKind("note")
      .filter((t) => t.dueAt > clock.value)
      .sort((a, b) => a.dueAt - b.dueAt)[0],
);
const input = ref("");
const saving = ref(false);
const parsed = computed(() => parseTask(input.value));
async function addTask() {
  const p = parsed.value;
  if (!p.title || saving.value || !ready.value) return;
  saving.value = true;
  try {
    const notificationsOff = p.remind && isInApp() && !(await permissions(true).catch(() => false));
    await persist(
      entry("task", p.title, {
        dueAt: p.dueAt,
        nextAt: p.remind ? p.dueAt : 0,
        data: { remind: p.remind, allDay: !p.remind, category: lang("工作", "Work"), repeat: "none", priority: 0 },
      }),
    );
    input.value = "";
    say(notificationsOff
      ? lang("待办已添加。系统通知未启用，提醒保留在应用内。", "Task added. System notifications are off; the reminder remains in the app.")
      : lang("待办已添加", "Task added"));
  } catch (e) {
    say(errorText(e));
  } finally {
    saving.value = false;
  }
}
const destinations: Record<string, string> = { todo: "tasks", review: "notes", schedule: "calendar", quick: "tools" };
const url = (k: string) => pathFor(destinations[k] || k);
const layout = computed(() => {
  let pending = false;
  const full = (k: string) => !k || k === "quick" || k === "services" || prefs.wide.includes(k);
  return prefs.layout.map((k, i) => {
    const wide = full(k) || (!pending && full(prefs.layout[i + 1]));
    pending = wide ? false : !pending;
    return { k, wide };
  });
});
const focusInput = ref<HTMLInputElement>();
const dayLabel = computed(() =>
  new Intl.DateTimeFormat(locale.value, { month: "long", day: "numeric" }).format(clock.value),
);
const weekday = computed(() => new Intl.DateTimeFormat(locale.value, { weekday: "long" }).format(clock.value));
</script>
<template>
  <div class="home">
    <header class="hero" :class="{ quiet: !prefs.artwork }">
      <Panorama v-if="prefs.artwork" />
      <div class="welcome">
        <h1 :title="greeting + (name ? lang('，', ', ') + name : '')">
          <span>{{ greeting }}</span><span v-if="name" class="personal">{{ lang("，", ", ") }}{{ name }}</span
          ><i aria-hidden="true" />
        </h1>
        <div class="date">
          <RouterLink to="/workspace/calendar"
            ><span>{{ dayLabel }}</span
            ><span>{{ weekday }}</span></RouterLink
          >
          <template v-if="prefs.weather"><i /><Weather /></template>
        </div>
      </div>
    </header>
    <div class="content">
      <SmartBar />
      <div class="dash">
        <template v-for="{ k, wide } in layout" :key="k">
          <AIServiceCard v-if="k === 'services'" class="wide" />
          <Launchpad v-else-if="k === 'quick'" />
          <section v-else class="block" :class="[{ wide }, k]">
            <div class="block-head">
              <h2>
                <RouterLink :to="url(k)"><Icon :name="def(k).icon" :size="17" />{{ def(k).label }}</RouterLink>
              </h2>
              <div v-if="k === 'todo' && daily.length" class="progress">
                <svg width="15" height="15" viewBox="0 0 20 20">
                  <circle cx="10" cy="10" r="8" fill="none" stroke="var(--line)" stroke-width="3" />
                  <circle
                    cx="10"
                    cy="10"
                    r="8"
                    pathLength="100"
                    stroke-linecap="round"
                    stroke="var(--accent)"
                    stroke-width="3"
                    fill="none"
                    :stroke-dasharray="(done ? (100 * done) / daily.length : 0) + ' 100'"
                  /></svg
                >{{ done }}/{{ daily.length }}
              </div>
              <span v-else-if="k === 'review' && reviews.length" class="wb-badge">{{ reviews.length }}</span>
              <div class="wb-grow" />
              <button
                v-if="k === 'todo' || k === 'schedule'"
                class="wb-iconbtn"
                :title="k === 'todo' ? lang('新建待办', 'Add task') : lang('新建日程', 'Add event')"
                @click="editEntry(k === 'todo' ? 'task' : 'event')"
              >
                <Icon name="plus" />
              </button>
              <RouterLink class="wb-iconbtn" :to="url(k)" :title="def(destinations[k] || k).label"
                ><Icon name="chevron-right" :size="17"
              /></RouterLink>
            </div>
            <div class="block-body">
              <template v-if="k === 'todo'">
                <TransitionGroup name="task" tag="div" class="task-list">
                  <TaskRow v-for="e in daily.slice(0, 4)" :key="e.id" :e="e" compact />
                </TransitionGroup>
                <form class="capture" @submit.prevent="addTask" @click="focusInput?.focus()">
                  <Icon name="plus" :size="16" />
                  <input
                    ref="focusInput"
                    v-model="input"
                    :disabled="saving || !ready"
                    :aria-label="lang('快速添加待办', 'Quick task')"
                    maxlength="140"
                    :placeholder="ready ? lang('添加待办', 'Add a task') : lang('正在读取工作台', 'Opening workspace')"
                    @keydown.enter="($event.isComposing || $event.keyCode === 229) && $event.preventDefault()"
                  />
                  <small v-if="input && parsed.title !== input.trim()">{{ when(parsed.dueAt) }}</small>
                  <button
                    class="wb-iconbtn"
                    type="submit"
                    :disabled="!parsed.title || saving || !ready"
                    :title="lang('添加待办', 'Add task')"
                  >
                    <Icon name="corner-down-left" :size="15" />
                  </button>
                </form>

                <div v-if="ready && !daily.length" class="empty-tasks">
                  <svg viewBox="0 0 112 64" width="102" height="58" fill="none" aria-hidden="true">
                    <g stroke="currentColor" stroke-width="1.3" stroke-linecap="round" stroke-linejoin="round">
                      <path d="M29 10l36 4c5 .5 6 2.4 5.4 7L66 53 21 48l4-34q.6-4.4 4-4Z" fill="var(--soft)" />
                      <g transform="rotate(-6 56 28)">
                        <rect x="31" y="11" width="51" height="40" rx="6" fill="var(--panel)" />
                        <path
                          d="M42 20l2.5 2.5L49 18M42 31l2.5 2.5L49 29M42 42l2.5 2.5L49 40"
                          stroke="var(--accent)"
                          stroke-width="2"
                        />
                        <path d="M55 21h18m-18 11h11m-11 11h16" />
                      </g>
                      <path d="m86 12 4-4m-2 9 7-2m-13-7 1-5M20 56h68" />
                    </g></svg
                  ><span>{{ lang("今天没有待办", "No tasks today") }}</span>
                </div>
              </template>
              <Resume v-else-if="k === 'resume'" compact />
              <template v-else-if="k === 'review'">
                <article class="reading">
                  <div class="book" aria-hidden="true">
                    <b>{{ book?.data.format === "book" ? book.title.slice(0, 6) : lang("读书笔记", "NOTES") }}</b><small>{{
                      book?.data.mode === "fixed" ? "READING" : "REVIEW"
                    }}</small>
                    <svg viewBox="0 0 100 130" preserveAspectRatio="none">
                      <path
                        v-for="j in 28"
                        :key="j"
                        :d="'M-8 ' + (51 + j * 1.6) + ' C32 ' + (113 + j) + ' 60 ' + (3 + j * 2) + ' 112 ' + (72 + j * 0.85)"
                        stroke="white"
                        :stroke-opacity="0.95 - j / 44"
                        stroke-width=".7"
                        fill="none"
                      />
                    </svg>
                  </div>
                  <div class="wb-grow">
                    <h3 class="wb-clip">{{ book?.title || upNext?.title || lang("收藏与回顾", "Read and remember") }}</h3>
                    <p>
                      {{
                        book?.data.question ||
                        book?.body ||
                        (upNext
                          ? lang("下次回顾", "Next review") + " · " + when(upNext.dueAt)
                          : lang(
                              "把书摘、笔记或文档加入复习计划，按自己的节奏回顾。",
                              "Save a passage or a note and set a review schedule.",
                            ))
                      }}
                    </p>
                    <div class="wb-between">
                      <button v-if="book" class="btn primary" @click="openReview(book)">
                        {{ lang("开始回顾", "Review") }}<Icon name="arrow-right" :size="14" />
                      </button>
                      <RouterLink v-else-if="upNext" class="wb-action" :to="'/workspace/notes?item=' + upNext.id"
                        >{{ lang("打开笔记", "Read note") }} →</RouterLink
                      >
                      <button v-else class="btn primary" @click="editEntry('note')">
                        <Icon name="plus" :size="14" />{{ lang("写笔记", "New note") }}
                      </button>
                      <div v-if="reviews.length > 1" class="cycle">
                        <button
                          class="wb-iconbtn"
                          :aria-label="lang('上一条', 'Previous')"
                          @click="bookIndex = (bookIndex + reviews.length - 1) % reviews.length"
                        >
                          <Icon name="chevron-left" :size="14" />
                        </button>
                        <small>{{ 1 + (bookIndex % reviews.length) }} / {{ reviews.length }}</small>
                        <button class="wb-iconbtn" :aria-label="lang('下一条', 'Next')" @click="bookIndex++">
                          <Icon name="chevron-right" :size="14" />
                        </button>
                      </div>
                    </div>
                  </div>
                </article>
              </template>
              <div v-else-if="k === 'schedule'" class="timeline">
                <button v-for="(e, i) in agenda.slice(0, 3)" :key="e.id" @click="editEntry('event', e)">
                  <time>{{ e.data.allDay ? lang("全天", "All day") : hm(e.dueAt) }}</time><i
                    :style="{ '--tone': ['var(--accent)', '#947962', '#458474'][i] }"
                  />
                  <span class="wb-grow wb-clip">{{ e.title }}</span><small v-if="!e.data.allDay && e.data.endAt > e.dueAt">{{
                    hm(e.data.endAt)
                  }}</small>
                </button>
                <div v-if="!agenda.length" class="wb-empty">
                  <Icon name="calendar-days" :size="25" />{{ lang("今天还没有日程", "No events today")
                  }}<button class="wb-action" @click="editEntry('event')">＋ {{ lang("添加日程", "Add event") }}</button>
                </div>
              </div>
              <Brief v-else-if="k === 'summary'" compact />
              <HabitsCard v-else-if="k === 'habits'" />
              <FocusCard v-else-if="k === 'focus'" />
            </div>
          </section>
        </template>
      </div>
    </div>
  </div>
</template>
<style scoped>
.home {
  --home-pad: clamp(32px, 4.4vw, 72px);
  --task-h: clamp(39px, 5.1vh, 52px);
  --in: 0px;
  --hh: 38px;
  width: 100%;
  margin-inline: auto;
  position: relative;
}
.hero {
  position: relative;
  height: clamp(146px, 14.5vw, 224px);
  isolation: isolate;
  display: flex;
  align-items: center;
}
.hero.quiet {
  height: clamp(111px, 14vh, 157px);
}
.hero :deep(.panorama) {
  top: -5%;
  bottom: -7%;
  mask-image: linear-gradient(180deg, transparent 3%, #000 21%, #000 77%, transparent 100%);
  z-index: -1;
}
.welcome,
.content {
  margin: 0 auto;
  width: 100%;
  max-width: 1440px;
  padding-inline: var(--home-pad);
}
.welcome {
  position: relative;
  z-index: 4;
  padding-bottom: 23px;
}
h1 {
  display: flex;
  align-items: baseline;
  color: var(--text);
  font-size: clamp(30px, 2.7vw, 44px);
  line-height: 1.3;
  letter-spacing: -0.045em;
  font-weight: 650;
  white-space: nowrap;
}
h1 i {
  flex: none;
  margin-left: 0.14em;
  align-self: flex-end;
  margin-bottom: 0.22em;
  background: var(--brand);
  border-radius: 50%;
  width: 0.17em;
  height: 0.17em;
}
.personal {
  font-weight: 650;
  max-width: 37%;
  overflow: hidden;
  text-overflow: ellipsis;
}
.date,
.date > a {
  display: flex;
  gap: 12px;
  align-items: center;
  color: var(--muted);
  font-size: 13px;
}
.date {
  margin-top: 12px;
}
.date > a {
  gap: 10px;
}
.date > a:hover {
  color: var(--accent);
}
.date i {
  width: 1px;
  height: 12px;
  background: var(--wb-edge);
}
.date :deep(.pop) {
  left: 0;
  right: auto;
  box-shadow: var(--shadow-float);
}
.hero:has(.weather .pop) {
  z-index: 6;
}
.content {
  margin-top: -24px;
  padding-bottom: 34px;
}
.dash {
  display: grid;
  grid-template-columns: minmax(0, 1.1fr) minmax(0, 1fr);
  gap: clamp(23px, 2vw, 36px) clamp(34px, 4.5vw, 78px);
  padding-top: clamp(24px, 2.25vw, 36px);
}
.wide {
  grid-column: 1/-1;
}
.block {
  min-width: 0;
}
.block-head,
.block-head h2,
.block-head a,
.progress,
.cycle,
.capture,
.empty-tasks {
  display: flex;
  align-items: center;
}
.block-head {
  gap: 8px;
  margin-bottom: 7px;
  min-height: 34px;
}
.block-head h2 {
  font-weight: 620;
  font-size: 15px;
}
.block-head a {
  gap: 9px;
  color: var(--text);
}
.block-head h2 .wb-icon {
  color: var(--muted);
}
.block-head a:hover,
.block-head h2 a:hover .wb-icon {
  color: var(--accent);
}
.block-head .wb-iconbtn {
  margin-right: -7px;
}
.progress,
.cycle {
  gap: 6px;
  color: var(--muted);
  font-size: 12px;
}
.progress svg {
  transform: rotate(-90deg);
}
.progress circle {
  transition: stroke-dasharray 0.36s var(--ease);
}
.task-list:empty {
  display: none;
}
.capture {
  gap: 9px;
  background: transparent;
  padding: 3px 5px 3px 0;
  color: var(--muted);
  min-height: 39px;
  cursor: text;
}
.capture input:not([type]) {
  background: none;
  border: none;
  box-shadow: none;
  outline: 0;
  min-width: 0;
  width: 0;
  flex: 1;
  font-size: 13px;
  padding: 5px 0;
  color: var(--text);
}
.capture input::placeholder {
  color: var(--muted);
}
.capture:focus-within {
  color: var(--accent);
  box-shadow: inset 0 -1px var(--accent);
}
.capture button:disabled {
  opacity: 0;
}
.capture small {
  white-space: nowrap;
}
.todo .block-body {
  display: flex;
  flex-direction: column;
  min-height: calc(3 * var(--task-h) + 38px);
}
.task-list:not(:empty) + .capture {
  border-top: 1px solid var(--line);
}
.empty-tasks {
  order: -1;
  justify-content: center;
  flex: 1;
  gap: 7px;
  flex-direction: column;
  font-size: 12px;
  color: var(--muted);
  padding: 12px;
  background: var(--bg);
  border-radius: 13px;
}
.empty-tasks svg {
  color: color-mix(in srgb, var(--muted) 58%, var(--panel));
}
.home .dash :deep(.ai-strip) {
  min-height: 55px;
  background: var(--bg);
  border: 0;
  box-shadow: none;
  padding: 8px 17px;
}
.reading {
  display: flex;
  align-items: center;
  gap: 20px;
  min-height: 147px;
  background: var(--bg);
  padding: 16px 20px;
  border-radius: 13px;
}
.book {
  width: 78px;
  flex: none;
  height: 108px;
  background: linear-gradient(90deg, #3b342b, #64503c 5%, #403930 8%, #6f604b 100%);
  color: #fff6e0;
  box-shadow:
    1px 1px 0 #e3daca,
    3px 3px 0 #a79a82,
    4px 6px 11px #40361824;
  position: relative;
  border-radius: 2px 6px 6px 2px;
  padding: 15px 8px 5px 12px;
  font-size: 12px;
  overflow: hidden;
}
.book small {
  display: block;
  color: #eddcbf;
  font-size: 7px;
  letter-spacing: 0.18em;
  margin-top: 3px;
}
.book svg {
  position: absolute;
  inset: 0;
}
.reading p {
  font-size: 13px;
  color: var(--muted);
  line-height: 1.65;
  display: -webkit-box;
  -webkit-line-clamp: 2;
  -webkit-box-orient: vertical;
  overflow: hidden;
  margin: 5px 0 9px;
}
.reading .btn {
  min-height: 27px;
  font-size: 12px;
  padding: 4px 10px;
}
.timeline > button {
  display: flex;
  align-items: center;
  width: 100%;
  gap: 15px;
  min-height: 46px;
  text-align: left;
  font-size: 13px;
}
.timeline button > i {
  width: 3px;
  height: 22px;
  border-radius: 2px;
  background: var(--tone);
}
.timeline time {
  min-width: 44px;
  color: var(--muted);
}
.timeline .wb-empty {
  background: var(--bg);
  min-height: 147px;
  border-radius: 12px;
}
@media (prefers-reduced-motion: no-preference) {
  .task-enter-active,
  .task-move {
    transition:
      transform 0.27s var(--ease),
      opacity 0.18s;
  }
  .task-enter-from {
    opacity: 0;
    transform: translateY(-7px);
  }
}
@media (max-height: 700px) {
  .hero {
    height: 125px;
  }
  .hero.quiet {
    height: 94px;
  }
  .dash {
    padding-top: 19px;
    row-gap: 17px;
  }
  .date {
    margin-top: 6px;
  }
  .home {
    --task-h: 37px;
  }
}
@media (max-width: 1100px) {
  .home {
    --home-pad: 30px;
  }
  .hero {
    height: min(15vw, 150px);
  }
  .date {
    gap: 9px;
  }
  .reading {
    padding: 12px;
    gap: 12px;
  }
  .book {
    width: 66px;
    height: 99px;
  }
  .cycle small {
    display: none;
  }
}
@media (max-width: 849px) {
  .dash {
    grid-template-columns: minmax(0, 1fr);
  }
  .hero :deep(.panorama) {
    opacity: 0.65;
  }
}
</style>
