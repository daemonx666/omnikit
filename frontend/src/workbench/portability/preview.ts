import type { Entry } from "../store";

export type Compare = (local: Entry[], incoming: Entry[]) => { accepted: Entry[]; conflicts: string[] };

// Snapshots are named by ciphertext hash, so their order conveys no time information.
// Retain only the highest revision of each changed record. Equal-time differences
// remain unresolved until a strictly newer revision is available.
export async function previewSnapshots(local: Entry[], batches: AsyncIterable<Entry[]> | Iterable<Entry[]>, compare: Compare) {
  const initial = new Map(local.map((e) => [e.id, e]));
  const changed = new Map<string, Entry>();
  const conflicts = new Set<string>();
  const sizes = new Map<string, number>();
  const encoder = new TextEncoder();
  let bytes = 0;
  for await (const batch of batches) {
    for (const row of batch) {
      const old = changed.get(row.id) ?? initial.get(row.id);
      if (old && old.updatedAt >= row.updatedAt) {
        if (old.updatedAt === row.updatedAt && compare([old], [row]).conflicts.length) conflicts.add(row.id);
        continue;
      }
      const size = encoder.encode(JSON.stringify(row)).byteLength;
      bytes += size - (sizes.get(row.id) ?? 0);
      if (bytes > 10 * 1024 * 1024 || (!changed.has(row.id) && changed.size >= 10000)) {
        throw Error("WORKSPACE_SNAPSHOT_LIMIT");
      }
      sizes.set(row.id, size);
      changed.set(row.id, row);
      conflicts.delete(row.id);
    }
  }
  return {
    accepted: Array.from(changed.values()).filter((e) => !conflicts.has(e.id)),
    conflicts: Array.from(conflicts).sort(),
  };
}
