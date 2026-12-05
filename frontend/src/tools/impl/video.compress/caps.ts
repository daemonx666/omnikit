// What the installed FFmpeg can encode (mirrors media.H264Encoders / HEVCEncoders in Go).
const H264 = ["h264_videotoolbox", "h264_nvenc", "h264_qsv", "h264_amf", "h264_mf", "libopenh264", "libx264"];
const HEVC = ["hevc_videotoolbox", "hevc_nvenc", "hevc_qsv", "hevc_amf", "hevc_mf", "libx265"];

export interface VideoCaps {
  h264: boolean;
  hevc: boolean;
  vp9: boolean;
  aac: boolean;
  /** The H.264 encoder that will be used, "" if none. */
  h264Encoder: string;
  hardware: boolean;
}

/** Unknown build (encoders null/empty, e.g. outside the app): assume everything works. */
export function videoCaps(encoders: string[] | null | undefined): VideoCaps {
  if (!encoders || !encoders.length) return { h264: true, hevc: true, vp9: true, aac: true, h264Encoder: "", hardware: false };
  const h264Encoder = H264.find((e) => encoders.includes(e)) ?? "";
  return {
    h264: !!h264Encoder,
    hevc: HEVC.some((e) => encoders.includes(e)),
    vp9: encoders.includes("libvpx-vp9"),
    aac: encoders.includes("aac_at") || encoders.includes("aac"),
    h264Encoder,
    hardware: /videotoolbox|nvenc|qsv|amf|_mf/.test(h264Encoder),
  };
}

export const QUALITY_PRESETS = { high: 80, standard: 65, small: 45 } as const;
export type QualityPreset = keyof typeof QUALITY_PRESETS;

/** Which preset a stored number belongs to (nearest). */
export function presetOf(q: number): QualityPreset {
  const entries = Object.entries(QUALITY_PRESETS) as [QualityPreset, number][];
  return entries.reduce((best, cur) => (Math.abs(cur[1] - q) < Math.abs(best[1] - q) ? cur : best))[0];
}

/** Whether the chosen combination can be produced. Returns a message key or "". */
export function formatProblem(caps: VideoCaps, format: string, codec: string, remux: boolean): "" | "noH264" | "noHevc" | "noVp9" | "noAac" {
  if (remux || format === "gif") return "";
  if (format === "webm") return caps.vp9 ? "" : "noVp9";
  if (!caps.aac) return "noAac";
  if (codec === "hevc") return caps.hevc ? "" : "noHevc";
  return caps.h264 ? "" : "noH264";
}
