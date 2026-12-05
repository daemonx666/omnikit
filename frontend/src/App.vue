<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, watch } from "vue";
import { useRoute, useRouter } from "vue-router";
import { System } from "@wailsio/runtime";
import AppSidebar from "./components/AppSidebar.vue";
import CommandPalette from "./components/CommandPalette.vue";
import { checkClipboard } from "./stores/clipboard";
import { paletteOpen } from "./stores/ui";
import { pendingInput } from "./stores/handoff";
import { locale } from "./i18n/i18n";
import { onNavigate, setDesktopLocale } from "./tools/toolkit/desktop";

const route = useRoute();
const router = useRouter();
/** Floating windows (/float/...) show only their page. */
const bare = computed(() => route.meta.bare === true || location.hash.startsWith("#/float/"));

let isMac = navigator.platform.startsWith("Mac");
try {
  isMac = System.IsMac();
} catch {
  /* running outside Wails */
}

function onKey(e: KeyboardEvent) {
  if (bare.value) return;
  if ((e.metaKey || e.ctrlKey) && e.key.toLowerCase() === "k") {
    e.preventDefault();
    paletteOpen.value = !paletteOpen.value;
  }
}
const onFocus = () => {
  if (!bare.value) checkClipboard();
};

let offNavigate = () => {};
onMounted(() => {
  window.addEventListener("keydown", onKey);
  window.addEventListener("focus", onFocus);
  if (bare.value) return;
  checkClipboard();
  // Only the main window follows navigation requests and owns the tray language.
  offNavigate = onNavigate((to, input) => {
    if (input) pendingInput.value = input;
    paletteOpen.value = false;
    void router.push(to);
  });
  watch(locale, (l) => setDesktopLocale(l), { immediate: true });
});
onBeforeUnmount(() => {
  window.removeEventListener("keydown", onKey);
  window.removeEventListener("focus", onFocus);
  offNavigate();
});
</script>

<template>
  <RouterView v-if="bare" />
  <div v-else class="app">
    <AppSidebar :is-mac="isMac" @search="paletteOpen = true" />
    <main class="main"><RouterView /></main>
    <CommandPalette v-model="paletteOpen" />
  </div>
</template>

<style scoped>
.app {
  display: grid;
  grid-template-columns: 216px minmax(0, 1fr);
  height: 100vh;
}
.main {
  display: flex;
  flex-direction: column;
  min-width: 0;
  min-height: 0;
}
</style>
