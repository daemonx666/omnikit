import { runFind, type FindRequest } from "./find";

// Regex work runs here so a catastrophic pattern can be killed by terminating the worker.
const ctx = self as unknown as { onmessage: ((e: MessageEvent<FindRequest>) => void) | null; postMessage(m: unknown): void };
ctx.onmessage = (e) => ctx.postMessage(runFind(e.data));
