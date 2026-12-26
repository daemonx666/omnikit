import { score, type SearchEntry } from "./search";
import type { ToolManifest } from "../tools/types";

export type CommandScope = "all" | "tools" | "workspace" | "actions";
export const commandScopes: CommandScope[] = ["all", "tools", "workspace", "actions"];
export const normalizeCommandQuery = (value: string): string =>
  value.normalize("NFKC").trim().toLowerCase().replace(/\s+/g, " ");

/** Personal preferences only break relevance ties: an exact match always stays first. */
export function commandTools(
  index: SearchEntry[],
  query: string,
  options: { recent?: string[]; pinned?: string[]; favorites?: string[]; limit?: number } = {},
): ToolManifest[] {
  return index
    .map((entry, order) => {
      const relevance = score(entry, query);
      const recent = (options.recent ?? []).indexOf(entry.tool.id);
      const preference =
        ((options.pinned ?? []).includes(entry.tool.id) ? 30 : 0) +
        ((options.favorites ?? []).includes(entry.tool.id) ? 15 : 0) +
        (recent >= 0 ? Math.max(1, 12 - recent) : 0);
      return { entry, order, relevance, rank: relevance * 1000 + preference };
    })
    .filter((row) => row.relevance > 0)
    .sort((a, b) => b.rank - a.rank || a.order - b.order)
    .slice(0, options.limit ?? 40)
    .map((row) => row.entry.tool);
}

export function commandTextScore(query: string, ...values: string[]): number {
  const term = normalizeCommandQuery(query);
  if (!term) return 0;
  const haystacks = values.map(normalizeCommandQuery);
  if (haystacks.some((value) => value === term)) return 100;
  if (haystacks.some((value) => value.startsWith(term))) return 80;
  if (haystacks.some((value) => value.includes(term))) return 60;
  const words = term.split(" ");
  return words.length > 1 && words.every((word) => haystacks.some((value) => value.includes(word))) ? 40 : 0;
}

export function uniqueCommandRows<T extends { id: string }>(rows: T[]): T[] {
  const seen = new Set<string>();
  return rows.filter((row) => {
    if (seen.has(row.id)) return false;
    seen.add(row.id);
    return true;
  });
}

export function commandSelection(rows: readonly { id: string }[], previous: string): string {
  return rows.some((row) => row.id === previous) ? previous : (rows[0]?.id ?? "");
}

export const commandAliases: Record<string, string[]> = {
  home: ["首页", "今日工作台", "today"],
  tools: ["工具", "工具中心", "utilities"],
  tasks: ["任务", "待办", "todo", "task"],
  notes: ["笔记", "知识库", "note", "knowledge"],
  inbox: ["收件箱", "随手记", "capture"],
  calendar: ["日历", "日程", "schedule"],
  ai: ["AI 助手", "聊天", "chat"],
  services: ["服务", "模型", "model"],
  habits: ["习惯", "健康", "health"],
  focus: ["专注", "番茄钟", "timer"],
  automation: ["自动化", "工作流", "workflow"],
  clips: ["剪贴板", "clipboard"],
  sync: ["备份", "同步", "backup"],
  notifications: ["通知", "提醒", "reminders"],
  layout: ["设置", "工作台设置", "settings", "personalize"],
  summary: ["简报", "每日简报", "brief"],
  resume: ["继续工作", "最近", "continue", "recent"],
  news: ["资讯", "新闻"],
  markets: ["生活看板", "行情", "life"],
};
