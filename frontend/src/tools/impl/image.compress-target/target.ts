/** Convert the size field (number + unit) to bytes. Returns 0 for invalid input. */
export function targetBytes(value: number | string | null, unit: "KB" | "MB"): number {
  const v = Number(value);
  if (!Number.isFinite(v) || v <= 0) return 0;
  const bytes = Math.round(v * (unit === "MB" ? 1024 * 1024 : 1024));
  return bytes >= 1024 ? bytes : 0;
}

export interface TargetData {
  size: number;
  target: number;
  quality: number;
  width: number;
  height: number;
  keptOriginal?: boolean;
}

/** Parse the Go result data; undefined when it is not a target result. */
export function parseTargetData(d: unknown): TargetData | undefined {
  if (!d || typeof d !== "object") return undefined;
  const x = d as Record<string, unknown>;
  if (typeof x.size !== "number" || typeof x.target !== "number") return undefined;
  return {
    size: x.size,
    target: x.target,
    quality: Number(x.quality ?? 0),
    width: Number(x.width ?? 0),
    height: Number(x.height ?? 0),
    keptOriginal: x.keptOriginal === true,
  };
}
