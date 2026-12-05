// Thin wrapper over the Go service; no-ops outside the desktop app.
import { isInApp } from "../../../stores/settings";
import * as Svc from "../../../../bindings/github.com/daemonx666/omnikit/internal/tools/aisystools/service";
import type { PinData, SelectionInfo } from "../../../../bindings/github.com/daemonx666/omnikit/internal/tools/aisystools/models";

export type { PinData, SelectionInfo };

/** What the translate float receives when the shortcut fires (mirrors aisystools.Selection). */
export interface SelectionData {
  text: string;
  source: "accessibility" | "copy" | "clipboard" | "none";
  needsPermission: boolean;
  error?: string;
}

export const NO_INFO: SelectionInfo = { platform: "", trusted: false, canOpenSettings: false };

export async function info(): Promise<SelectionInfo> {
  return isInApp() ? await Svc.AiSelectionInfo() : NO_INFO;
}
export async function openAccessibilitySettings(): Promise<void> {
  if (isInApp()) await Svc.AiSelectionOpenAccessibilitySettings();
}
export async function pin(d: PinData): Promise<void> {
  if (isInApp()) await Svc.AiSelectionPin(d);
}
