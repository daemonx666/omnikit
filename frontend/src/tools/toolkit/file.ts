import { locale } from "../../i18n/i18n";
import { isInApp } from "../../stores/settings";
import * as FileService from "../../../bindings/github.com/daemonx666/omnikit/internal/filesvc/service";

async function toBase64(data: string | Blob | Uint8Array): Promise<string> {
  const bytes =
    typeof data === "string"
      ? new TextEncoder().encode(data)
      : data instanceof Uint8Array
        ? data
        : new Uint8Array(await data.arrayBuffer());
  let bin = "";
  for (let i = 0; i < bytes.length; i += 0x8000) bin += String.fromCharCode(...bytes.subarray(i, i + 0x8000));
  return btoa(bin);
}

/**
 * Save output through the native "Save As" dialog. Returns the saved path,
 * or null if the user cancelled. Outside the app (vite dev) it falls back to a browser download.
 */
export async function saveFile(defaultName: string, data: string | Blob | Uint8Array): Promise<string | null> {
  if (isInApp()) {
    const b64 = await toBase64(data);
    const path = await FileService.SaveFile(defaultName, b64);
    return path || null;
  }
  const blob = data instanceof Blob ? data : new Blob([data as BlobPart]);
  const a = document.createElement("a");
  a.href = URL.createObjectURL(blob);
  a.download = defaultName;
  a.click();
  setTimeout(() => URL.revokeObjectURL(a.href), 1000);
  return defaultName;
}

/** Let the user pick a local text file and return its contents (read in the WebView, nothing uploaded). */
export function pickTextFile(
  accept = ".txt,.json,.md,.csv,.xml,.yaml,.yml,.toml,.sql,.log",
  limit?: number,
): Promise<{ name: string; text: string } | null> {
  return new Promise((resolve, reject) => {
    const input = document.createElement("input");
    input.type = "file";
    input.accept = accept;
    input.onchange = async () => {
      const f = input.files?.[0];
      if (!f) return resolve(null);
      try {
        if (limit && f.size > limit)
          throw Error(locale.value === "en" ? "File exceeds " + limit / 1e6 + " MB" : "文件超过 " + limit / 1e6 + " MB");
        const text = limit ? new TextDecoder("utf-8", { fatal: true }).decode(await f.arrayBuffer()) : await f.text();
        resolve({ name: f.name, text });
      } catch (e) {
        reject(e);
      }
    };
    input.oncancel = () => resolve(null);
    input.click();
  });
}
