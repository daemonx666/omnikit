import { createRouter, createWebHashHistory } from "vue-router";
import Workbench from "./workbench/Workbench.vue";
import CategoryView from "./views/CategoryView.vue";
import ToolView from "./views/ToolView.vue";
import SettingsView from "./views/SettingsView.vue";
import FloatView from "./views/FloatView.vue";

export const router = createRouter({
  history: createWebHashHistory(),
  routes: [
    { path: "/", name: "home", component: Workbench },
    { path: "/workspace/:section", name: "workspace", component: Workbench },
    { path: "/library", name: "library", component: () => import("./views/HomeView.vue") },
    { path: "/category/:id", name: "category", component: CategoryView, props: true },
    { path: "/tool/:id", name: "tool", component: ToolView, props: true },
    { path: "/settings/:tab?", name: "settings", component: SettingsView, props: true },
    // Floating windows (command palette, clipboard history, overlays) load these; see src/float/.
    { path: "/float/:name", name: "float", component: FloatView, props: true, meta: { bare: true } },
    { path: "/:pathMatch(.*)*", redirect: "/" },
  ],
});
