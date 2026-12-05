// Client for the Go task queue (internal/jobs). FileBatch.vue uses this;
// tools with a custom layout can use it directly.
import { Events } from "@wailsio/runtime";
import { isInApp } from "../../stores/settings";
import * as JobsService from "../../../bindings/github.com/daemonx666/omnikit/internal/jobs/service";

export type JobStatus = "queued" | "running" | "done" | "failed" | "cancelled";

export interface JobResult {
  outputs: string[];
  outSize: number;
  note?: string;
  data?: unknown;
}

export interface JobUpdate {
  batchId: string;
  index: number;
  status: JobStatus;
  progress: number;
  inSize: number;
  result?: JobResult;
  error?: string;
}

export interface StartOptions {
  toolId: string;
  files: string[];
  options?: unknown;
  /** Overrides the Settings output folder for this run ("" = Settings). */
  outputFolder?: string;
}

/** Start a batch; updates for it go to onUpdate. Returns the batch id and a stop-listening function. */
export async function startJob(opts: StartOptions, onUpdate: (u: JobUpdate) => void): Promise<{ batchId: string; unlisten: () => void }> {
  if (!isInApp()) throw new Error("File processing needs the desktop app.");
  // Subscribe before starting so no early update is missed; buffer until we know our id.
  let batchId = "";
  const early: JobUpdate[] = [];
  const unlisten = Events.On("jobs:update", (ev: { data: JobUpdate }) => {
    const u = ev.data;
    if (!batchId) early.push(u);
    else if (u.batchId === batchId) onUpdate(u);
  });
  try {
    batchId = await JobsService.Start({
      toolId: opts.toolId,
      files: opts.files,
      options: (opts.options ?? null) as never,
      outputFolder: opts.outputFolder ?? "",
    });
  } catch (e) {
    unlisten();
    throw e;
  }
  for (const u of early) if (u.batchId === batchId) onUpdate(u);
  return { batchId, unlisten };
}

export const cancelJob = (batchId: string) => JobsService.Cancel(batchId);
export const retryJob = (batchId: string, index: number) => JobsService.Retry(batchId, index);
export const forgetJob = (batchId: string) => JobsService.Forget(batchId);
