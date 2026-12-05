import type { FindRequest, FindResult } from "./find";

/** The slice of the Worker API we use, so tests can plug in a fake. */
export interface WorkerLike {
  postMessage(m: FindRequest): void;
  terminate(): void;
  onmessage: ((e: { data: FindResult }) => void) | null;
  onerror: ((e: unknown) => void) | null;
}

export class FindTimeoutError extends Error {
  constructor() {
    super("timeout");
  }
}
export class FindSupersededError extends Error {
  constructor() {
    super("superseded");
  }
}

/**
 * Runs one find/replace job at a time in a Web Worker. A job that exceeds `timeoutMs` (catastrophic backtracking)
 * or that is replaced by a newer job kills the worker; a fresh one is created on demand.
 */
export class FindRunner {
  private worker: WorkerLike | null = null;
  private pending: { reject: (e: Error) => void; timer: ReturnType<typeof setTimeout> } | null = null;

  constructor(
    private factory: () => WorkerLike,
    private timeoutMs = 1000,
  ) {}

  private kill(reason: Error) {
    this.worker?.terminate();
    this.worker = null;
    if (this.pending) {
      clearTimeout(this.pending.timer);
      this.pending.reject(reason);
      this.pending = null;
    }
  }

  run(req: FindRequest): Promise<FindResult> {
    if (this.pending) this.kill(new FindSupersededError());
    return new Promise<FindResult>((resolve, reject) => {
      const worker = (this.worker ??= this.factory());
      const timer = setTimeout(() => this.kill(new FindTimeoutError()), this.timeoutMs);
      this.pending = { reject, timer };
      worker.onmessage = (e) => {
        if (this.worker !== worker || e.data.id !== req.id) return;
        clearTimeout(timer);
        this.pending = null;
        resolve(e.data);
      };
      worker.onerror = (e) => {
        if (this.worker !== worker) return;
        this.kill(new Error(e instanceof ErrorEvent ? e.message : "worker error"));
      };
      worker.postMessage(req);
    });
  }

  dispose() {
    this.kill(new FindSupersededError());
  }
}

export function createFindRunner(timeoutMs = 1000): FindRunner {
  return new FindRunner(
    () => new Worker(new URL("./find.worker.ts", import.meta.url), { type: "module" }) as unknown as WorkerLike,
    timeoutMs,
  );
}
