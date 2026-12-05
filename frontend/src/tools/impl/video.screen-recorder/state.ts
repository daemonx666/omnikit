// Recording state lives at module level so that leaving the page and coming back
// (the recording keeps running in Go) does not lose track of it.
import { reactive } from "vue";

export interface Recorded {
  path: string;
  size: number;
  durationMs: number;
}

export const rs = reactive({
  phase: "idle" as "idle" | "starting" | "recording" | "stopping",
  id: "",
  startedAt: 0,
  recordings: [] as Recorded[],
});
