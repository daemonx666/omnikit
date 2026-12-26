import { it, expect } from "vitest";
import { fits, highlight } from "./pixels";
const raster = (width: number, height: number, values: number[] = []) => ({
  width,
  height,
  data: values.length ? new Uint8ClampedArray(values) : new Uint8ClampedArray(width * height * 4),
});
it("compares all four channels with inclusive tolerance", () => {
  const a = raster(2, 1, [0, 12, 0, 255, 2, 0, 0, 100]);
  const b = raster(2, 1, [0, 10, 0, 255, 2, 0, 0, 95]);
  expect(highlight(a, a, 0).changed).toBe(0);
  expect(highlight(a, b, 0).changed).toBe(2);
  expect(highlight(a, b, 2).changed).toBe(1);
  expect(highlight(a, b, 5).changed).toBe(0);
});
it("counts only coordinates that exist in at least one image", () => {
  const a = raster(1, 2),
    b = raster(2, 1);
  expect(highlight(a, b, 255)).toMatchObject({ changed: 2, total: 3, width: 2, height: 2 });
  expect(highlight(a, b, 255).data.slice(12)).toEqual(new Uint8ClampedArray(4));
});
it("limits combined canvas dimensions before allocating it", () => {
  expect(fits(3840, 2160)).toBe(true);
  expect(fits(0, 0)).toBe(false);
  expect(() => highlight(raster(8192, 1), raster(1, 8192), 0)).toThrow("size");
});
