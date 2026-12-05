import { describe, expect, it, vi } from "vitest";
import { buildRegex, escapeRegex, findMatches, runFind, toPieces, type FindOptions, type FindRequest, type FindResult } from "./find";
import { FindRunner, FindSupersededError, FindTimeoutError, type WorkerLike } from "./runner";

const base: FindOptions = { regex: false, caseSensitive: false, wholeWord: false, multiline: false };
const req = (pattern: string, text: string, o: Partial<FindOptions> = {}, replacement = ""): FindRequest => ({
  id: 1,
  text,
  pattern,
  replacement,
  options: { ...base, ...o },
});
const ok = (r: FindResult) => {
  if (!r.ok) throw new Error(r.error);
  return r;
};

describe("plain text", () => {
  it("escapes special characters", () => {
    const r = ok(runFind(req("a.b*c", "a.b*c axbbc", {}, "X")));
    expect(r.count).toBe(1);
    expect(r.replaced).toBe("X axbbc");
    expect(escapeRegex("(a)")).toBe("\\(a\\)");
    expect(ok(runFind(req("a-b/c", "a-b/c", {}, "X"))).replaced).toBe("X");
  });
  it("is case-insensitive unless asked", () => {
    expect(ok(runFind(req("hello", "Hello HELLO hello"))).count).toBe(3);
    expect(ok(runFind(req("hello", "Hello HELLO hello", { caseSensitive: true }))).count).toBe(1);
  });
  it("replacement is literal, $ is not special", () => {
    expect(ok(runFind(req("a", "banana", {}, "$1$&$$"))).replaced).toBe("b$1$&$$n$1$&$$n$1$&$$");
  });
  it("whole word works with letters, digits and CJK", () => {
    expect(ok(runFind(req("cat", "cat concat cat_ cat.", { wholeWord: true }))).count).toBe(2);
    expect(ok(runFind(req("猫", "猫 小猫", { wholeWord: true }))).count).toBe(1);
    expect(ok(runFind(req("a.b", "a.b xa.b", { wholeWord: true }))).count).toBe(1);
  });
  it("empty pattern matches nothing", () => {
    const r = ok(runFind(req("", "abc")));
    expect(r.count).toBe(0);
    expect(r.replaced).toBe("abc");
  });
  it("handles Unicode and emoji", () => {
    const r = ok(runFind(req("😀", "a😀b😀", {}, "!")));
    expect(r.count).toBe(2);
    expect(r.replaced).toBe("a!b!");
  });
});

describe("regex", () => {
  it("supports numbered and named groups", () => {
    const r1 = ok(runFind(req("(\\w+)@(\\w+)", "me@host", { regex: true }, "$2 at $1")));
    expect(r1.replaced).toBe("host at me");
    const r2 = ok(runFind(req("(?<y>\\d{4})-(?<m>\\d\\d)", "2024-05", { regex: true }, "$<m>/$<y>")));
    expect(r2.replaced).toBe("05/2024");
  });
  it("reports invalid patterns", () => {
    const r = runFind(req("(", "x", { regex: true }));
    expect(r.ok).toBe(false);
    if (!r.ok) expect(r.error).toMatch(/./);
  });
  it("multiline anchors", () => {
    expect(ok(runFind(req("^\\w", "ab\ncd", { regex: true }))).count).toBe(1);
    expect(ok(runFind(req("^\\w", "ab\ncd", { regex: true, multiline: true }))).count).toBe(2);
  });
  it("falls back to non-unicode mode for legacy escapes", () => {
    expect(ok(runFind(req("a\\-b", "a-b", { regex: true }))).count).toBe(1);
  });
  it("whole word wraps alternations safely", () => {
    expect(ok(runFind(req("cat|dog", "cat dogs dog", { regex: true, wholeWord: true }))).count).toBe(2);
  });
  it("does not loop forever on empty matches", () => {
    const r = ok(runFind(req("x*", "abc", { regex: true }, "-")));
    expect(r.ranges).toEqual([]);
    expect(r.replaced).toBe("-a-b-c-");
    expect(r.count).toBe(4);
  });
  it("caps highlight ranges but keeps counting", () => {
    const r = ok(runFind({ ...req("a", "a".repeat(10000)), maxRanges: 100 }));
    expect(r.count).toBe(10000);
    expect(r.ranges).toHaveLength(100);
    expect(r.truncated).toBe(true);
  });
  it("handles 1 MB of text", () => {
    const text = "hello world\n".repeat(90000);
    const t0 = performance.now();
    const r = ok(runFind(req("w(or)ld", text, { regex: true }, "$1")));
    expect(performance.now() - t0).toBeLessThan(3000);
    expect(r.count).toBe(90000);
  });
});

describe("pieces", () => {
  it("splits text around ranges", () => {
    const ranges = findMatches("a1b22c", buildRegex("\\d+", { ...base, regex: true })).ranges;
    expect(toPieces("a1b22c", ranges)).toEqual([
      { text: "a", hit: false },
      { text: "1", hit: true },
      { text: "b", hit: false },
      { text: "22", hit: true },
      { text: "c", hit: false },
    ]);
    expect(toPieces("", [])).toEqual([]);
  });
});

class FakeWorker implements WorkerLike {
  onmessage: WorkerLike["onmessage"] = null;
  onerror: WorkerLike["onerror"] = null;
  terminated = false;
  constructor(private respond: boolean) {}
  postMessage(m: FindRequest) {
    if (this.respond) queueMicrotask(() => this.onmessage?.({ data: runFind(m) }));
  }
  terminate() {
    this.terminated = true;
  }
}

describe("FindRunner", () => {
  it("returns worker results", async () => {
    const runner = new FindRunner(() => new FakeWorker(true), 500);
    const r = await runner.run(req("a", "aa"));
    expect(ok(r).count).toBe(2);
  });
  it("terminates the worker on timeout and recovers", async () => {
    vi.useFakeTimers();
    const workers: FakeWorker[] = [];
    const runner = new FindRunner(() => {
      const w = new FakeWorker(workers.length > 0); // first worker hangs
      workers.push(w);
      return w;
    }, 1000);
    const p = runner.run(req("(a+)+b", "aaaa"));
    const assertion = expect(p).rejects.toBeInstanceOf(FindTimeoutError);
    await vi.advanceTimersByTimeAsync(1001);
    await assertion;
    expect(workers[0].terminated).toBe(true);
    vi.useRealTimers();
    const r = await runner.run(req("a", "a"));
    expect(ok(r).count).toBe(1);
    expect(workers).toHaveLength(2);
  });
  it("supersedes a running job", async () => {
    const workers: FakeWorker[] = [];
    const runner = new FindRunner(() => {
      const w = new FakeWorker(workers.length > 0);
      workers.push(w);
      return w;
    }, 5000);
    const first = runner.run({ ...req("a", "a"), id: 1 });
    const firstAssertion = expect(first).rejects.toBeInstanceOf(FindSupersededError);
    const second = runner.run({ ...req("a", "aa"), id: 2 });
    await firstAssertion;
    expect(workers[0].terminated).toBe(true);
    expect(ok(await second).count).toBe(2);
    runner.dispose();
  });
});
