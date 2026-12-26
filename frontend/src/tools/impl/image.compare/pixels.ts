export const maxPixels = 10_000_000;
export function fits(x: number, y: number) {
  return x > 0 && y > 0 && x <= 8192 && y <= 8192 && x * y <= maxPixels;
}

export interface Raster {
  width: number;
  height: number;
  data: Uint8ClampedArray;
}
// Compare decoded RGBA at native resolution; never rescale one version to match the other.
export function highlight(a: Raster, b: Raster, threshold: number) {
  const width = Math.max(a.width, b.width),
    height = Math.max(a.height, b.height);
  if (!fits(width, height)) throw Error("size");
  const data = new Uint8ClampedArray(width * height * 4);
  let changed = 0,
    matched = 0;
  for (let y = 0; y < height; y++) {
    for (let x = 0; x < width; x++) {
      const insideA = x < a.width && y < a.height,
        insideB = x < b.width && y < b.height;
      if (!insideA && !insideB) continue;
      const i = (y * a.width + x) * 4,
        j = (y * b.width + x) * 4,
        k = (y * width + x) * 4;
      // Missing coordinates always count, even if the other image is transparent.
      if (
        !insideA ||
        !insideB ||
        Math.abs(a.data[i] - b.data[j]) > threshold ||
        Math.abs(a.data[i + 1] - b.data[j + 1]) > threshold ||
        Math.abs(a.data[i + 2] - b.data[j + 2]) > threshold ||
        Math.abs(a.data[i + 3] - b.data[j + 3]) > threshold
      ) {
        changed++;
        data[k] = 245;
        data[k + 1] = 48;
        data[k + 2] = 102;
        data[k + 3] = 255;
      } else {
        matched++;
        const gray = 185 + Math.round((a.data[i] * 0.299 + a.data[i + 1] * 0.587 + a.data[i + 2] * 0.114) * 0.245);
        data[k] = data[k + 1] = data[k + 2] = gray;
        data[k + 3] = a.data[i + 3];
      }
    }
  }
  return { changed, total: matched + changed, width, height, data };
}
