import * as DiagService from "../../bindings/github.com/daemonx666/omnikit/internal/diag/service";

let sent = 0;
/** Sends uncaught errors to the app log (internal/diag). At most 50 per window, so a loop cannot flood it. */
export function reportErrorsToLog() {
  const send = (message: string, stack: string) => {
    if (sent++ >= 50) return;
    void DiagService.DiagLogFrontendError(message, stack).catch(() => {});
  };
  window.addEventListener("error", (e) => {
    send(String(e.message || e.error || "error"), String(e.error?.stack ?? `${e.filename}:${e.lineno}:${e.colno}`));
  });
  window.addEventListener("unhandledrejection", (e) => {
    const r = e.reason;
    send(String(r?.message ?? r ?? "unhandled rejection"), String(r?.stack ?? ""));
  });
}
