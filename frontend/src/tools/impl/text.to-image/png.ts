export function canvasToBlob(canvas: HTMLCanvasElement): Promise<Blob> {
  return new Promise((resolve, reject) => {
    canvas.toBlob((b) => (b ? resolve(b) : reject(new Error("PNG encoding failed"))), "image/png");
  });
}

export const canCopyImage = (): boolean => typeof ClipboardItem !== "undefined" && !!navigator.clipboard?.write;

/**
 * Copy a PNG to the clipboard. The blob is passed as a promise so the copy still counts as part of the
 * click even though rendering at full resolution takes a moment (required by Safari / WebKit).
 */
export async function copyPng(blob: Promise<Blob>): Promise<boolean> {
  if (!canCopyImage()) return false;
  try {
    await navigator.clipboard.write([new ClipboardItem({ "image/png": blob })]);
    return true;
  } catch {
    return false;
  }
}

export function safeFileName(name: string, fallback: string): string {
  const n = name.replace(/[\\/:*?"<>|\u0000-\u001f]/g, "_").trim().slice(0, 40);
  return n || fallback;
}
