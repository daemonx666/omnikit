// A multi-step AI job (map-reduce summary, chunked translation, batch extraction):
// progress, cancellation, accumulated usage, streamed text.
import { getCurrentInstance, onUnmounted, ref, shallowRef } from "vue";
import { AiError, streamAI, type AiRequest } from "../../toolkit/ai";

export interface TaskHelpers {
  signal: AbortSignal;
  /** Send one request; with `stream` the deltas are appended to the task's text. Returns the full answer. */
  ask(req: AiRequest, opts?: { stream?: boolean }): Promise<string>;
  setText(s: string): void;
  append(s: string): void;
  progress(done: number, total: number, label?: string): void;
}

export interface TaskProgress {
  done: number;
  total: number;
  label: string;
}

export function useAiTask() {
  const text = ref("");
  const running = ref(false);
  const error = shallowRef<AiError | null>(null);
  const cancelled = ref(false);
  const usage = ref({ inputTokens: 0, outputTokens: 0 });
  const progress = ref<TaskProgress | null>(null);
  let ctrl: AbortController | null = null;

  /** Runs `fn`; resolves true when it completed, false when it failed or was stopped (see `error`, `cancelled`). */
  async function run(fn: (h: TaskHelpers) => Promise<void>): Promise<boolean> {
    stop();
    const mine = new AbortController();
    ctrl = mine;
    text.value = "";
    error.value = null;
    cancelled.value = false;
    usage.value = { inputTokens: 0, outputTokens: 0 };
    progress.value = null;
    running.value = true;
    const live = () => ctrl === mine;
    const helpers: TaskHelpers = {
      signal: mine.signal,
      async ask(req, opts = {}) {
        if (mine.signal.aborted) throw new AiError("AI_CANCELLED", "");
        const r = await streamAI(req, {
          signal: mine.signal,
          onDelta: opts.stream
            ? (d) => {
                if (live()) text.value += d;
              }
            : undefined,
        });
        if (live() && r.usage) {
          usage.value = { inputTokens: usage.value.inputTokens + (r.usage.inputTokens || 0), outputTokens: usage.value.outputTokens + (r.usage.outputTokens || 0) };
        }
        return r.text;
      },
      setText: (s) => {
        if (live()) text.value = s;
      },
      append: (s) => {
        if (live()) text.value += s;
      },
      progress: (done, total, label = "") => {
        if (live()) progress.value = { done, total, label };
      },
    };
    try {
      await fn(helpers);
      return !mine.signal.aborted;
    } catch (e) {
      if (live()) {
        const err = e instanceof AiError ? e : new AiError("AI_ERROR", String((e as Error)?.message ?? e));
        if (err.code === "AI_CANCELLED") cancelled.value = true;
        else error.value = err;
      }
      return false;
    } finally {
      if (live()) {
        running.value = false;
        progress.value = null;
        ctrl = null;
      }
    }
  }
  function stop() {
    ctrl?.abort();
  }
  if (getCurrentInstance()) onUnmounted(stop);
  return { text, running, error, cancelled, usage, progress, run, stop };
}
