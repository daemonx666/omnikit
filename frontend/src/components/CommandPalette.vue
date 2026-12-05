<script setup lang="ts">
// In-app command palette (⌘K / Ctrl+K): PalettePanel in a modal overlay.
import { nextTick, ref, watch } from "vue";
import { useRouter } from "vue-router";
import PalettePanel from "./PalettePanel.vue";
import type { ToolManifest } from "../tools/types";

const open = defineModel<boolean>({ required: true });
const router = useRouter();
const panel = ref<InstanceType<typeof PalettePanel>>();

watch(open, async (v) => {
  if (!v) return;
  await nextTick();
  panel.value?.reset();
});

function pick(tool: ToolManifest) {
  open.value = false;
  router.push(`/tool/${tool.id}`);
}
</script>

<template>
  <div v-if="open" class="overlay" @mousedown.self="open = false">
    <PalettePanel ref="panel" @pick="pick" @close="open = false" />
  </div>
</template>

<style scoped>
.overlay {
  position: fixed;
  inset: 0;
  background: rgba(0, 0, 0, 0.25);
  display: flex;
  justify-content: center;
  align-items: flex-start;
  padding-top: 12vh;
  z-index: 50;
}
</style>
