// Helpers for the OFD viewer: page geometry and the SVG → JPEG step of the PDF export.

export const MM_PER_INCH = 25.4;

/** Pixel size of a page of `wMm × hMm` millimetres at `dpi`, capped so a huge page can't exhaust memory. */
export function canvasSize(wMm: number, hMm: number, dpi: number, maxPixels = 40_000_000): { w: number; h: number } {
  let w = (wMm / MM_PER_INCH) * dpi;
  let h = (hMm / MM_PER_INCH) * dpi;
  if (w * h > maxPixels) {
    const k = Math.sqrt(maxPixels / (w * h));
    w *= k;
    h *= k;
  }
  return { w: Math.max(1, Math.round(w)), h: Math.max(1, Math.round(h)) };
}

/** On-screen size of a page: zoom 1 = 96 dpi (CSS pixels). */
export function viewSize(wMm: number, hMm: number, zoom: number): { w: number; h: number } {
  return { w: Math.round((wMm / MM_PER_INCH) * 96 * zoom), h: Math.round((hMm / MM_PER_INCH) * 96 * zoom) };
}

/** Zoom that makes a page fit a box (width only when fitHeight is false). */
export function fitZoom(wMm: number, hMm: number, boxW: number, boxH: number, fitHeight: boolean): number {
  const base = viewSize(wMm, hMm, 1);
  if (!base.w || !base.h) return 1;
  const zw = boxW / base.w;
  const z = fitHeight ? Math.min(zw, boxH / base.h) : zw;
  return Math.max(0.1, Math.min(4, z));
}

export function svgToBlobUrl(svg: string): string {
  return URL.createObjectURL(new Blob([svg], { type: "image/svg+xml;charset=utf-8" }));
}

/** Render an SVG string to a JPEG data URL of the given pixel size (white background). */
export async function svgToJpeg(svg: string, w: number, h: number, quality = 0.92): Promise<string> {
  const url = svgToBlobUrl(svg);
  try {
    const img = new Image();
    img.decoding = "sync";
    await new Promise<void>((resolve, reject) => {
      img.onload = () => resolve();
      img.onerror = () => reject(new Error("The page could not be drawn"));
      img.src = url;
    });
    const canvas = document.createElement("canvas");
    canvas.width = w;
    canvas.height = h;
    const ctx = canvas.getContext("2d");
    if (!ctx) throw new Error("Canvas is not available");
    ctx.fillStyle = "#fff";
    ctx.fillRect(0, 0, w, h);
    ctx.drawImage(img, 0, 0, w, h);
    return canvas.toDataURL("image/jpeg", quality);
  } finally {
    URL.revokeObjectURL(url);
  }
}
