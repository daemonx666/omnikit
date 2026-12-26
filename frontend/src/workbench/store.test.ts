import { beforeEach, describe, it, expect, vi } from "vitest";
import { dayKey, entry, nextDate, parseTask, plusDays, records, saveMany, persist, finish, mergeEntries } from "./store";
vi.mock("@wailsio/runtime", () => ({ Call: {}, Events: {} }));
vi.mock("../stores/settings", () => ({ isInApp: () => false }));
beforeEach(() => {
  const data = new Map<string, string>();
  vi.stubGlobal("localStorage", { getItem: (k: string) => data.get(k) ?? null, setItem: (k: string, v: string) => data.set(k, v) });
  records.value = [];
});
describe("personal workspace", () => {
  it("parses Mandarin and English time without moving the date to UTC", () => {
    const a = parseTask("明天下午3点半项目评审");
    expect(a.title).toBe("项目评审");
    expect(new Date(a.dueAt).getHours()).toBe(15);
    expect(new Date(a.dueAt).getMinutes()).toBe(30);
    expect(dayKey(a.dueAt)).toBe(dayKey(plusDays(Date.now(), 1)));
    expect(parseTask("tomorrow 9:20 follow up").title).toBe("follow up");
    expect(parseTask("2027-02-16 12:00 午餐").dueAt).toBe(+new Date("2027-02-16T12:00"));
    expect(parseTask("整理文档").remind).toBe(false);
  });
  it("rolls month ends, weekends and missed occurrences forward", () => {
    const jan = +new Date("2026-01-31T14:45");
    const e = entry("task", "pay", { dueAt: jan, data: { repeat: "month" } });
    expect(dayKey(nextDate(e, jan))).toBe("2026-02-28");
    expect(dayKey(nextDate(e, +new Date("2026-03-01T10:00")))).toBe("2026-03-31");
    e.data.repeat = "weekday";
    expect(dayKey(nextDate(e, jan))).toBe("2026-02-02");
    e.data.until = "2026-02-01";
    expect(nextDate(e, jan)).toBe(0);
  });
  it("completes a recurring task and saves exactly one successor", async () => {
    const now = Date.now();
    const task = await persist(
      entry("task", "read", {
        dueAt: now,
        nextAt: now,
        data: { subtasks: [{ title: "page", done: true }], repeat: "day", remind: true },
      }),
    );
    await finish(task);
    expect(records.value).toHaveLength(2);
    const next = records.value.find((r) => !r.done)!;
    expect(next.data.subtasks[0].done).toBe(false);
    expect(next.nextAt).toBeGreaterThan(now);
    await expect(persist(task)).rejects.toThrow(/CONFLICT/);
  });
  it("does not commit partial batches or merge local-only records", async () => {
    await expect(saveMany([entry("note", "accepted"), entry("task", "")])).rejects.toThrow();
    expect(records.value).toEqual([]);
    expect(() => mergeEntries([entry("plugin", "unexpected")])).toThrow();
  });
});
