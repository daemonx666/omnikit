// Pure helpers for the Wi-Fi password tool.

export interface WifiNetwork {
  ssid: string;
  security: string;
  current: boolean;
}

/** Escape a field of a WIFI: join string: \ ; , : " each get a backslash. */
export function escapeWifi(s: string): string {
  return s.replace(/[\\;,:"]/g, (c) => "\\" + c);
}

/** A value made only of hex digits would be read as raw hex bytes by scanners, so it must be quoted. */
function field(s: string): string {
  const e = escapeWifi(s);
  return /^[0-9a-fA-F]+$/.test(s) ? `"${e}"` : e;
}

/** QR "T:" type for an authentication name from the OS ("WPA2-Personal", "WEP", "Open"…). */
export function qrAuthType(security: string, hasPassword: boolean): "WPA" | "WEP" | "nopass" {
  if (!hasPassword) return "nopass";
  return /wep/i.test(security) ? "WEP" : "WPA";
}

/** The text of the "join this Wi-Fi" QR code: WIFI:T:WPA;S:<ssid>;P:<password>;; */
export function wifiQrPayload(ssid: string, password: string, security = ""): string {
  const type = qrAuthType(security, password !== "");
  return type === "nopass" ? `WIFI:T:nopass;S:${field(ssid)};;` : `WIFI:T:${type};S:${field(ssid)};P:${field(password)};;`;
}

export type WifiErrorKind = "cancelled" | "denied" | "notFound" | "unsupported" | "noAdapter" | "other";

/** Classify what the Go service rejected with (the error text is a code). */
export function wifiErrorKind(e: unknown): WifiErrorKind {
  const msg = String((e as { message?: string } | null)?.message ?? e ?? "");
  if (msg.includes("WIFI_CANCELLED")) return "cancelled";
  if (msg.includes("WIFI_DENIED")) return "denied";
  if (msg.includes("WIFI_NOT_FOUND")) return "notFound";
  if (msg.includes("WIFI_UNSUPPORTED")) return "unsupported";
  if (msg.includes("WIFI_NO_ADAPTER")) return "noAdapter";
  return "other";
}

/** Case-insensitive substring filter; the connected network always sorts first, then A–Z. */
export function filterNetworks(list: WifiNetwork[], query: string): WifiNetwork[] {
  const q = query.trim().toLowerCase();
  return list
    .filter((n) => !q || n.ssid.toLowerCase().includes(q))
    .sort((a, b) => Number(b.current) - Number(a.current) || a.ssid.localeCompare(b.ssid));
}
