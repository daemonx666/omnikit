import { describe, expect, it } from "vitest";
import { createChatLifetime } from "./lifetime";
function deferred<T>() {
  let resolve!: (value: T) => void;
  const promise = new Promise<T>((yes) => {
    resolve = yes;
  });
  return { promise, resolve };
}
describe("chat async lifetime", () => {
  it("prevents late initialization or listener registration after unmount", async () => {
    const lifetime = createChatLifetime(),
      pending = deferred<string>();
    const current = lifetime.request("initialize");
    let attached = false;
    const initialize = (async () => {
      await pending.promise;
      if (current()) attached = true;
    })();
    lifetime.dispose();
    pending.resolve("ready");
    await initialize;
    expect(attached).toBe(false);
    expect(lifetime.active()).toBe(false);
  });
  it("allows only the latest conversation load and cancels it when starting a new chat", async () => {
    const lifetime = createChatLifetime(),
      old = deferred<string>(),
      recent = deferred<string>();
    let shown = "";
    const a = lifetime.request("open");
    const first = (async () => {
      const value = await old.promise;
      if (a()) shown = value;
    })();
    const b = lifetime.request("open");
    const second = (async () => {
      const value = await recent.promise;
      if (b()) shown = value;
    })();
    recent.resolve("new");
    await second;
    old.resolve("old");
    await first;
    expect(shown).toBe("new");
    const loading = lifetime.request("open");
    lifetime.invalidate("open");
    expect(loading()).toBe(false);
  });
  it("keeps independent request lanes and replacement component instances isolated", () => {
    const old = createChatLifetime(),
      replacement = createChatLifetime();
    const initial = old.request("initialize"),
      list = old.request("list");
    old.request("list");
    expect(initial()).toBe(true);
    expect(list()).toBe(false);
    const fresh = replacement.request("initialize");
    old.dispose();
    expect(initial()).toBe(false);
    expect(fresh()).toBe(true);
  });
});
