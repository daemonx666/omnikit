// Pure helpers shared by audio.speech-to-text and video.subtitles.

/** Languages offered in the picker ("auto" lets whisper detect it). Names come from Intl.DisplayNames. */
export const LANGS = [
  "auto", "zh", "en", "ja", "ko", "yue", "fr", "de", "es", "ru", "pt", "it", "ar", "hi", "vi", "th", "id", "tr", "nl", "pl", "uk",
] as const;

/** Initial prompt that steers Chinese output to Simplified characters with punctuation. */
export const ZH_PROMPT = "以下是普通话的句子，使用简体中文和标点。";

/** Display name of a language code in the UI language. */
export function languageLabel(code: string, locale: string, autoLabel: string): string {
  if (code === "auto") return autoLabel;
  try {
    return new Intl.DisplayNames([locale], { type: "language" }).of(code) ?? code;
  } catch {
    return code;
  }
}

/**
 * The prompt to show after the language changed: the Chinese default is filled in for
 * "zh" when the box is empty, and removed again when leaving "zh" if the user did not edit it.
 */
export function promptForLanguage(lang: string, prompt: string): string {
  if (lang === "zh" && prompt.trim() === "") return ZH_PROMPT;
  if (lang !== "zh" && prompt === ZH_PROMPT) return "";
  return prompt;
}

/** Error codes returned by the Go side (their text contains the code). */
export const ERROR_CODES = [
  "WHISPER_NOT_FOUND",
  "MODEL_NOT_INSTALLED",
  "NO_AUDIO",
  "NO_SPEECH",
  "SUBTITLES_FILTER_MISSING",
  "NO_VIDEO_ENCODER",
  "FFMPEG_NOT_FOUND",
] as const;
export type ErrorCode = (typeof ERROR_CODES)[number];

/** The known error code inside a job error, or null for anything else (shown as is). */
export function errorCode(raw: string | undefined): ErrorCode | null {
  if (!raw) return null;
  return ERROR_CODES.find((c) => raw.includes(c)) ?? null;
}

/** "00:01:02" style clock from milliseconds. */
export function clock(ms: number): string {
  const s = Math.max(0, Math.floor(ms / 1000));
  const p = (n: number) => String(n).padStart(2, "0");
  return `${p(Math.floor(s / 3600))}:${p(Math.floor((s % 3600) / 60))}:${p(s % 60)}`;
}

export interface Cue {
  start: number;
  end: number;
  text: string;
}

/** What the speech-to-text processor returns in `result.data`. */
export interface SttData {
  language: string;
  text: string;
  segments: number;
  duration: number;
}

/** What the subtitles processor returns in `result.data`. */
export interface SubData {
  language: string;
  cues: number;
  preview: Cue[];
}

/** Narrow unknown job data to SttData. */
export function asSttData(d: unknown): SttData | null {
  const x = d as Partial<SttData> | null;
  return x && typeof x.text === "string" ? { language: x.language ?? "", text: x.text, segments: x.segments ?? 0, duration: x.duration ?? 0 } : null;
}

/** Narrow unknown job data to SubData. */
export function asSubData(d: unknown): SubData | null {
  const x = d as Partial<SubData> | null;
  return x && Array.isArray(x.preview) ? { language: x.language ?? "", cues: x.cues ?? x.preview.length, preview: x.preview } : null;
}

/** Whether any H.264 encoder from the list FFmpeg reported exists (burn-in needs one). */
export const H264_ENCODERS = ["h264_videotoolbox", "h264_nvenc", "h264_qsv", "h264_amf", "h264_mf", "libopenh264", "libx264"];
export function canBurn(filters: string[] | null | undefined, encoders: string[] | null | undefined): boolean {
  return !!filters?.includes("subtitles") && !!encoders?.some((e) => H264_ENCODERS.includes(e));
}

export const AUDIO_EXTS = ["mp3", "wav", "m4a", "aac", "flac", "ogg", "opus", "wma", "aiff", "amr", "mka"];
export const VIDEO_EXTS = ["mp4", "mov", "mkv", "avi", "webm", "m4v", "flv", "wmv", "mpg", "mpeg", "ts", "3gp"];
