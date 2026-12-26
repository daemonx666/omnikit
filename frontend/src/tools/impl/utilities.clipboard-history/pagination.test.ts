import { describe, expect, it } from "vitest";
import { MAX_HISTORY_PAGE, readHistoryWindow } from "./pagination";

function service(total: number) {
  const requests: number[] = [];
  return {
    requests,
    fetch: async (offset: number, limit: number) => {
      requests.push(limit);
      return {
        items: Array.from({ length: Math.min(limit, Math.max(0, total - offset)) }, (_, i) => ({ id: offset + i })),
        more: offset + limit < total,
      };
    },
  };
}

describe("readHistoryWindow", () => {
  it("keeps more than 500 loaded entries without exceeding the service limit", async () => {
    const api = service(1_500);
    const first = await api.fetch(0, 100);
    const result = await readHistoryWindow(1_200, api.fetch, () => true, first);
    expect(result?.items.map((item) => item.id)).toEqual(Array.from({ length: 1_200 }, (_, i) => i));
    expect(result?.more).toBe(true);
    expect(api.requests.every((limit) => limit <= MAX_HISTORY_PAGE)).toBe(true);
  });

  it("drops deleted tail entries and stops when history shrinks", async () => {
    const api = service(230);
    const result = await readHistoryWindow(700, api.fetch, () => true);
    expect(result?.items).toHaveLength(230);
    expect(result?.more).toBe(false);
  });

  it("keeps the selected entry when reordering moves it beyond the loaded window", async () => {
    const api = service(1_000);
    const result = await readHistoryWindow(100, api.fetch, () => true, undefined, () => 750);
    expect(result?.items.some((item) => item.id === 750)).toBe(true);
    expect(api.requests.every((limit) => limit <= MAX_HISTORY_PAGE)).toBe(true);
  });

  it("deduplicates shifted rows and ignores an invalidated request", async () => {
    const first = { items: [{ id: 1 }, { id: 2 }], more: true };
    const result = await readHistoryWindow(4, async () => ({ items: [{ id: 2 }, { id: 3 }], more: false }), () => true, first);
    expect(result?.items.map((item) => item.id)).toEqual([1, 2, 3]);
    expect(await readHistoryWindow(4, async () => ({ items: [{ id: 3 }], more: false }), () => false, first)).toBeNull();
  });
});
