import { reactive } from "vue";
import { Browser, Events } from "@wailsio/runtime";
import * as UpdateService from "../../bindings/github.com/daemonx666/omnikit/internal/update/service";
import type { Status } from "../../bindings/github.com/daemonx666/omnikit/internal/update/models";
import { isInApp } from "./settings";

export type UpdateStatus = Status;

/** The update checker's state (internal/update), kept current by the "update:status" event. */
export const update = reactive<Status>({
  current: __APP_VERSION__,
  latest: null,
  skipped: "",
  checkedAt: 0,
  checking: false,
  error: "",
});

let started = false;
/** Loads the status and follows changes. Safe to call more than once. */
export async function watchUpdates() {
  if (started || !isInApp()) return;
  started = true;
  Events.On("update:status", (ev: { data: Status }) => {
    if (ev.data) Object.assign(update, ev.data);
  });
  try {
    Object.assign(update, await UpdateService.UpdateStatus());
  } catch {
    /* not in the app */
  }
}

export async function checkForUpdates() {
  if (!isInApp()) return;
  update.checking = true;
  try {
    Object.assign(update, await UpdateService.UpdateCheckNow());
  } catch (e) {
    update.checking = false;
    update.error = String(e);
  }
}

export async function skipVersion(version: string) {
  Object.assign(update, await UpdateService.UpdateSkip(version));
}

export function openRelease() {
  const url = update.latest?.url;
  if (url && /^https:\/\/github\.com\//.test(url)) {
    void Browser.OpenURL(url).catch(() => window.open(url, "_blank", "noopener,noreferrer"));
  }
}
