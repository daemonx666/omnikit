/** The history service accepts at most 500 entries per request. */
export const MAX_HISTORY_PAGE = 500;

export interface HistoryPage<T> {
  items: T[];
  more: boolean;
}

/** Rebuild the requested window without publishing partially refreshed pages. */
export async function readHistoryWindow<T extends { id: number }>(
  size: number,
  fetchPage: (offset: number, limit: number) => Promise<HistoryPage<T>>,
  current: () => boolean,
  first?: HistoryPage<T>,
  selectedId: () => number | null = () => null,
): Promise<HistoryPage<T> | null> {
  const items: T[] = [];
  const seen = new Set<number>();
  let offset = 0;
  let more = true;
  // A pin/unpin or new item can move the selected entry beyond the visible window.
  // Search a bounded additional range only when that selection would otherwise disappear.
  const retainLimit = Math.max(5_000, size + MAX_HISTORY_PAGE);
  while (more) {
    const retainId = selectedId();
    if (offset >= size && (retainId === null || seen.has(retainId) || offset >= retainLimit)) break;
    const limit = offset < size ? size - offset : retainLimit - offset;
    const page = offset === 0 && first ? first : await fetchPage(offset, Math.min(MAX_HISTORY_PAGE, limit));
    if (!current()) return null;
    for (const item of page.items) {
      if (!seen.has(item.id)) {
        seen.add(item.id);
        items.push(item);
      }
    }
    offset += page.items.length;
    more = page.more && page.items.length > 0;
  }
  return { items, more };
}
