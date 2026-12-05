export interface RichDeps {
  /** Select all content of the node. */
  select(node: Node): void;
  clearSelection(): void;
  /** document.execCommand("copy"); false when it did not work. */
  execCopy(): boolean;
  /** navigator.clipboard.write with text/html and text/plain. Rejects if unsupported. */
  writeClipboard(html: string, plain: string): Promise<void>;
}

export const domDeps: RichDeps = {
  select(node) {
    const range = document.createRange();
    range.selectNodeContents(node);
    const sel = window.getSelection();
    sel?.removeAllRanges();
    sel?.addRange(range);
  },
  clearSelection() {
    window.getSelection()?.removeAllRanges();
  },
  execCopy() {
    try {
      return document.execCommand("copy");
    } catch {
      return false;
    }
  },
  async writeClipboard(html, plain) {
    if (typeof ClipboardItem === "undefined" || !navigator.clipboard?.write) throw new Error("Clipboard API not available");
    await navigator.clipboard.write([
      new ClipboardItem({
        "text/html": new Blob([html], { type: "text/html" }),
        "text/plain": new Blob([plain], { type: "text/plain" }),
      }),
    ]);
  },
};

export type RichCopyMethod = "selection" | "clipboard-api" | "failed";

/**
 * Copy rendered HTML as rich text: select the preview node and run the browser's own copy
 * (works in WebViews where the async clipboard API is restricted), falling back to a text/html ClipboardItem.
 */
export async function copyRich(node: Node, html: string, plain: string, deps: RichDeps = domDeps): Promise<RichCopyMethod> {
  try {
    deps.select(node);
    if (deps.execCopy()) return "selection";
  } catch {
    /* fall through to the clipboard API */
  } finally {
    deps.clearSelection();
  }
  try {
    await deps.writeClipboard(html, plain);
    return "clipboard-api";
  } catch {
    return "failed";
  }
}
