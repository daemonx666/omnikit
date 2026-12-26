import { computed, ref, shallowRef } from "vue";
import { Call, Events } from "@wailsio/runtime";
import { isInApp } from "../stores/settings";
import { locale } from "../i18n/i18n";

export interface Entry {
  id: string;
  kind: string;
  title: string;
  body: string;
  data: Record<string, any>;
  createdAt: number;
  updatedAt: number;
  dueAt: number;
  nextAt: number;
  done: boolean;
  archived: boolean;
}
export const records = shallowRef<Entry[]>([]);
export const active = computed(() => records.value.filter((e) => !e.archived));
export const clock = ref(Date.now());
export const ready = ref(false),
  storageError = ref(""),
  toast = ref(""),
  dialog = ref(""),
  selected = ref<Entry>(),
  original = ref<Entry>();
export const noticeCount = computed(() => active.value.filter((e) => e.kind === "notice" && !e.done).length);
// The mounted dialog owns the draft and can reject a request to replace it.
let dialogCloseGuard: (() => Promise<boolean>) | undefined;
export function registerWorkspaceDialogGuard(guard: () => Promise<boolean>) {
  dialogCloseGuard = guard;
  return () => {
    if (dialogCloseGuard === guard) dialogCloseGuard = undefined;
  };
}
export async function closeWorkspaceDialogForNavigation() {
  if (!dialog.value) return true;
  if (dialogCloseGuard) return dialogCloseGuard();
  say(lang("当前编辑尚未关闭，请稍后重试。", "Finish the current edit and try again."));
  return false;
}
export const lang = (zh: string, en: string) => (locale.value === "zh-CN" ? zh : en);
export const call = <T>(name: string, ...args: unknown[]): Promise<T> =>
  Call.ByName("github.com/daemonx666/omnikit/internal/workbench.Service." + name, ...args);
export const uuid = () =>
  Array.from(crypto.getRandomValues(new Uint8Array(16)), (b) => b.toString(16).padStart(2, "0")).join("");
