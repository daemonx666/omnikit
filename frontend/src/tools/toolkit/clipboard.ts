import { Clipboard } from "@wailsio/runtime";

/** Copy text using the native clipboard in the app, or the browser API in dev. */
export async function copyText(text: string): Promise<void> {
  try {
    await Clipboard.SetText(text);
  } catch {
    if (!navigator.clipboard?.writeText) throw new Error("Clipboard unavailable");
    await navigator.clipboard.writeText(text);
  }
}

export async function readText(): Promise<string> {
  try {
    return await Clipboard.Text();
  } catch {
    return (await navigator.clipboard?.readText?.()) ?? "";
  }
}
