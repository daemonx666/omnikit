import { settings } from "../../stores/settings";

/** Whether the user allows this tool to fetch public data (Settings → Privacy). */
export function networkAllowed(toolId: string): boolean {
  return (settings.networkTools ?? []).includes(toolId);
}
