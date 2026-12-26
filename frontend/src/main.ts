import { createApp } from "vue";
import App from "./App.vue";
import { router } from "./router";
import { isInApp, loadSettings } from "./stores/settings";
import { watchUpdates } from "./stores/update";
import { reportErrorsToLog } from "./lib/errorReport";
import "./styles/base.css";

loadSettings().finally(() => {
  if (isInApp()) {
    reportErrorsToLog();
    void watchUpdates();
  }
  createApp(App).use(router).mount("#app");
  // Dev-only hook for automated UI checks; stripped from production builds.
  if (import.meta.env.DEV) (window as unknown as { __omnikitRouter: typeof router }).__omnikitRouter = router;
});
