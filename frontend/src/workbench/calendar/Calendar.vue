<script setup lang="ts">
import { computed, onMounted, ref } from "vue";
import { isInApp } from "../../stores/settings";
import { secureLoad, secureSave } from "../../tools/toolkit/secure";
import { Call } from "@wailsio/runtime";
import { records, entry, saveMany, editEntry, dayKey, lang } from "../store";
type CalendarEvent = { uid: string; title: string; body: string; start: number; end: number; allDay: boolean };
type CalendarResult = { events: CalendarEvent[]; warnings: string[] };
import { useConfirmation } from "../../components/confirmation";
import { saveFile } from "../../tools/toolkit/file";
const ask = useConfirmation();
const view = ref<"month" | "week" | "day">("month"),
  selected = ref(new Date()),
  busy = ref(false),
  message = ref(""),
  source = ref(""),
  details = ref(""),
  remember = ref(false),
  savedSource = ref(""),
  refreshedAt = ref(0);
const items = computed(() =>
  records.value.filter((r) => !r.archived && (r.kind === "event" || r.kind === "task") && r.dueAt > 0),
);
const days = computed(() => {
  const base = new Date(selected.value);
  base.setHours(0, 0, 0, 0);
  if (view.value === "month") {
    base.setDate(1);
    base.setDate(base.getDate() - ((base.getDay() + 6) % 7));
  } else if (view.value === "week") base.setDate(base.getDate() - ((base.getDay() + 6) % 7));
  return Array.from({ length: view.value === "month" ? 42 : view.value === "week" ? 7 : 1 }, (_, i) => {
    const d = new Date(base);
    d.setDate(d.getDate() + i);
    return d;
  });
});
const heading = computed(() =>
  selected.value.toLocaleDateString(
    undefined,
    view.value === "month" ? { year: "numeric", month: "long" } : { year: "numeric", month: "long", day: "numeric" },
  ),
);
function shift(delta: number) {
  const d = new Date(selected.value);
  if (view.value === "month") {
    d.setDate(1);
    d.setMonth(d.getMonth() + delta);
  } else d.setDate(d.getDate() + delta * (view.value === "week" ? 7 : 1));
  selected.value = d;
}
function rows(day: Date) {
  const start = day.getTime(),
    end = new Date(day.getFullYear(), day.getMonth(), day.getDate() + 1).getTime();
  return items.value
    .filter((r) => {
      const e = r.kind === "event" ? Number(r.data?.endAt) || r.dueAt : r.dueAt;
      return r.dueAt < end && (e > start || (e === r.dueAt && e >= start));
    })
    .sort((a, b) => a.dueAt - b.dueAt);
}
function open(r: (typeof records.value)[number]) {
  if (r.data?.calendarReadonly) {
    details.value = `${r.title}\n${r.body}`;
    return;
  }
  void editEntry(r.kind as "task" | "event", r);
}
function range() {
  const now = new Date();
  return [new Date(now.getFullYear() - 2, 0, 1).getTime(), new Date(now.getFullYear() + 3, 0, 1).getTime()] as const;
}
async function key(text: string) {
  const digest = await crypto.subtle.digest("SHA-256", new TextEncoder().encode(text));
  return Array.from(new Uint8Array(digest), (b) => b.toString(16).padStart(2, "0")).join("");
}
async function merge(result: CalendarResult, namespace: string, readonly: boolean) {
  const existing = new Map(
    records.value
      .filter((r) => r.kind === "event" && r.data?.calendarNamespace === namespace)
      .map((r) => [String(r.data.calendarUID), r]),
  );
  const updates = [] as (typeof records.value)[number][];
  const seen = new Set<string>();
  for (const e of result.events) {
    if (seen.has(e.uid)) continue;
    seen.add(e.uid);
    const old = existing.get(e.uid);
    const title = e.title.trim() || lang("无标题日程", "Untitled event");
    const data = {
      ...(old?.data ?? {}),
      endAt: e.end,
      allDay: e.allDay,
      calendarUID: e.uid,
      calendarNamespace: namespace,
      calendarReadonly: readonly,
    };
    if (
      old &&
      old.title === title &&
      old.body === e.body &&
      old.dueAt === e.start &&
      Number(old.data.endAt) === e.end &&
      Boolean(old.data.allDay) === e.allDay
    )
      continue;
    updates.push(
      old
        ? {
            ...old,
            title,
            body: e.body,
            dueAt: e.start,
            data,
            nextAt: old.dueAt === e.start ? old.nextAt : old.data.remind && !old.done && !old.archived ? e.start : 0,
          }
        : entry("event", title, { body: e.body, dueAt: e.start, data }),
    );
  }
  if (updates.length) await saveMany(updates);
  message.value =
    `${lang("已合并", "Merged")} ${updates.length} · ${lang("跳过重复", "duplicates skipped")} ${result.events.length - updates.length}` +
    (result.warnings.length ? `\n${result.warnings.join("\n")}` : "");
}
async function importFile(ev: Event) {
  const el = ev.target as HTMLInputElement;
  const file = el.files?.[0];
  el.value = "";
  if (!file) return;
  if (file.size > 4 * 1024 * 1024) {
    message.value = lang("文件超过 4 MB", "File exceeds 4 MB");
    return;
  }
  busy.value = true;
  try {
    const raw = await file.text();
    const [from, to] = range();
    const result = (await Call.ByName(
      "github.com/daemonx666/omnikit/internal/calendar.Service.Parse",
      raw,
      from,
      to,
    )) as CalendarResult;
    await merge(result, "local-import", false);
  } catch (e) {
    message.value = String(e);
  } finally {
    busy.value = false;
  }
}
onMounted(async () => {
  try {
    const raw = await secureLoad("calendar-subscription");
    if (raw) {
      const saved = JSON.parse(raw);
      if (typeof saved.url === "string") {
        savedSource.value = saved.url;
        if (!source.value && !busy.value) {
          source.value = saved.url;
          remember.value = true;
        }
      }
    }
  } catch {
    message.value = lang("无法读取已保存的订阅", "Could not read the saved subscription");
  }
});
async function forgetSubscription() {
  if (
    !(await ask(
      lang("忘记已保存的订阅地址？已有日程不会删除。", "Forget the saved subscription URL? Existing events will remain."),
    ))
  )
    return;
  try {
    await secureSave("calendar-subscription", "{}");
    savedSource.value = "";
    remember.value = false;
    source.value = "";
    refreshedAt.value = 0;
    message.value = lang("已忘记订阅地址", "Subscription forgotten");
  } catch {
    message.value = lang("无法更新安全存储", "Could not update secure storage");
  }
}
async function subscribe() {
  if (!source.value) return;
  const requested = source.value;
  let host = "";
  try {
    const u = new URL(source.value);
    if (u.protocol !== "https:" || u.username || u.password) throw Error();
    host = u.host;
  } catch {
    message.value = lang("请输入有效的 HTTPS 地址", "Enter a valid HTTPS URL");
    return;
  }
  if (
    !(await ask(
      lang(
        "连接此 HTTPS 日历并合并只读事件？不会删除已有记录。\n",
        "Connect to this HTTPS calendar and merge read-only events? Existing records will not be deleted.\n",
      ) + host,
    ))
  )
    return;
  if (source.value !== requested) return;
  busy.value = true;
  try {
    const [from, to] = range();
    const result = (await Call.ByName(
      "github.com/daemonx666/omnikit/internal/calendar.Service.Fetch",
      requested,
      from,
      to,
    )) as CalendarResult;
    await merge(result, "remote:" + (await key(requested)), true);
    refreshedAt.value = Date.now();
    if (remember.value) {
      try {
        await secureSave("calendar-subscription", JSON.stringify({ url: requested }));
        savedSource.value = requested;
      } catch {
        message.value +=
          "\n" +
          lang("日程已刷新，但无法安全保存订阅地址", "Events refreshed, but the subscription could not be saved securely");
      }
    }
  } catch {
    message.value = lang(
      "订阅刷新失败，请检查地址或稍后重试。",
      "Subscription refresh failed. Check the URL and try again.",
    );
  } finally {
    busy.value = false;
  }
}
async function exportFile() {
  busy.value = true;
  try {
    const data = items.value
      .filter((r) => r.kind === "event")
      .map((r) => ({
        uid: r.id,
        title: r.title,
        body: r.body,
        start: r.dueAt,
        end: Number(r.data?.endAt) || r.dueAt,
        allDay: !!r.data?.allDay,
      }));
    const raw = (await Call.ByName("github.com/daemonx666/omnikit/internal/calendar.Service.Export", data)) as string;
    const path = await saveFile("omnikit-calendar.ics", raw);
    if (path) message.value = lang("日历已导出", "Calendar exported");
  } catch (e) {
    message.value = String(e);
  } finally {
    busy.value = false;
  }
}
</script>
<template>
  <div class="calendar">
    <header>
      <div class="nav">
        <button class="btn" @click="shift(-1)">‹</button
        ><button class="btn" @click="selected = new Date()">{{ lang("今天", "Today") }}</button
        ><button class="btn" @click="shift(1)">›</button>
        <h2>{{ heading }}</h2>
      </div>
      <div class="nav">
        <button
          v-for="v in ['month', 'week', 'day'] as const"
          :key="v"
          class="btn"
          :class="{ primary: view === v }"
          @click="view = v"
        >
          {{ v === "month" ? lang("月", "Month") : v === "week" ? lang("周", "Week") : lang("日", "Day") }}</button><button
          class="btn primary"
          @click="editEntry('event', undefined, selected.getTime())"
        >
          {{ lang("新建日程", "New event") }}
        </button>
      </div>
    </header>
    <div class="card actions">
      <label class="btn"
        >{{ lang("导入 .ics", "Import .ics")
        }}<input type="file" accept=".ics,text/calendar" :disabled="busy" hidden @change="importFile" /></label
      ><button class="btn" :disabled="busy" @click="exportFile">{{ lang("导出 .ics", "Export .ics") }}</button
      ><input
        v-model="source"
        :disabled="busy"
        type="password"
        autocomplete="off"
        placeholder="https://…"
        :aria-label="lang('订阅地址', 'Subscription URL')"
      /><label
        ><input v-model="remember" type="checkbox" :disabled="busy" />
        {{ isInApp() ? lang("安全记住地址", "Remember securely") : lang("本次会话记住", "Remember for session") }}</label
      ><button class="btn" :disabled="busy || !source" @click="subscribe">
        {{ busy ? lang("刷新中…", "Refreshing…") : lang("授权并刷新订阅", "Authorize and refresh") }}</button
      ><small v-if="savedSource && !remember">{{
        lang(
          "取消勾选不会清除已保存的地址，请使用忘记订阅。",
          "Unchecking does not erase the saved URL; use Forget subscription.",
        )
      }}</small
      ><button v-if="savedSource" class="btn" :disabled="busy" @click="forgetSubscription">
        {{ lang("忘记订阅", "Forget subscription") }}</button
      ><small v-if="refreshedAt"
        >{{ lang("上次成功刷新", "Last refreshed") }} {{ new Date(refreshedAt).toLocaleString() }}</small
      >
    </div>
    <p v-if="message" class="notice" role="status">{{ message }}</p>
    <p v-if="details" class="notice">
      {{ details }} <button class="btn" @click="details = ''">{{ lang("关闭", "Close") }}</button>
    </p>
    <div class="grid card" :class="view">
      <template v-if="view === 'month'">
        <span class="weekday" v-for="d in days.slice(0, 7)" :key="'w-' + d.getDay()">{{
          d.toLocaleDateString(lang("zh-CN", "en-US"), { weekday: "short" })
        }}</span>
      </template>
      <section
        v-for="d in days"
        :key="dayKey(d.getTime())"
        class="day"
        :class="{
          outside: view === 'month' && d.getMonth() !== selected.getMonth(),
          today: dayKey(d.getTime()) === dayKey(Date.now()),
        }"
      >
        <button
          class="date"
          @click="
            selected = d;
            view = 'day';
          "
        >
          {{
            d.toLocaleDateString(undefined, {
              weekday: view === "month" ? undefined : "short",
              month: view === "month" ? undefined : "short",
              day: "numeric",
            })
          }}</button><button
          v-for="r in rows(d)"
          :key="r.id"
          class="event"
          :class="{ task: r.kind === 'task' }"
          @click="open(r)"
        >
          <span>{{
            r.data?.allDay
              ? lang("全天", "All day")
              : new Date(r.dueAt).toLocaleTimeString(undefined, { hour: "2-digit", minute: "2-digit" })
          }}</span>
          {{ r.title }}<span v-if="r.data?.calendarReadonly"> 🔒</span></button
        ><button class="add" @click="editEntry('event', undefined, d.getTime())">+</button>
      </section>
    </div>
  </div>
