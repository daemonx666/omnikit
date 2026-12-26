import { active, call, dayKey, entry, lang, permissions, persist, records, say, type Entry } from "../store";

export const habits = () => active.value.filter((e) => e.kind === "habit");
export const currentFocus = () =>
  active.value.filter((e) => e.kind === "focus" && !e.done && !e.data.stopped).sort((a, b) => b.createdAt - a.createdAt)[0];
export function streak(days: string[], now = Date.now()) {
  const set = new Set(days);
  const d = new Date(now);
  d.setHours(12, 0, 0, 0);
  if (!set.has(dayKey(+d))) d.setDate(d.getDate() - 1);
  let count = 0;
  while (set.has(dayKey(+d)) && count < 10000) {
    count++;
    d.setDate(d.getDate() - 1);
  }
  return count;
}
export async function checkHabit(e: Entry, date: string) {
  if (!/^\d{4}-\d\d-\d\d$/.test(date)) return;
  const days = Array.isArray(e.data.days) ? e.data.days.filter((x: unknown) => typeof x === "string") : [];
  const next = days.includes(date) ? days.filter((x: string) => x !== date) : [...days, date].sort();
  await persist({ ...e, data: { ...e.data, days: next } });
}
export async function preset(title: string) {
  await persist(
    entry("habit", title, {
      data: {
        days: [],
        remind: false,
        interval: 60,
        start: "09:00",
        end: "18:00",
        pause: "12:00",
        resume: "13:00",
        weekdays: true,
      },
    }),
  );
}
export async function toggleReminder(e: Entry) {
  const enable = !e.data.remind;
  if (enable) {
    try {
      const granted = await permissions(true);
      if (!granted)
        say(lang("系统通知未授权，提醒仍可在应用内查看", "System notifications unavailable; reminders remain in the app"));
    } catch {
      say(lang("系统通知不可用，提醒仍可在应用内查看", "System notifications unavailable; reminders remain in the app"));
    }
  }
  const data = { ...e.data, remind: enable, paused: false };
  const nextAt = enable ? await call<number>("NextHabit", data) : 0;
  await persist({ ...e, data, nextAt });
}
export async function pauseHabit(e: Entry) {
  if (!e.data.remind) return;
  const paused = !e.data.paused;
  const data = { ...e.data, paused };
  const nextAt = paused ? 0 : await call<number>("NextHabit", data);
  await persist({ ...e, data, nextAt });
}
export async function startFocus(minutes: number, phase: "work" | "break", taskId = "") {
  if (currentFocus()) throw Error(lang("请先结束当前计时", "Stop the current timer first"));
  if (!Number.isFinite(minutes) || minutes < 1 || minutes > 480)
    throw Error(lang("时长须为 1 至 480 分钟", "Duration must be 1–480 minutes"));
  try {
    await permissions(true);
  } catch {
    /* In-app reminder remains available. */
  }
  const now = Date.now(),
    dueAt = now + minutes * 60000;
  await persist(
    entry("focus", phase === "work" ? lang("专注", "Focus") : lang("休息", "Break"), {
      dueAt,
      nextAt: dueAt,
      data: { phase, taskId, durationMs: minutes * 60000, startedAt: now, paused: false },
    }),
  );
}
export async function pauseFocus(e: Entry) {
  const remaining = Math.max(0, e.dueAt - Date.now());
  if (!remaining) return;
  await persist({ ...e, dueAt: 0, nextAt: 0, data: { ...e.data, paused: true, remainingMs: remaining } });
}
export async function resumeFocus(e: Entry) {
  const remaining = Number(e.data.remainingMs) || 0;
  if (remaining <= 0) return;
  const dueAt = Date.now() + remaining;
  await persist({ ...e, dueAt, nextAt: dueAt, data: { ...e.data, paused: false } });
}
export async function stopFocus(e: Entry) {
  await persist({ ...e, archived: true, done: false, nextAt: 0, data: { ...e.data, stopped: true, stoppedAt: Date.now() } });
}
export function duration(ms: number) {
  const n = Math.max(0, Math.ceil(ms / 1000));
  return `${String(Math.floor(n / 60)).padStart(2, "0")}:${String(n % 60).padStart(2, "0")}`;
}
export function focusStats(day?: string) {
  return records.value
    .filter(
      (e) =>
        e.kind === "focus" &&
        e.done &&
        e.data.phase !== "break" &&
        (!day || dayKey(Number(e.data.completedAt) || e.updatedAt) === day),
    )
    .reduce((s, e) => ({ count: s.count + 1, minutes: s.minutes + (Number(e.data.durationMs) || 0) / 60000 }), {
      count: 0,
      minutes: 0,
    });
}
