// Thin wrapper over the Go services; no-ops outside the desktop app.
import { Events } from "@wailsio/runtime";
import { isInApp } from "../../../stores/settings";
import * as Svc from "../../../../bindings/github.com/daemonx666/omnikit/internal/tools/aisystools/service";
import * as Capture from "../../../../bindings/github.com/daemonx666/omnikit/internal/tools/capturetools/service";
import type { AskScreenResult } from "../../../../bindings/github.com/daemonx666/omnikit/internal/tools/aisystools/models";

export type { AskScreenResult };

export const capture = async (): Promise<AskScreenResult | null> => (isInApp() ? await Svc.AiAskScreenCapture() : null);
export const takePending = async (): Promise<AskScreenResult | null> => (isInApp() ? await Svc.AiAskScreenTakePending() : null);
export async function openScreenRecordingSettings(): Promise<void> {
  if (isInApp()) await Capture.ScreenshotOpenPermissionSettings();
}
/** A capture started by the global shortcut finished: call takePending(). */
export function onCaptured(cb: () => void): () => void {
  if (!isInApp()) return () => {};
  return Events.On("askscreen:capture", () => cb());
}
