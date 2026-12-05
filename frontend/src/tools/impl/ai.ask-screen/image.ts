// Image preparation for ask-screen: downscale large captures before they are sent to the model.

/** Longest side sent to the model, in pixels. */
export const MAX_SIDE = 2048;
/** Above this many bytes a PNG is sent as JPEG instead. */
export const MAX_BYTES = 4 * 1024 * 1024;
/** Formats every provider accepts as they are. */
const PASS_THROUGH = ["image/png", "image/jpeg", "image/webp"];

export interface Size {
  width: number;
  height: number;
}

/** The size after scaling so the longest side is at most `max` (never enlarges; keeps the aspect ratio, at least 1 px). */
export function fitSize(width: number, height: number, max = MAX_SIDE): Size & { scale: number; resized: boolean } {
  const long = Math.max(width, height);
  if (!(long > max) || width <= 0 || height <= 0) return { width, height, scale: 1, resized: false };
  const scale = max / long;
  return { width: Math.max(1, Math.round(width * scale)), height: Math.max(1, Math.round(height * scale)), scale, resized: true };
}

/** Bytes of the data in a base64 data: URL. */
export function dataUrlBytes(url: string): number {
  const i = url.indexOf(",");
  if (i < 0) return 0;
  const b64 = url.slice(i + 1);
  const pad = b64.endsWith("==") ? 2 : b64.endsWith("=") ? 1 : 0;
  return Math.max(0, Math.floor((b64.length * 3) / 4) - pad);
}

export function dataUrlMime(url: string): string {
  return /^data:([^;,]+)/i.exec(url)?.[1]?.toLowerCase() ?? "";
}

export interface SourceInfo extends Size {
  mime: string;
  bytes: number;
}

/** Can the image be sent exactly as it is? (supported format, small enough in pixels and bytes) */
export function canSendAsIs(src: SourceInfo, maxSide = MAX_SIDE, maxBytes = MAX_BYTES): boolean {
  return PASS_THROUGH.includes(src.mime) && !fitSize(src.width, src.height, maxSide).resized && src.bytes <= maxBytes;
}

/** Output format of a re-encode: PNG (sharp text) unless it would be bigger than `maxBytes`. */
export function pickFormat(pngBytes: number, maxBytes = MAX_BYTES): "png" | "jpeg" {
  return pngBytes <= maxBytes ? "png" : "jpeg";
}

export interface PreparedImage extends Size {
  dataUrl: string;
  mime: string;
  bytes: number;
  /** The image as it was loaded. */
  source: SourceInfo;
  resized: boolean;
  reencoded: boolean;
}

function load(dataUrl: string): Promise<HTMLImageElement> {
  return new Promise((resolve, reject) => {
    const img = new Image();
    img.onload = () => resolve(img);
    img.onerror = () => reject(new Error("decode"));
    img.src = dataUrl;
  });
}

/** Decode `dataUrl`, scale it down if needed and return what will be sent. Rejects with Error("decode") for unreadable images. */
export async function prepareImage(dataUrl: string, maxSide = MAX_SIDE, maxBytes = MAX_BYTES): Promise<PreparedImage> {
  const img = await load(dataUrl);
  const source: SourceInfo = { width: img.naturalWidth, height: img.naturalHeight, mime: dataUrlMime(dataUrl), bytes: dataUrlBytes(dataUrl) };
  if (canSendAsIs(source, maxSide, maxBytes)) {
    return { dataUrl, mime: source.mime, bytes: source.bytes, width: source.width, height: source.height, source, resized: false, reencoded: false };
  }
  const fit = fitSize(source.width, source.height, maxSide);
  const canvas = document.createElement("canvas");
  canvas.width = fit.width;
  canvas.height = fit.height;
  const ctx = canvas.getContext("2d");
  if (!ctx) throw new Error("decode");
  ctx.imageSmoothingEnabled = true;
  ctx.imageSmoothingQuality = "high";
  ctx.drawImage(img, 0, 0, fit.width, fit.height);
  let out = canvas.toDataURL("image/png");
  if (pickFormat(dataUrlBytes(out), maxBytes) === "jpeg") {
    // JPEG has no transparency: paint white underneath.
    ctx.globalCompositeOperation = "destination-over";
    ctx.fillStyle = "#fff";
    ctx.fillRect(0, 0, fit.width, fit.height);
    out = canvas.toDataURL("image/jpeg", 0.9);
  }
  return { dataUrl: out, mime: dataUrlMime(out), bytes: dataUrlBytes(out), width: fit.width, height: fit.height, source, resized: fit.resized, reencoded: true };
}
