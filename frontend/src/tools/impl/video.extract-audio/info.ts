// Pure helpers: describing probed media and checking encoder availability.
import type { Probe } from "../../toolkit/media";

const NAMES: Record<string, string> = {
  h264: "H.264", hevc: "HEVC", vp9: "VP9", vp8: "VP8", av1: "AV1", mpeg4: "MPEG-4", mpeg2video: "MPEG-2", prores: "ProRes",
  aac: "AAC", mp3: "MP3", opus: "Opus", vorbis: "Vorbis", flac: "FLAC", alac: "ALAC", ac3: "AC-3", eac3: "E-AC-3", dts: "DTS", wmav2: "WMA",
};

export function codecName(c: string): string {
  return NAMES[c] ?? (c.startsWith("pcm_") ? "PCM" : c.toUpperCase());
}

/** "3:25" or "1:02:03" */
export function fmtTime(seconds: number): string {
  if (!Number.isFinite(seconds) || seconds < 0) return "";
  const s = Math.round(seconds);
  const h = Math.floor(s / 3600);
  const m = Math.floor((s % 3600) / 60);
  const sec = String(s % 60).padStart(2, "0");
  return h ? `${h}:${String(m).padStart(2, "0")}:${sec}` : `${m}:${sec}`;
}

/** One language-neutral line: "1920×1080 · H.264 · 30 fps · AAC 48 kHz · 0:30". */
export function describeMedia(p: Probe): string {
  const parts: string[] = [];
  const streams = p.streams ?? [];
  const v = streams.find((s) => s.kind === "video" && !s.attachedPic);
  if (v) {
    if (v.width && v.height) parts.push(`${v.width}×${v.height}`);
    parts.push(codecName(v.codec));
    if (v.fps) parts.push(`${Math.round(v.fps * 100) / 100} fps`);
  }
  const a = streams.filter((s) => s.kind === "audio");
  if (a.length) {
    const first = a[0];
    let txt = codecName(first.codec);
    if (first.sampleRate) txt += ` ${Math.round(first.sampleRate / 100) / 10} kHz`;
    if (first.channels) txt += ` ${first.channels}`;
    if (a.length > 1) txt += ` (+${a.length - 1})`;
    parts.push(txt);
  }
  const d = fmtTime(p.seconds);
  if (d) parts.push(d);
  return parts.join(" · ");
}

/** Whether this FFmpeg build can write `format` ("" encoders = unknown, assume yes). */
export function audioFormatAvailable(encoders: string[] | null | undefined, format: string): boolean {
  if (!encoders || !encoders.length) return true;
  const has = (...n: string[]) => n.some((e) => encoders.includes(e));
  switch (format) {
    case "mp3": return has("libmp3lame");
    case "aac": return has("aac_at", "aac");
    case "flac": return has("flac");
    case "ogg": return has("libvorbis", "libopus", "opus");
    case "opus": return has("libopus", "opus");
    case "wav": case "aiff": return true;
  }
  return false;
}

/** Parse "90", "1:30", "1:02:03.5" into seconds; "" gives 0; invalid gives NaN. */
export function parseTime(text: string): number {
  const s = text.trim();
  if (!s) return 0;
  if (!/^\d+(\.\d+)?(:\d{1,2}(\.\d+)?){0,2}$/.test(s)) return NaN;
  return s.split(":").reduce((acc, part) => acc * 60 + parseFloat(part), 0);
}

export interface AudioTrack {
  /** Position among the audio streams (0 = first); what Go expects. */
  ordinal: number;
  label: string;
}

/** Audio tracks of a file for the track picker: "1 · AAC stereo 48 kHz · jpn". */
export function audioTracks(p: Probe): AudioTrack[] {
  return (p.streams ?? [])
    .filter((s) => s.kind === "audio")
    .map((s, i) => {
      const bits = [`${i + 1}`, [codecName(s.codec), s.channels, s.sampleRate ? `${Math.round(s.sampleRate / 100) / 10} kHz` : ""].filter(Boolean).join(" ")];
      if (s.language) bits.push(s.language);
      return { ordinal: i, label: bits.join(" · ") };
    });
}

/** Tracks the user changed, keyed by path; the first track is the default and is left out. */
export function trackChoices(chosen: Record<string, number>, paths: string[]): Record<string, number> {
  const out: Record<string, number> = {};
  for (const p of paths) if (chosen[p] > 0) out[p] = chosen[p];
  return out;
}
