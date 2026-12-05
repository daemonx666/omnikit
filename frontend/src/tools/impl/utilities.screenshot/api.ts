// Thin wrapper over the Go service; every call is a no-op outside the desktop app.
import { Events } from "@wailsio/runtime";
import { isInApp } from "../../../stores/settings";
import * as Svc from "../../../../bindings/github.com/daemonx666/omnikit/internal/tools/capturetools/service";
import type { Capture, CaptureResult, PickResult, ScreenshotInfo } from "../../../../bindings/github.com/daemonx666/omnikit/internal/tools/capturetools/models";

export type { Capture, CaptureResult, PickResult, ScreenshotInfo };

export const NO_INFO: ScreenshotInfo = { platform: "", supported: false, canWindow: false, needsPermission: false };

export async function info(): Promise<ScreenshotInfo> {
  return isInApp() ? await Svc.ScreenshotInfo() : NO_INFO;
}
export async function capture(mode: "region" | "window" | "full", delaySec: number): Promise<CaptureResult> {
  return Svc.ScreenshotCapture(mode, delaySec);
}
export async function takePending(): Promise<CaptureResult | null> {
  return isInApp() ? await Svc.ScreenshotTakePending() : null;
}
export async function openPermissionSettings(): Promise<void> {
  if (isInApp()) await Svc.ScreenshotOpenPermissionSettings();
}
export async function saveTemp(blob: Blob): Promise<Capture> {
  const bytes = new Uint8Array(await blob.arrayBuffer());
  let bin = "";
  for (let i = 0; i < bytes.length; i += 0x8000) bin += String.fromCharCode(...bytes.subarray(i, i + 0x8000));
  return Svc.ScreenshotSaveTemp(btoa(bin));
}
export async function pin(path: string, width: number, height: number): Promise<void> {
  await Svc.ScreenshotPin(path, width, height);
}
export async function overlayRegion(id: string, x0: number, y0: number, x1: number, y1: number): Promise<void> {
  await Svc.ScreenshotOverlayRegion(id, x0, y0, x1, y1);
}
export async function overlayPick(id: string, fx: number, fy: number): Promise<void> {
  await Svc.ScreenshotOverlayPick(id, fx, fy);
}
export async function overlayCancel(id: string): Promise<void> {
  if (isInApp()) await Svc.ScreenshotOverlayCancel(id);
}

/** A capture started by the global shortcut finished: call takePending(). */
export function onCaptureResult(cb: () => void): () => void {
  if (!isInApp()) return () => {};
  return Events.On("capture:result", () => cb());
}

/** Load a local PNG/JPEG as an object URL (the caller revokes it). */
export async function fileObjectUrl(path: string, readBytes: (p: string) => Promise<Uint8Array>): Promise<string> {
  const bytes = await readBytes(path);
  return URL.createObjectURL(new Blob([bytes as BlobPart], { type: "image/png" }));
}
