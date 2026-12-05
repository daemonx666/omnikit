// Media helpers: FFmpeg status, media info, local file URLs and model downloads.
import { Events } from "@wailsio/runtime";
import { isInApp } from "../../stores/settings";
import * as MediaService from "../../../bindings/github.com/daemonx666/omnikit/internal/media/service";
import * as ModelsService from "../../../bindings/github.com/daemonx666/omnikit/internal/models/service";
import * as LocalService from "../../../bindings/github.com/daemonx666/omnikit/internal/localfiles/service";
import type { Info as FFmpegInfo, Probe, ProgramStatus } from "../../../bindings/github.com/daemonx666/omnikit/internal/media/models";
import type { Status as ModelStatus } from "../../../bindings/github.com/daemonx666/omnikit/internal/models/models";

export type { FFmpegInfo, Probe, ProgramStatus, ModelStatus };

/** FFmpeg build info, or null when FFmpeg is not installed (or outside the app). */
export async function ffmpegInfo(): Promise<FFmpegInfo | null> {
  if (!isInApp()) return null;
  try {
    return await MediaService.MediaFFmpegInfo();
  } catch {
    return null;
  }
}

/** Streams and duration of a media file (via ffmpeg). Throws on unreadable files. */
export async function probeMedia(path: string): Promise<Probe | null> {
  return MediaService.MediaProbe(path);
}

/** Whether an external program ("ffmpeg", "whisper-cli") is available, and where OmniKit looks. */
export async function programStatus(name: string): Promise<ProgramStatus | null> {
  if (!isInApp()) return null;
  return MediaService.MediaProgram(name);
}

/** Use a specific executable for a program ("" = automatic). */
export async function setProgramPath(name: string, path: string): Promise<ProgramStatus> {
  return MediaService.MediaSetProgramPath(name, path);
}

/** URL the WebView can load a local file from (<video src>, fetch for models). */
export async function localUrl(path: string): Promise<string> {
  return LocalService.LocalURL(path);
}

/** Models of a group ("whisper", "remove-bg"…) with install state. */
export async function listModels(group: string): Promise<ModelStatus[]> {
  if (!isInApp()) return [];
  return (await ModelsService.ModelsList(group)) ?? [];
}
export const downloadModel = (id: string) => ModelsService.ModelsDownload(id);
export const cancelModel = (id: string) => ModelsService.ModelsCancel(id);
export const deleteModel = (id: string) => ModelsService.ModelsDelete(id);

export interface ModelProgress {
  id: string;
  done: number;
  total: number;
  progress: number;
  state: "downloading" | "verifying" | "done" | "failed" | "cancelled";
  error?: string;
}

/** Listen to model download progress. Returns an unsubscribe function. */
export function onModelProgress(cb: (p: ModelProgress) => void): () => void {
  if (!isInApp()) return () => {};
  return Events.On("models:progress", (ev: { data: ModelProgress }) => cb(ev.data));
}

/** "1:02:03" / "2:03" */
export function formatDuration(seconds: number): string {
  if (!Number.isFinite(seconds) || seconds < 0) return "—";
  const s = Math.round(seconds);
  const h = Math.floor(s / 3600);
  const m = Math.floor((s % 3600) / 60);
  const sec = String(s % 60).padStart(2, "0");
  return h ? `${h}:${String(m).padStart(2, "0")}:${sec}` : `${m}:${sec}`;
}
