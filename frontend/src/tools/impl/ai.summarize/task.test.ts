import { beforeEach, describe, expect, it, vi } from "vitest";

const calls: { req: unknown; signal?: AbortSignal }[] = [];
let impl: (req: any, opts: any) => Promise<any>;
vi.mock("../../toolkit/ai", () => {
  class AiError extends Error {
    constructor(
      public code: string,
      message: string,
    ) {
      super(message);
    }
  }
  return {
    AiError,
    streamAI: (req: unknown, opts: { signal?: AbortSignal }) => {
      calls.push({ req, signal: opts.signal });
      return impl(req, opts);
    },
  };
});

import { useAiTask } from "./task";
import { AiError } from "../../toolkit/ai";

beforeEach(() => {
  calls.length = 0;
  impl = async (_req, opts) => {
    opts.onDelta?.("he");
    opts.onDelta?.("llo");
    return { text: "hello", usage: { inputTokens: 3, outputTokens: 2 } };
  };
});

describe("useAiTask", () => {
  it("streams text, sums usage and reports progress", async () => {
    const task = useAiTask();
    const seen: number[] = [];
    const ok = await task.run(async (h) => {
      h.progress(0, 2);
      seen.push(task.progress.value!.done);
      await h.ask({ messages: [] }, { stream: true });
      h.append("\n");
      h.progress(1, 2, "x");
      seen.push(task.progress.value!.done);
      expect(await h.ask({ messages: [] })).toBe("hello");
    });
    expect(ok).toBe(true);
    expect(seen).toEqual([0, 1]);
    expect(task.text.value).toBe("hello\n");
    expect(task.usage.value).toEqual({ inputTokens: 6, outputTokens: 4 });
    expect(task.running.value).toBe(false);
    expect(task.progress.value).toBeNull();
  });

  it("stores errors", async () => {
    impl = async () => {
      throw new AiError("AI_AUTH", "bad key");
    };
    const task = useAiTask();
    const ok = await task.run(async (h) => void (await h.ask({ messages: [] })));
    expect(ok).toBe(false);
    expect(task.error.value?.code).toBe("AI_AUTH");
    expect(task.cancelled.value).toBe(false);
  });

  it("wraps unexpected exceptions", async () => {
    const task = useAiTask();
    await task.run(async () => {
      throw new Error("boom");
    });
    expect(task.error.value?.code).toBe("AI_ERROR");
    expect(task.error.value?.message).toBe("boom");
  });

  it("stop cancels the running request and later steps", async () => {
    impl = (_req, opts) =>
      new Promise((_, reject) => opts.signal.addEventListener("abort", () => reject(new AiError("AI_CANCELLED", ""))));
    const task = useAiTask();
    let second = false;
    const p = task.run(async (h) => {
      await h.ask({ messages: [] });
      second = true;
    });
    await Promise.resolve();
    task.stop();
    expect(await p).toBe(false);
    expect(task.cancelled.value).toBe(true);
    expect(task.error.value).toBeNull();
    expect(second).toBe(false);
  });

  it("a new run replaces the old one", async () => {
    const task = useAiTask();
    await task.run(async (h) => void (await h.ask({ messages: [] }, { stream: true })));
    await task.run(async () => {});
    expect(task.text.value).toBe("");
  });
});
