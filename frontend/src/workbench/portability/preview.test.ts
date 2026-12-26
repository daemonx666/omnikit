import { describe, expect, it } from "vitest";
import type { Entry } from "../store";
import { previewSnapshots, type Compare } from "./preview";

const note = (title: string, updatedAt: number, id = "one"): Entry => ({
  kind: "note",
  id,
  title,
  updatedAt,
  createdAt: 1,
  body: "",
  data: {},
  nextAt: 0,
  dueAt: 0,
  done: false,
  archived: false,
});
const compare: Compare = ([old], [incoming]) => ({
  accepted: [],
  conflicts: old.title !== incoming.title ? [old.id] : [],
});

describe("sync folder preview", () => {
  it("resolves old conflicts regardless of directory order", async () => {
    const a = [note("A", 2)],
      b = [note("B", 2)],
      c = [note("latest", 3)];
    for (const order of [
      [a, b, c],
      [b, c, a],
      [c, a, b],
      [b, a, c],
    ]) {
      expect(await previewSnapshots([], order, compare)).toEqual({ accepted: c, conflicts: [] });
    }
  });
  it("keeps the newest conflict out of pending changes, including local collisions", async () => {
    const local = [note("A", 3), note("unchanged", 9, "three")];
    const added = note("New", 2, "two");
    const batches = [
      [note("B", 3), added],
      [note("A", 3), note("older", 8, "three")],
    ];
    expect(await previewSnapshots(local, batches, compare)).toEqual({ accepted: [added], conflicts: ["one"] });
    expect(local[0].title).toBe("A");
    expect(await previewSnapshots([], [[note("A", 3)], [note("B", 3)], [note("B", 3)]], compare)).toEqual({
      accepted: [],
      conflicts: ["one"],
    });
  });
  it("does not return partial changes after a later file fails", async () => {
    async function* broken() {
      yield [note("A", 2)];
      throw Error("incomplete");
    }
    await expect(previewSnapshots([], broken(), compare)).rejects.toThrow("incomplete");
  });
  it("bounds the total pending set across many files", async () => {
    const tooMany = Array.from({ length: 10001 }, (_, i) => note("note", 2, String(i)));
    await expect(previewSnapshots([], [tooMany.slice(0, 5000), tooMany.slice(5000)], compare)).rejects.toThrow(
      "WORKSPACE_SNAPSHOT_LIMIT",
    );
  });
});
