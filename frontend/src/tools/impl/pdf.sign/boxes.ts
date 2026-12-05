// Geometry for boxes placed on a page. Everything is in fractions (0..1) of the
// displayed page with the origin at the top-left, which is what the Go side expects.

export interface FBox {
  x: number;
  y: number;
  w: number;
  h: number;
}

export const clamp = (v: number, lo: number, hi: number) => Math.min(hi, Math.max(lo, v));

/** Keep a box inside the page. Size is kept unless it exceeds the page. */
export function keepInside(b: FBox): FBox {
  const w = clamp(b.w, 0, 1);
  const h = clamp(b.h, 0, 1);
  return { x: clamp(b.x, 0, 1 - w), y: clamp(b.y, 0, 1 - h), w, h };
}

export function moveBox(b: FBox, dx: number, dy: number): FBox {
  return keepInside({ ...b, x: b.x + dx, y: b.y + dy });
}

/**
 * Resize an image box to a new width keeping the image's aspect ratio
 * (imgAspect = pixel width / pixel height, pageAspect = page width / page height).
 * The top-left corner stays; the box shrinks if it would leave the page.
 */
export function resizeKeepAspect(b: FBox, width: number, imgAspect: number, pageAspect: number, minW = 0.03): FBox {
  const maxW = Math.min(1 - b.x, ((1 - b.y) * imgAspect) / pageAspect);
  const w = clamp(width, Math.min(minW, maxW), Math.max(maxW, minW));
  return { x: b.x, y: b.y, w, h: (w * pageAspect) / imgAspect };
}

/** The box covering a drag from (x0,y0) to (x1,y1), clipped to the page. */
export function dragBox(x0: number, y0: number, x1: number, y1: number): FBox {
  const ax = clamp(Math.min(x0, x1), 0, 1);
  const ay = clamp(Math.min(y0, y1), 0, 1);
  const bx = clamp(Math.max(x0, x1), 0, 1);
  const by = clamp(Math.max(y0, y1), 0, 1);
  return { x: ax, y: ay, w: bx - ax, h: by - ay };
}

/** Pointer position inside an element as page fractions. */
export function pointerFraction(clientX: number, clientY: number, rect: { left: number; top: number; width: number; height: number }) {
  return {
    x: clamp((clientX - rect.left) / rect.width, 0, 1),
    y: clamp((clientY - rect.top) / rect.height, 0, 1),
  };
}

/** Default box for a new image: `width` of the page wide, centred horizontally, in the upper-middle. */
export function defaultImageBox(imgAspect: number, pageAspect: number, width = 0.3): FBox {
  const b = resizeKeepAspect({ x: 0, y: 0, w: width, h: 0 }, width, imgAspect, pageAspect);
  return keepInside({ ...b, x: (1 - b.w) / 2, y: 0.4 });
}

/** True when a drag is too small to be a deliberate box (a click). */
export const isTinyBox = (b: FBox, pageW: number, pageH: number, minPx = 4) => b.w * pageW < minPx || b.h * pageH < minPx;
