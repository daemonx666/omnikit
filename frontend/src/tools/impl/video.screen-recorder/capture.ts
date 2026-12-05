// Pure helpers for the screen recorder.

export interface RegionInput {
  x: number | null;
  y: number | null;
  w: number | null;
  h: number | null;
}

export interface Region {
  x: number;
  y: number;
  w: number;
  h: number;
}

/** Validate the numeric region form. Width and height are rounded down to even numbers (encoders need that). */
export function parseRegion(r: RegionInput): { region: Region | null; error: "" | "regionNumbers" | "regionSize" } {
  const nums = [r.x, r.y, r.w, r.h].map((n) => (n === null || n === undefined || (n as unknown) === "" ? NaN : Number(n)));
  if (nums.some((n) => !Number.isFinite(n) || !Number.isInteger(n))) return { region: null, error: "regionNumbers" };
  const [x, y, w, h] = nums;
  if (x < 0 || y < 0) return { region: null, error: "regionNumbers" };
  const ew = w - (w % 2);
  const eh = h - (h % 2);
  if (ew < 16 || eh < 16) return { region: null, error: "regionSize" };
  return { region: { x, y, w: ew, h: eh }, error: "" };
}

/** Software encoders often drop frames at 60 fps. */
export function needsFpsWarning(fps: number, hardware: boolean): boolean {
  return fps >= 60 && !hardware;
}

/** "00:05" or "1:02:03" */
export function clock(ms: number): string {
  const s = Math.max(0, Math.floor(ms / 1000));
  const sec = String(s % 60).padStart(2, "0");
  const m = Math.floor(s / 60) % 60;
  const h = Math.floor(s / 3600);
  return h ? `${h}:${String(m).padStart(2, "0")}:${sec}` : `${String(m).padStart(2, "0")}:${sec}`;
}

export type RecError = "noFrames" | "other";

/** Go reports a recording that never got a frame as NO_FRAMES. */
export function classifyRecError(msg: string): RecError {
  return /NO_FRAMES/.test(msg) ? "noFrames" : "other";
}

/** Keep the last non-empty lines of ffmpeg's stderr (it can be long and noisy). */
export function tailLines(msg: string, n = 4): string {
  return msg
    .split("\n")
    .map((l) => l.trim())
    .filter((l) => l && !/not linked into application/.test(l))
    .slice(-n)
    .join("\n");
}
