import { reactive } from "vue";
import { Clipboard } from "@wailsio/runtime";
import { detect, type Detection } from "../lib/detect";
import { settings } from "./settings";

export const clipboard = reactive<{ text: string; detection: Detection | null }>({ text: "", detection: null });
let dismissed = "";

/** Read the clipboard (Wails runtime) and detect its type. Silent outside Wails. */
export async function checkClipboard() {
  if (!settings.clipboardDetect) {
    clipboard.detection = null;
    return;
  }
  let text = "";
  try {
    text = (await Clipboard.Text()) ?? "";
  } catch {
    return;
  }
  if (text === dismissed) return;
  clipboard.text = text;
  clipboard.detection = detect(text);
}

export function dismissClipboard() {
  dismissed = clipboard.text;
  clipboard.detection = null;
}
