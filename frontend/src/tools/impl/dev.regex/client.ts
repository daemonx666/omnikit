import type { MatchRequest, MatchResponse } from "./matcher";

export const TIMEOUT_MS = 1000;
export type ClientResponse = MatchResponse | { ok: false; timeout: true; error: string };

let worker: Worker | null = null;

function spawn(): Worker {
  return new Worker(new URL("./worker.ts", import.meta.url), { type: "module" });
}

/**
 * Run a match in a worker. If it takes longer than the timeout the worker is terminated
 * (a catastrophic pattern cannot freeze the UI) and a fresh one is created for the next call.
 */
export function runInWorker(req: MatchRequest, timeoutMs = TIMEOUT_MS): Promise<ClientResponse> {
  return new Promise((resolve) => {
    const w = (worker ??= spawn());
    const id = Math.random();
    const timer = setTimeout(() => {
      w.terminate();
      if (worker === w) worker = null;
      resolve({ ok: false, timeout: true, error: "timeout" });
    }, timeoutMs);
    w.onmessage = (e: MessageEvent<{ id: number; res: MatchResponse }>) => {
      if (e.data.id !== id) return;
      clearTimeout(timer);
      resolve(e.data.res);
    };
    w.onerror = (e) => {
      clearTimeout(timer);
      w.terminate();
      if (worker === w) worker = null;
      resolve({ ok: false, error: e.message || "worker error" });
    };
    w.postMessage({ id, ...req });
  });
}

export function stopWorker() {
  worker?.terminate();
  worker = null;
}
