/** Draft storage for the editor. Drafts above this many characters are not saved (localStorage is ~5 MB in total). */
export const DRAFT_LIMIT = 1_000_000;
export const DRAFT_KEY = "omnikit.tool.text.markdown.draft";

export interface StorageLike {
  getItem(k: string): string | null;
  setItem(k: string, v: string): void;
  removeItem(k: string): void;
}

export type SaveResult = "saved" | "too-large" | "failed";

export function loadDraft(storage: StorageLike = localStorage, key = DRAFT_KEY): string {
  try {
    return storage.getItem(key) ?? "";
  } catch {
    return "";
  }
}

export function saveDraft(text: string, storage: StorageLike = localStorage, key = DRAFT_KEY): SaveResult {
  if (text.length > DRAFT_LIMIT) return "too-large";
  try {
    if (text) {storage.setItem(key,text);if(typeof localStorage!=="undefined"&&storage===localStorage&&key===DRAFT_KEY)storage.setItem("omnikit.md.updatedAt",String(Date.now()))}
    else storage.removeItem(key);
    return "saved";
  } catch {
    return "failed"; // quota exceeded or storage unavailable
  }
}
