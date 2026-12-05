// Pure helpers for the voice recorder (no DOM access, so they can be tested).

/** Containers MediaRecorder may support, best first: WebKit gives MP4/AAC, Chromium WebM/Opus. */
export const MIME_CANDIDATES = ["audio/webm;codecs=opus", "audio/mp4;codecs=mp4a.40.2", "audio/mp4", "audio/ogg;codecs=opus", "audio/webm"];

export function pickMime(isSupported: (mime: string) => boolean): string {
  return MIME_CANDIDATES.find((m) => isSupported(m)) ?? "";
}

/** File extension (no dot) of a recorded blob. */
export function extForMime(mime: string): string {
  const m = mime.toLowerCase();
  if (m.includes("mp4") || m.includes("aac")) return "m4a";
  if (m.includes("ogg")) return "ogg";
  if (m.includes("wav")) return "wav";
  return "webm";
}

/** Level meter value 0..1 from a root-mean-square amplitude (0..1): -60 dBFS → 0, 0 dBFS → 1. */
export function levelFromRms(rms: number): number {
  if (!(rms > 0)) return 0;
  const db = 20 * Math.log10(rms);
  return Math.min(1, Math.max(0, (db + 60) / 60));
}

/** RMS of a block of samples. */
export function rmsOf(samples: ArrayLike<number>): number {
  if (!samples.length) return 0;
  let sum = 0;
  for (let i = 0; i < samples.length; i++) sum += samples[i] * samples[i];
  return Math.sqrt(sum / samples.length);
}

/** "0:05.3" (tenths) or "1:02:03.4" */
export function formatClock(ms: number): string {
  const total = Math.max(0, Math.floor(ms / 100));
  const tenths = total % 10;
  const s = Math.floor(total / 10);
  const sec = String(s % 60).padStart(2, "0");
  const m = Math.floor(s / 60) % 60;
  const h = Math.floor(s / 3600);
  return h ? `${h}:${String(m).padStart(2, "0")}:${sec}.${tenths}` : `${m}:${sec}.${tenths}`;
}

export type MicError = "denied" | "notFound" | "busy" | "insecure" | "unsupported" | "other";

/** Classify what getUserMedia rejected with. */
export function micErrorKind(e: unknown): MicError {
  const name = (e as { name?: string } | null)?.name ?? "";
  switch (name) {
    case "NotAllowedError":
    case "PermissionDeniedError":
    case "SecurityError":
      return name === "SecurityError" ? "insecure" : "denied";
    case "NotFoundError":
    case "DevicesNotFoundError":
    case "OverconstrainedError":
      return "notFound";
    case "NotReadableError":
    case "TrackStartError":
    case "AbortError":
      return "busy";
  }
  return "other";
}

/** "Recording 2026-12-05 15.30.12" (no characters that file systems reject). */
export function takeName(prefix: string, d: Date): string {
  const p = (n: number) => String(n).padStart(2, "0");
  return `${prefix} ${d.getFullYear()}-${p(d.getMonth() + 1)}-${p(d.getDate())} ${p(d.getHours())}.${p(d.getMinutes())}.${p(d.getSeconds())}`;
}

/** Base64 of a blob, in chunks so large recordings do not overflow the call stack. */
export async function blobToBase64(blob: Blob): Promise<string> {
  const bytes = new Uint8Array(await blob.arrayBuffer());
  let bin = "";
  for (let i = 0; i < bytes.length; i += 0x8000) bin += String.fromCharCode(...bytes.subarray(i, i + 0x8000));
  return btoa(bin);
}
