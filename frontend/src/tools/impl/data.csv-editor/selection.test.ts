import { describe, expect, it } from "vitest";
import { rowRange } from "./selection";

describe("CSV selections beyond the rendered viewport", () => {
  it("reads every stable ID, including chunks skipped by a scroll jump", async () => {
    const reads: number[][] = [];
    const selected = await rowRange(
      20500,
      3,
      async (offset, count) => {
        reads.push([offset, count]);
        return Array.from({ length: count }, (_, i) => 51000 - 2 * (offset + i));
      },
      () => true,
    );
    expect(reads).toEqual([
      [3, 10000],
      [10003, 10000],
      [20003, 498],
    ]);
    expect(selected?.size).toBe(20498);
    expect(selected?.has(51000 - 2 * 5000)).toBe(true);
    expect(selected?.has(51000 - 2 * 20500)).toBe(true);
  });
  it("returns no partial selection after a newer request or a view change", async () => {
    let active = true;
    expect(
      await rowRange(
        0,
        500,
        async () => {
          active = false;
          return [1];
        },
        () => active,
      ),
    ).toBeNull();
  });
  it("rejects incomplete and duplicate IDs without modifying the selected rows", async () => {
    for (const ids of [[1], [1, 1]])
      await expect(
        rowRange(
          0,
          1,
          async () => ids,
          () => true,
        ),
      ).rejects.toThrow("csv_row_ids_changed");
    await expect(
      rowRange(
        -2,
        3,
        async () => [],
        () => true,
      ),
    ).rejects.toThrow("csv_row_ids_range");
  });
});