export const pad = (n: number) => String(n).padStart(2, "0");
export function dayKey(ms = Date.now()) {
  const d = new Date(ms);
  return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}`;
}
export const hm = (ms: number) =>
  ms ? new Date(ms).toLocaleTimeString(locale.value, { hour12: false, hour: "2-digit", minute: "2-digit" }) : "";
export const when = (ms: number) =>
  ms
    ? new Date(ms).toLocaleString(locale.value, {
        month: "short",
        day: "numeric",
        hour: "2-digit",
        minute: "2-digit",
        hour12: false,
      })
    : "";
export function localInput(ms: number) {
  if (!ms) return "";
  const d = new Date(ms);
  return dayKey(ms) + "T" + pad(d.getHours()) + ":" + pad(d.getMinutes());
}
export function plusDays(ms: number, n: number) {
  const d = new Date(ms);
  d.setDate(d.getDate() + n);
  return +d;
}
export const today = computed(() => dayKey(clock.value));
export const byKind = (kind: string) => active.value.filter((e) => e.kind === kind);
export const tasks = computed(() =>
  byKind("task").sort(
    (a, b) =>
      +a.done - +b.done ||
      Number(b.data.priority || 0) - Number(a.data.priority || 0) ||
      (a.dueAt || Infinity) - (b.dueAt || Infinity),
  ),
);
export const agenda = computed(() =>
  byKind("event")
    .filter((e) => dayKey(e.dueAt) === today.value)
    .sort((a, b) => a.dueAt - b.dueAt),
);
export const reviews = computed(() =>
  byKind("note")
    .filter((x) => x.dueAt && x.dueAt <= clock.value)
    .sort((a, b) => a.dueAt - b.dueAt),
);
export const item = (id: string) => records.value.find((x) => x.id === id);
export const clone = <T>(o: T): T => JSON.parse(JSON.stringify(o));
export function entry(kind: string, title: string, extra: Partial<Entry> = {}): Entry {
  return {
    id: uuid(),
    kind,
    title,
    body: "",
    data: {},
    createdAt: 0,
    updatedAt: 0,
    dueAt: 0,
    nextAt: 0,
    done: false,
    archived: false,
    ...extra,
  };
}
let toastTimer: ReturnType<typeof setTimeout>;
export function say(message: string) {
  toast.value = message;
  clearTimeout(toastTimer);
  toastTimer = setTimeout(() => (toast.value = ""), 3600);
}
export function errorText(e: unknown) {
  const msg = String((e as Error)?.message || e);
  const keys: Record<string, string> = {
    WORKSPACE_CONFLICT: lang("记录已有更新，请重新打开后保存。", "This item changed. Reopen it before saving."),
    WORKSPACE_INPUT: lang("请检查标题、内容和必填项。", "Check title, content and required fields."),
    WORKSPACE_STORAGE: lang(
      "工作台数据库无法打开，工具仍可使用。",
      "Workspace storage unavailable. Tools remain available.",
    ),
    WORKSPACE_DATE: lang("请检查日期、提醒频率和工作时段。", "Check the time range and reminder interval."),
    WORKSPACE_SIZE: lang("文件内容超过导入限制。", "The content is too large to import."),
  };
  return Object.entries(keys).find(([k]) => msg.includes(k))?.[1] ?? msg.slice(0, 220);
}
const previewKey = "omnikit.workspace.browser.v1";
function browserRecords(): Entry[] {
  return JSON.parse(localStorage.getItem(previewKey) || "[]");
}
function reconcile(incoming: Entry[]) {
  const map = new Map(records.value.map((e) => [e.id, e]));
  for (const e of incoming) if (!map.has(e.id) || map.get(e.id)!.updatedAt <= e.updatedAt) map.set(e.id, e);
  records.value = [...map.values()].sort((a, b) => b.updatedAt - a.updatedAt || a.id.localeCompare(b.id));
}
export async function reload() {
  try {
    const data = isInApp() ? await call<Entry[]>("List") : browserRecords();
    reconcile(data || []);
    ready.value = true;
    storageError.value = "";
  } catch (e) {
    storageError.value = errorText(e);
  }
}
let initialLoad: Promise<void> | null = null;
export function startWorkspace(): Promise<void> {
  if (initialLoad) return initialLoad;
  if (isInApp()) {
    let timer: ReturnType<typeof setTimeout>;
    const dirty = new Map<string, number>();
    let all = false;
    Events.On("workbench:changed", (ev: { data: Record<string, number> }) => {
      const changes = Object.entries(ev.data ?? {});
      if (!changes.length) all = true;
      for (const [id, version] of changes) dirty.set(id, Math.max(dirty.get(id) || 0, version));
      clearTimeout(timer);
      timer = setTimeout(async () => {
        const full = all;
        all = false;
        const ids = [...dirty].filter(([id, version]) => (item(id)?.updatedAt || 0) < version).map(([id]) => id);
        dirty.clear();
        if (full || ids.length > 256) {
          await reload();
          return;
        }
        if (!ids.length) return;
        try {
          reconcile(await call<Entry[]>("ByIDs", ids));
        } catch {
          await reload();
        }
      }, 120);
    });
    Events.On("workbench:reminder", (ev: { data: { body: string } }) => say(ev.data.body));
  } else
    window.addEventListener("storage", (e) => {
      if (e.key === previewKey) void reload();
    });
  initialLoad = reload();
  return initialLoad;
}
export async function write(entries: Entry[], merge = false) {
  const clean = clone(entries);
  if (!clean.length) return [];
  try {
    let result: Entry[];
    if (isInApp()) result = await call<Entry[]>(merge ? "Merge" : "Save", clean);
    else {
      const db = new Map(browserRecords().map((e) => [e.id, e]));
      result = clean.map((e) => {
        if (!e.title.trim()) throw Error("WORKSPACE_INPUT");
        const previous = db.get(e.id);
        if (merge && previous && previous.updatedAt >= e.updatedAt) return previous;
        if (!merge && previous && previous.updatedAt !== e.updatedAt) throw Error("WORKSPACE_CONFLICT");
        if (!merge) {
          e.createdAt = previous?.createdAt || Date.now();
          e.updatedAt = Math.max(Date.now(), e.updatedAt + 1);
        }
        if (e.done || e.archived) e.nextAt = 0;
        db.set(e.id, e);
        return e;
      });
      localStorage.setItem(previewKey, JSON.stringify([...db.values()]));
    }
    reconcile(result);
    return result;
  } catch (e) {
    say(errorText(e));
    if (String(e).includes("CONFLICT")) await reload();
    throw e;
  }
}
export const saveMany = (entries: Entry[]) => write(entries);
export const mergeEntries = (entries: Entry[]) => {
  const allowed = ["task", "event", "note", "inbox", "habit", "focus", "notice", "log"];
  if (
    entries.some(
      (e) =>
        !allowed.includes(e.kind) ||
        ["tags", "files", "days", "subtasks"].some((k) => e.data?.[k] != null && !Array.isArray(e.data[k])),
    )
  )
    throw new Error("WORKSPACE_INPUT");
  return write(entries, true);
};
export const persist = async (e: Entry) => (await saveMany([e]))[0];
export async function capture(kind: "note" | "inbox", title: string, body: string) {
  const link = body.split("\n")[0];
  const article = link?.startsWith("https://") && !/\s/.test(link);
  const result = await persist(
    entry(kind, title.trim().slice(0, 240) || lang("随手记", "Quick note"), {
      body,
      data: article ? { source: link, format: "article", readLater: kind === "inbox" } : {},
    }),
  );
  say(kind === "note" ? lang("已存入知识库", "Saved to knowledge") : lang("已放入收件箱", "Saved to inbox"));
  return result;
}
export function editEntry(kind: string, existing?: Entry, date?: number) {
  if (existing?.data.calendarReadonly) {
    selected.value = clone(existing);
    dialog.value = "readonly";
    return;
  }
  const at = date ?? Date.now();
  const start = new Date(at);
  if (date) start.setHours(9, 0, 0, 0);
  else {
    start.setSeconds(0, 0);
    start.setMinutes(start.getMinutes() + 30);
  }
  const data: Record<string, any> = {};
  if (kind === "event") {
    data.endAt = +start + 3600000;
    data.remind = true;
  }
  if (kind === "habit")
    Object.assign(data, {
      interval: 60,
      start: "09:00",
      end: "18:00",
      pause: "12:00",
      resume: "13:00",
      weekdays: true,
      remind: false,
      days: [],
    });
  if (kind === "task")
    Object.assign(data, {
      category: lang("工作", "Work"),
      repeat: "none",
      priority: 0,
      subtasks: [],
      remind: false,
      allDay: true,
    });
  if (kind === "note") Object.assign(data, { mode: "fsrs", format: "note", interval: 7 });
  selected.value = existing
    ? clone(existing)
    : entry(kind, "", { data, dueAt: ["event", "task"].includes(kind) ? +start : 0 });
  original.value = undefined;
  dialog.value = "edit";
}
export function convert(source: Entry, kind: string) {
  editEntry(kind);
  const e = selected.value!;
  e.title = source.title;
  e.body = source.body;
  e.data.sourceId = source.id;
  if (source.data.source) e.data.source = source.data.source;
  if (kind === "note" && source.data.format === "article") {
    e.data.format = "article";
    e.data.readLater = true;
  }
  if (Array.isArray(source.data.files)) e.data.files = source.data.files;
  if (source.kind === "inbox") original.value = source;
}
export function openReview(e: Entry) {
  selected.value = clone(e);
  dialog.value = "review";
}
export async function rate(e: Entry, grade: number) {
  if (isInApp()) {
    const saved = await call<Entry>("Review", e.id, e.updatedAt, grade);
    reconcile([saved]);
    await reload();
  } else {
    const dueAt = plusDays(Date.now(), e.data.mode === "fixed" ? Number(e.data.interval) || 1 : [1, 2, 4, 7][grade - 1]);
    await saveMany([
      { ...e, dueAt, data: { ...e.data, reviews: (e.data.reviews ?? 0) + 1, lastReview: Date.now() } },
      entry("log", e.title, { done: true, data: { action: "review", target: e.id, grade } }),
    ]);
  }
  clock.value = Date.now();
}
export function nextDate(e: Entry, after = Date.now()) {
  const repeat = e.data.repeat;
  if (!e.dueAt || !repeat || repeat === "none") return 0;
  const d = new Date(e.dueAt),
    initial = d.getDate(),
    step = repeat === "custom" ? Math.max(1, Math.min(365, Number(e.data.every) || 1)) : 1;
  for (let i = 1; i <= 40000; i++) {
    if (repeat === "month" || repeat === "year") {
      d.setDate(1);
      d.setMonth(d.getMonth() + (repeat === "year" ? 12 : 1));
      d.setDate(Math.min(Number(e.data.anchorDay) || initial, new Date(d.getFullYear(), d.getMonth() + 1, 0).getDate()));
    } else d.setDate(d.getDate() + (repeat === "week" ? 7 : step));
    if (repeat === "weekday" && [0, 6].includes(d.getDay())) continue;
    if (+d > after) return e.data.until && dayKey(+d) > e.data.until ? 0 : +d;
  }
  return 0;
}
export async function finish(e: Entry, skip = false) {
  if (e.done) {
    await persist({ ...e, done: false, nextAt: e.data.remind && e.dueAt > Date.now() ? e.dueAt : 0 });
    return;
  }
  const next = nextDate(e),
    data = { ...e.data, completedAt: Date.now(), skipped: skip };
  const changes: Entry[] = [{ ...e, done: true, nextAt: 0, data }];
  if (next && !e.data.successor) {
    const upcoming = entry(e.kind, e.title, {
      dueAt: next,
      body: e.body,
      nextAt: e.data.remind ? next : 0,
      data: {
        ...e.data,
        anchorDay: e.data.anchorDay || new Date(e.dueAt).getDate(),
        subtasks: (e.data.subtasks || []).map((s: any) => ({ title: s.title, done: false })),
      },
    });
    if (e.kind === "event") upcoming.data.endAt = next + e.data.endAt - e.dueAt;
    changes[0].data.successor = upcoming.id;
    changes.push(upcoming);
  }
  await saveMany(changes);
}
export async function snooze(e: Entry, minutes: number) {
  const now = Date.now();
  await persist({ ...e, nextAt: now + minutes * 60000, done: false });
  say(lang("稍后再次提醒", "Reminder snoozed"));
}
export const dismissed = (e: Entry) => persist({ ...e, archived: true });
export async function permissions(request = false) {
  if (!isInApp()) return false;
  return call<boolean>("Authorization", request);
}
export function findLocal(q: string) {
  const needle = q.toLocaleLowerCase().trim();
  return active.value.filter(
    (e) =>
      ["note", "task", "event", "inbox", "habit"].includes(e.kind) &&
      [e.title, e.body, (e.data.tags || []).toString()].join(" ").toLocaleLowerCase().includes(needle),
  );
}
export async function fullSearch(q: string) {
  if (!q || !isInApp()) return findLocal(q);
  const hits = await call<Entry[]>("Search", q);
  return [
    ...new Map(
      [...hits, ...findLocal(q)]
        .filter((e) => ["note", "task", "event", "inbox", "habit"].includes(e.kind))
        .map((x) => [x.id, x]),
    ).values(),
  ];
}
export function parseTask(raw: string) {
  const text = raw.trim();
  const now = new Date();
  let date = dayKey(+now),
    time = "",
    name = text;
  const rel = /^(今天|明天|后天|today|tomorrow)\s*/i.exec(name);
  if (rel) {
    date = dayKey(plusDays(+now, /明天|tomorrow/i.test(rel[1]) ? 1 : rel[1] === "后天" ? 2 : 0));
    name = name.slice(rel[0].length);
  }
  const iso = /^(\d{4}-\d\d-\d\d)\s*/.exec(name);
  if (iso && Number.isFinite(Date.parse(iso[1]))) {
    date = iso[1];
    name = name.slice(iso[0].length);
  }
  const hmMatch = /^(上午|下午|晚上|中午|早上)?\s*(\d{1,2})(?:[:：](\d\d)|点(?:(半)|(\d{1,2})分?)?)\s*/.exec(name);
  if (hmMatch) {
    let hour = Number(hmMatch[2]);
    if (hour < 12 && /下午|晚上|中午/.test(hmMatch[1])) hour += 12;
    const minute = Number(hmMatch[3] || hmMatch[5] || (hmMatch[4] ? "30" : "0"));
    if (hour < 24 && minute < 60) {
      time = pad(hour) + ":" + pad(minute);
      name = name.slice(hmMatch[0].length);
    }
  }
  const dueAt = +new Date(date + "T" + (time || "09:00"));
  return { title: name.trim(), dueAt, remind: Boolean(time) };
}
