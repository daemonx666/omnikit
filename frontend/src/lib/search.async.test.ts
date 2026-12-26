import { afterEach, describe, expect, it, vi } from "vitest";
import { createLatestSearch, stableSearchResults } from "./search";
function deferred<T>() {
  let resolve!: (value: T) => void, reject!: (reason: unknown) => void;
  const promise = new Promise<T>((yes, no) => {
    resolve = yes;
    reject = no;
  });
  return { promise, resolve, reject };
}
afterEach(() => vi.useRealTimers());
describe("latest asynchronous search", () => {
  it("keeps visible keyboard targets in place when late results arrive", () => {
    const incoming = [
      { id: "new", title: "new" },
      { id: "second", title: "updated" },
      { id: "first", title: "first" },
    ];
    expect(stableSearchResults(["first", "second"], incoming, 3).map((row) => row.id)).toEqual(["first", "second", "new"]);
    expect(stableSearchResults(["first", "second"], incoming, 2)[1]!.title).toBe("updated");
    expect(stableSearchResults(["removed"], incoming, 1).map((row) => row.id)).toEqual(["new"]);
  });

  it("coalesces queries and never queues obsolete backend work", async () => {
    vi.useFakeTimers();
    const first = deferred<string>(),
      latest = deferred<string>();
    const result = vi.fn();
    const search = vi.fn((query: string) => (query === "first" ? first.promise : latest.promise));
    const controller = createLatestSearch({ delay: 300, search, result });
    controller.update("first");
    await vi.advanceTimersByTimeAsync(300);
    controller.update("second");
    await vi.advanceTimersByTimeAsync(300);
    controller.update("latest");
    await vi.advanceTimersByTimeAsync(300);
    expect(search.mock.calls.map(([query]) => query)).toEqual(["first"]);
    first.resolve("old");
    await vi.advanceTimersByTimeAsync(0);
    expect(result).not.toHaveBeenCalled();
    expect(search.mock.calls.map(([query]) => query)).toEqual(["first", "latest"]);
    latest.resolve("new");
    await vi.advanceTimersByTimeAsync(0);
    expect(result).toHaveBeenCalledExactlyOnceWith("new", "latest");
    controller.dispose();
  });
  it("lets a fast provider publish while another source is still pending", async () => {
    vi.useFakeTimers();
    const slow = deferred<string[]>(),
      records = vi.fn(),
      chats = vi.fn();
    const local = createLatestSearch({ delay: 0, search: async () => ["note"], result: records });
    const chat = createLatestSearch({ delay: 300, search: () => slow.promise, result: chats });
    local.update("query");
    chat.update("query");
    await vi.advanceTimersByTimeAsync(0);
    expect(records).toHaveBeenCalledExactlyOnceWith(["note"], "query");
    expect(chats).not.toHaveBeenCalled();
    await vi.advanceTimersByTimeAsync(300);
    expect(chats).not.toHaveBeenCalled();
    slow.resolve(["chat"]);
    await vi.advanceTimersByTimeAsync(0);
    expect(chats).toHaveBeenCalledOnce();
    local.dispose();
    chat.dispose();
  });
  it("invalidates results immediately when cleared and ignores errors after disposal", async () => {
    vi.useFakeTimers();
    const request = deferred<string>(),
      result = vi.fn(),
      error = vi.fn(),
      pending = vi.fn();
    const controller = createLatestSearch({ delay: 10, search: () => request.promise, result, error, pending });
    controller.update("old");
    await vi.advanceTimersByTimeAsync(10);
    controller.update("");
    expect(pending).toHaveBeenLastCalledWith(false);
    request.resolve("stale");
    await vi.advanceTimersByTimeAsync(0);
    expect(result).not.toHaveBeenCalled();
    const rejected = deferred<string>();
    const other = createLatestSearch({ delay: 10, search: () => rejected.promise, result, error });
    other.update("pending");
    await vi.advanceTimersByTimeAsync(10);
    other.dispose();
    rejected.reject(new Error("late"));
    await vi.advanceTimersByTimeAsync(0);
    expect(error).not.toHaveBeenCalled();
    controller.dispose();
  });
});
