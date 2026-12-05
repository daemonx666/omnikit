// Pure helpers for the camera / microphone / speaker test (no DOM access, so they can be tested).

export type MediaErrorKind = "denied" | "notFound" | "busy" | "insecure" | "unsupported" | "constraint" | "other";

/** Classify what getUserMedia rejected with. */
export function mediaErrorKind(e: unknown): MediaErrorKind {
  const name = (e as { name?: string } | null)?.name ?? "";
  switch (name) {
    case "NotAllowedError":
    case "PermissionDeniedError":
      return "denied";
    case "SecurityError":
      return "insecure";
    case "NotFoundError":
    case "DevicesNotFoundError":
      return "notFound";
    case "NotReadableError":
    case "TrackStartError":
    case "AbortError":
      return "busy";
    case "OverconstrainedError":
    case "ConstraintNotSatisfiedError":
      return "constraint";
    case "TypeError":
    case "NotSupportedError":
      return "unsupported";
  }
  return "other";
}

export interface Preset {
  id: "auto" | "720p" | "1080p" | "4k";
  w: number;
  h: number;
}

export const PRESETS: Preset[] = [
  { id: "auto", w: 0, h: 0 },
  { id: "720p", w: 1280, h: 720 },
  { id: "1080p", w: 1920, h: 1080 },
  { id: "4k", w: 3840, h: 2160 },
];

/** Whether a preset fits the device capabilities. Unknown capabilities (WebKit has none) count as supported. */
export function presetSupported(p: Preset, caps: { width?: { max?: number }; height?: { max?: number } } | null | undefined): boolean {
  if (p.id === "auto") return true;
  const mw = caps?.width?.max;
  const mh = caps?.height?.max;
  if (!mw || !mh) return true;
  return mw >= p.w && mh >= p.h;
}

/** Video constraints for a device id and preset. */
export function videoConstraints(deviceId: string, p: Preset): MediaTrackConstraints {
  const c: MediaTrackConstraints = {};
  if (deviceId) c.deviceId = { exact: deviceId };
  if (p.id !== "auto") {
    c.width = { ideal: p.w };
    c.height = { ideal: p.h };
  }
  return c;
}

export function rmsOf(samples: ArrayLike<number>): number {
  if (!samples.length) return 0;
  let sum = 0;
  for (let i = 0; i < samples.length; i++) sum += samples[i] * samples[i];
  return Math.sqrt(sum / samples.length);
}

export function peakOf(samples: ArrayLike<number>): number {
  let p = 0;
  for (let i = 0; i < samples.length; i++) {
    const a = Math.abs(samples[i]);
    if (a > p) p = a;
  }
  return p;
}

export const DB_FLOOR = -90;

/** Amplitude (0..1, full scale = 1) to dBFS, floored at -90. */
export function toDb(x: number): number {
  if (!(x > 0)) return DB_FLOOR;
  return Math.max(DB_FLOOR, 20 * Math.log10(x));
}

/** Meter position 0..1: -60 dBFS is empty, 0 dBFS is full. */
export function meterPos(db: number): number {
  return Math.min(1, Math.max(0, (db + 60) / 60));
}

/** "-12.3 dB", or "-∞ dB" at the floor. */
export function formatDb(db: number): string {
  return db <= DB_FLOOR ? "-∞ dB" : `${db.toFixed(1)} dB`;
}

export type Channel = "left" | "right" | "both";

/** StereoPannerNode value for a test channel. */
export function panFor(c: Channel): number {
  return c === "left" ? -1 : c === "right" ? 1 : 0;
}

/** "camera-20260102-030405.png" */
export function snapshotName(d: Date, prefix = "camera"): string {
  const p = (n: number) => String(n).padStart(2, "0");
  return `${prefix}-${d.getFullYear()}${p(d.getMonth() + 1)}${p(d.getDate())}-${p(d.getHours())}${p(d.getMinutes())}${p(d.getSeconds())}.png`;
}

/** Recording containers best first: WebKit gives MP4/AAC, Chromium WebM/Opus. */
export const MIME_CANDIDATES = ["audio/webm;codecs=opus", "audio/mp4;codecs=mp4a.40.2", "audio/mp4", "audio/ogg;codecs=opus", "audio/webm"];

export function pickMime(isSupported: (mime: string) => boolean): string {
  return MIME_CANDIDATES.find((m) => isSupported(m)) ?? "";
}

/** Frames per second measured from the number of frames seen in a time span; null if too short to mean anything. */
export function measuredFps(frames: number, ms: number): number | null {
  if (ms < 300 || frames < 0) return null;
  return Math.round((frames * 1000) / ms * 10) / 10;
}

/** "1920×1080" */
export function formatSize(w?: number, h?: number): string {
  return w && h ? `${w}×${h}` : "—";
}
