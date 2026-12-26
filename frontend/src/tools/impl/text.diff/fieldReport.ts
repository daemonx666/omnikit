import type { FieldChange } from "./fields";

export type FieldFilter = "all" | FieldChange["kind"];
export function fieldCounts(changes: readonly FieldChange[]) {
  const counts = { all: changes.length, add: 0, remove: 0, change: 0 };
  for (const row of changes) counts[row.kind]++;
  return counts;
}
export function filterFields(changes: readonly FieldChange[], filter: FieldFilter, keyword: string) {
  const term = keyword.trim().toLowerCase();
  if (filter === "all" && !term) return changes;
  return changes.filter(
    (row) => (filter === "all" || row.kind === filter) && (!term || row.path.toLowerCase().includes(term)),
  );
}

// before/after are complete JSON values produced by compareJsonFields.
// Avoid a JSON.parse/stringify round trip here: Number loses bits in large IDs.
export function fieldReport(changes: readonly FieldChange[]) {
  if (!changes.length) return "[]\n";
  return (
    "[\n" +
    changes
      .map((row) => {
        const keys = ['"path": ' + JSON.stringify(row.path), '"kind": ' + JSON.stringify(row.kind)];
        if (row.before !== undefined) keys.push('"before": ' + row.before);
        if (row.after !== undefined) keys.push('"after": ' + row.after);
        return "  { " + keys.join(", ") + " }";
      })
      .join(",\n") +
    "\n]\n"
  );
}
