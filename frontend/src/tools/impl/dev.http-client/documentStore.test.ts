import { describe, expect, it, vi } from "vitest";
import { emptyDoc, serializeDoc, type HistoryItem } from "./history";
import { DocumentLoadError, loadDocument, mergeLoadedDocument } from "./documentStore";

describe("HTTP document restoration", () => {
  it("keeps edits made while unlocking while restoring older history", () => {
    const baseline = emptyDoc();
    const stored = emptyDoc();
    stored.current.url = "https://stored.invalid";
    const old: HistoryItem = { id: "old", at: 1, status: 200, ms: 1, request: stored.current };
    stored.history = [old];
    const current = emptyDoc();
    current.current.url = "https://new.invalid";
    current.vars = [{ enabled: true, name: "token", value: "new" }];
    current.history = [{ ...old, id: "new", at: 2, request: current.current }];
    const merged = mergeLoadedDocument(stored, baseline, current);
    expect(merged.current.url).toBe("https://new.invalid");
    expect(merged.vars).toEqual(current.vars);
    expect(merged.history.map((item) => item.id)).toEqual(["new", "old"]);
    expect(mergeLoadedDocument(stored, baseline, emptyDoc()).current.url).toBe("https://stored.invalid");
  });
  it("loads an empty store but rejects unreadable data rather than treating it as an empty history", async () => {
    await expect(loadDocument(async () => "")).resolves.toEqual(emptyDoc());
    await expect(loadDocument(async () => serializeDoc(emptyDoc()))).resolves.toEqual(emptyDoc());
    for (const raw of [
      "{broken",
      "null",
      "[]",
      '{"history":"bad"}',
      '{"history":[null]}',
      '{"current":{"url":42}}',
      '{"vars":[null]}',
      '{"version":99}',
    ]) {
      await expect(loadDocument(async () => raw)).rejects.toMatchObject({ code: "invalid" });
    }
    await expect(
      loadDocument(async () => {
        throw new Error("locked");
      }),
    ).rejects.toThrow("locked");
  });
  it("times out a stalled unlock and ignores a later result", async () => {
    vi.useFakeTimers();
    try {
      let finish!: (value: string) => void;
      const result = loadDocument(
        () =>
          new Promise<string>((resolve) => {
            finish = resolve;
          }),
        100,
      );
      const failure = expect(result).rejects.toBeInstanceOf(DocumentLoadError);
      await vi.advanceTimersByTimeAsync(100);
      await failure;
      finish(serializeDoc(emptyDoc()));
      await Promise.resolve();
    } finally {
      vi.useRealTimers();
    }
  });
});
