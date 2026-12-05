import { createApp } from "vue";
import App from "./App.vue";
import { router } from "./router";
import { loadSettings } from "./stores/settings";
import "./styles/base.css";

loadSettings().finally(() => {
  createApp(App).use(router).mount("#app");
  // Dev-only hook for automated UI checks; stripped from production builds.
  if (import.meta.env.DEV) (window as unknown as { __omnikitRouter: typeof router }).__omnikitRouter = router;
});