</template>
<style scoped>
.calendar {
  display: grid;
  gap: 14px;
  padding: 0;
  min-width: 0;
}
header,
.nav,
.actions {
  display: flex;
  align-items: center;
  gap: 8px;
  flex-wrap: wrap;
}
header {
  justify-content: space-between;
}
h2 {
  font-size: 18px;
  margin: 0 8px;
}
.actions {
  padding: 12px;
}
.actions label {
  display: flex;
  align-items: center;
  gap: 6px;
  font-size: 13px;
}
.actions input[type="password"] {
  flex: 1;
  min-width: 180px;
}
.notice {
  white-space: pre-wrap;
  overflow-wrap: anywhere;
  color: var(--text-muted, #64748b);
  margin: 0;
}
.grid {
  display: grid;
  grid-template-columns: repeat(7, minmax(0, 1fr));
  gap: 0;
  overflow: auto;
}
.grid.day {
  grid-template-columns: 1fr;
}
.day {
  position: relative;
  min-height: clamp(66px, calc((100vh - 300px) / 6), 132px);
  border-right: 1px solid var(--border, #e2e8f0);
  border-bottom: 1px solid var(--border, #e2e8f0);
  padding: 8px;
  min-width: 90px;
}
.outside {
  opacity: 0.5;
}
.date,
.event,
.add {
  border: 0;
  background: transparent;
  color: inherit;
  cursor: pointer;
}
.date {
  font-weight: 600;
  margin-bottom: 5px;
}
.today .date {
  color: var(--accent);
}
.today {
  background: color-mix(in srgb, var(--accent) 6%, var(--panel));
}
.weekday {
  padding: 8px;
  color: var(--muted);
  font-weight: 500;
  background: var(--wb-bg);
  border-bottom: 1px solid var(--line);
  font-size: 12px;
}
.grid.day > .day,
.grid.week > .day {
  min-height: 45vh;
}
.grid > .day {
  border-color: var(--line);
}
.grid > .day:nth-child(7n) {
  border-right: 0;
}
.event {
  display: block;
  text-align: left;
  width: 100%;
  padding: 5px;
  margin: 3px 0;
  border-radius: 4px;
  background: var(--surface-soft, #eff6ff);
  color: var(--text, #1e3a8a);
  overflow-wrap: anywhere;
}
.event span {
  font-size: 11px;
}
.event.task {
  border-left: 3px solid #10b981;
}
.add {
  opacity: 0;
  position: absolute;
  right: 4px;
  top: 4px;
}
.day:hover .add,
.add:focus {
  opacity: 1;
}
@media (max-width: 700px) {
  .calendar {
    padding: 12px;
  }
  .grid {
    grid-template-columns: repeat(7, minmax(110px, 1fr));
  }
  .grid.day {
    grid-template-columns: 1fr;
  }
  .nav {
    gap: 4px;
  }
}
</style>
