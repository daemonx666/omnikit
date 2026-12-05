import type { MediaErrorKind } from "./logic";

export interface DeviceOption {
  id: string;
  label: string;
}

/** List devices of one kind (labels are blank until permission was granted once). */
export async function listDevices(kind: MediaDeviceKind, fallback: (n: number) => string): Promise<DeviceOption[]> {
  try {
    const all = await navigator.mediaDevices.enumerateDevices();
    return all
      .filter((d) => d.kind === kind && d.deviceId !== "default" && d.deviceId !== "communications")
      .map((d, i) => ({ id: d.deviceId, label: d.label || fallback(i + 1) }));
  } catch {
    return [];
  }
}

export type ErrKey = "errDeniedCam" | "errDeniedMic" | "errNotFoundCam" | "errNotFoundMic" | "errBusyCam" | "errBusyMic" | "errConstraint" | "errInsecure" | "errUnsupported" | "errOther";

/** Message key for a classified error; "errOther" needs the raw message as {msg}. */
export function errKey(kind: MediaErrorKind, device: "Cam" | "Mic"): ErrKey {
  switch (kind) {
    case "denied":
      return `errDenied${device}`;
    case "notFound":
      return `errNotFound${device}`;
    case "busy":
      return `errBusy${device}`;
    case "constraint":
      return "errConstraint";
    case "insecure":
      return "errInsecure";
    case "unsupported":
      return "errUnsupported";
    default:
      return "errOther";
  }
}

export const hasMedia = typeof navigator !== "undefined" && !!navigator.mediaDevices?.getUserMedia;
