import { computed, reactive, watch } from "vue";
import { lang, say } from "./store";
const defs = {
  home: ["panels-top-left", "今日工作台", "Today"],
  inbox: ["inbox", "收件箱", "Inbox"],
  ai: ["sparkles", "AI 助手", "AI assistant"],
  services: ["cpu", "AI 服务", "AI services"],
  tasks: ["circle-check-big", "任务中心", "Tasks"],
  calendar: ["calendar-days", "日历", "Calendar"],
  notes: ["book-open", "知识库", "Knowledge"],
  habits: ["heart-pulse", "习惯与健康", "Habits & health"],
  news: ["newspaper", "个人资讯", "News"],
  markets: ["chart-no-axes-combined", "生活看板", "Life"],
  tools: ["layout-grid", "工具中心", "All tools"],
  automation: ["workflow", "自动化", "Automation"],
  clips: ["clipboard-list", "剪贴板", "Clipboard"],
  sync: ["refresh-cw", "备份与同步", "Backup & sync"],
  notifications: ["bell", "通知与提醒", "Notifications"],
  focus: ["timer", "专注计时", "Focus"],
  layout: ["sliders-horizontal", "工作台设置", "Personalize"],
  resume: ["history", "继续工作", "Continue"],
  review: ["book-open", "知识回顾", "Review"],
  schedule: ["calendar-clock", "今日日程", "Schedule"],
  quick: ["layout-grid", "快捷启动", "Quick launch"],
  summary: ["notebook-text", "每日简报", "Daily brief"],
  todo: ["list-checks", "今日待办", "Today’s tasks"],
} as const;
export type Page = keyof typeof defs;
export const pages = Object.keys(defs) as Page[];
export function def(key: string) {
  const [icon, zh, en] = defs[key as Page] ?? defs.home;
  return { icon, label: lang(zh, en) };
}
export const pathFor = (key: string) =>
  key === "home" ? "/" : key === "clips" ? "/tool/utilities.clipboard-history" : "/workspace/" + key;
export const modes: Record<string, string[]> = {
  balanced: ["quick", "todo", "resume", "services", "review", "schedule"],
  work: ["quick", "todo", "schedule", "services", "resume", "summary"],
  personal: ["review", "schedule", "habits", "todo", "quick"],
  focus: ["todo", "focus", "resume", "review"],
};
export const modeLabel = (k: string) =>
  ({
    balanced: lang("均衡", "Balanced"),
    work: lang("工作", "Work"),
    personal: lang("生活", "Personal"),
    focus: lang("专注", "Focus"),
    custom: lang("自定义", "Custom"),
  })[k] || k;
export const widgets = ["todo", "resume", "services", "review", "schedule", "quick", "summary", "focus", "habits"];
export const sections = [
  ["home", "tools", "ai"],
  ["inbox", "tasks", "calendar", "notes", "focus"],
  ["automation", "clips", "services"],
  ["habits", "news", "markets", "sync"],
];
const key = "omnikit.workbench.prefs.v1";
const defaults = {
  name: "",
  pigment: "ember",
  artwork: true,
  folded: ["extras"] as string[],
  shelf: "daily",
  starters: [] as string[],
  toolView: "grid",
  mode: "balanced",
  layout: [...modes.balanced],
  hidden: [] as string[],
  wide: [] as string[],
  collapsed: false,
  sideWidth: 0,
  metrics: true,
  rememberEditors: true,
  weather: true,
  start: "home",
  reviewTime: "20:00",
  briefTime: "09:00",
  sound: true,
};
function load() {
  try {
    const p = JSON.parse(localStorage.getItem(key) ?? "{}");
    const data = { ...defaults, ...p } as typeof defaults;
    for (const k of ["layout", "wide", "hidden", "folded", "starters"] as const) {
      if (!Array.isArray(data[k])) data[k] = defaults[k];
    }
    // Upgrade the two unmodified defaults. Explicitly reordered dashboards keep their order.
    if (
      (data.mode === "balanced" && data.layout.join() === "todo,resume,services,review,schedule,quick") ||
      (data.mode === "work" && data.layout.join() === "todo,schedule,services,resume,summary,quick")
    ) {
      data.layout = [...modes[data.mode]];
      if (!p.shelf) data.shelf = "favorites";
    }
    if (!Number.isFinite(data.sideWidth) || data.sideWidth < 178 || data.sideWidth > 300) data.sideWidth = 0;
    data.rememberEditors = data.rememberEditors !== false;
    data.starters = Array.from(new Set(data.starters.filter((x) => typeof x === "string"))).slice(0, 8);
    if (!["ember", "jade", "blue", "ink"].includes(data.pigment)) data.pigment = "ember";
    data.layout = data.layout.filter((x) => widgets.includes(x));
    if (!data.layout.length) data.layout = [...modes.balanced];
    return data;
  } catch {
    return defaults;
  }
}
export const prefs = reactive(load());
export const visibleSections = computed(() =>
  sections.map((group) => group.filter((k) => !prefs.hidden.includes(k) || k === "home")),
);
watch(
  prefs,
  () => {
    try {
      localStorage.setItem(key, JSON.stringify(prefs));
    } catch {
      say(lang("无法保存工作台布局", "Could not save layout"));
    }
  },
  { deep: true },
);
