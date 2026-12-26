<script setup lang="ts">
import { nextTick, onBeforeUnmount, ref, watch } from "vue";
import { useRouter } from "vue-router";
import PalettePanel from "./PalettePanel.vue";
import type { ToolManifest } from "../tools/types";

const open = defineModel<boolean>({ required: true });
const router = useRouter();
const panel = ref<InstanceType<typeof PalettePanel>>();
const overlay = ref<HTMLElement>();
let previous: HTMLElement | null = null;
let background: HTMLElement | null = null;
let wasInert = false;
let revision = 0;
function releaseBackground() {
  if (background) background.inert = wasInert;
  background = null;
}
function restoreFocus() {
  if (previous?.isConnected && !previous.closest("[inert]")) previous.focus({ preventScroll: true });
  previous = null;
}
watch(
  open,
  async (value) => {
    const current = ++revision;
    if (!value) {
      releaseBackground();
      await nextTick();
      if (current === revision) restoreFocus();
      return;
    }
    previous = document.activeElement instanceof HTMLElement ? document.activeElement : null;
    await nextTick();
    if (current !== revision || !open.value) return;
    background = document.getElementById("app");
    wasInert = background?.inert ?? false;
    if (background) background.inert = true;
    void panel.value?.reset();
  },
  { immediate: true },
);
onBeforeUnmount(() => {
  revision++;
  releaseBackground();
  restoreFocus();
});
function trapFocus(event: KeyboardEvent) {
  if (event.key !== "Tab" || event.isComposing || event.keyCode === 229 || event.defaultPrevented) return;
  const nodes = Array.from(
    overlay.value?.querySelectorAll<HTMLElement>(
      'button:not([disabled]), input:not([disabled]), select:not([disabled]), textarea:not([disabled]), a[href], [tabindex="0"]',
    ) ?? [],
  ).filter((node) => node.tabIndex >= 0 && node.getClientRects().length > 0);
  if (!nodes.length) {
    event.preventDefault();
    return;
  }
  const index = nodes.indexOf(document.activeElement as HTMLElement);
  if (event.shiftKey && index <= 0) {
    event.preventDefault();
    nodes[nodes.length - 1]!.focus();
  } else if (!event.shiftKey && (index < 0 || index === nodes.length - 1)) {
    event.preventDefault();
    nodes[0]!.focus();
  }
}
function navigate(path: string) {
  open.value = false;
  void router.push(path);
}
function pick(tool: ToolManifest) {
  navigate(`/tool/${tool.id}`);
}
</script>
<template>
  <Teleport to="body"
    ><Transition name="command-pop"
      ><div v-if="open" ref="overlay" class="command-overlay" @mousedown.self="open = false" @keydown="trapFocus">
        <PalettePanel ref="panel" @pick="pick" @navigate="navigate" @close="open = false" /></div></Transition
  ></Teleport>
</template>
<style scoped>
.command-overlay {
  position: fixed;
  inset: 0;
  z-index: 110;
  display: flex;
  justify-content: center;
  align-items: flex-start;
  padding-top: clamp(40px, 12vh, 116px);
  background: color-mix(in srgb, var(--text) 23%, transparent);
  backdrop-filter: blur(5px);
  -webkit-backdrop-filter: blur(5px);
}
@media (prefers-reduced-motion: no-preference) {
  .command-pop-enter-active,
  .command-pop-leave-active {
    transition: opacity 0.14s ease;
  }
  .command-pop-enter-active :deep(.palette),
  .command-pop-leave-active :deep(.palette) {
    transition: transform 0.18s cubic-bezier(0.2, 0.8, 0.2, 1);
  }
  .command-pop-enter-from,
  .command-pop-leave-to {
    opacity: 0;
  }
  .command-pop-enter-from :deep(.palette),
  .command-pop-leave-to :deep(.palette) {
    transform: translateY(-7px) scale(0.99);
  }
}
@media (max-height: 560px) {
  .command-overlay {
    padding-top: 22px;
  }
  .command-overlay :deep(.palette) {
    max-height: calc(100dvh - 44px);
  }
}
</style>
