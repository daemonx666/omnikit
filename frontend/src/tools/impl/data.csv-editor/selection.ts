// A virtualized sheet does not keep every row in the renderer. Only apply a
// range once every requested stable ID has arrived for the same view.
export async function rowRange(
  from: number,
  to: number,
  read: (offset: number, count: number) => Promise<number[]>,
  current: () => boolean,
): Promise<Set<number> | null> {
  const start = Math.min(from, to),
    end = Math.max(from, to);
  if (!Number.isSafeInteger(start) || start < 0 || !Number.isSafeInteger(end)) throw Error("csv_row_ids_range");
  const ids = new Set<number>();
  for (let offset = start; offset <= end;) {
    if (!current()) return null;
    const n = Math.min(end - offset + 1, 10000);
    const chunk = await read(offset, n);
    if (!current()) return null;
    if (chunk.length !== n) throw Error("csv_row_ids_changed");
    for (const id of chunk) ids.add(id);
    offset += n;
  }
  if (ids.size !== end - start + 1) throw Error("csv_row_ids_changed");
  return ids;
}
