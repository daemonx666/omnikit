<script setup lang="ts">
import { onMounted, onBeforeUnmount, ref } from "vue";
import { drawLandscape } from "./scene";
const canvas = ref<HTMLCanvasElement>();
let observer: MutationObserver | undefined;
function paint() {
  if (!canvas.value) return;
  const root = document.documentElement;
  drawLandscape(
    canvas.value,
    root.dataset.theme === "dark",
    getComputedStyle(root).getPropertyValue("--brand").trim() || "#df6932",
  );
}
onMounted(() => {
  paint();
  observer = new MutationObserver(paint);
  observer.observe(document.documentElement, { attributes: true, attributeFilter: ["data-theme", "data-pigment"] });
});
onBeforeUnmount(() => observer?.disconnect());
</script>
<template>
  <div class="panorama" aria-hidden="true">
    <div class="paper">
      <canvas ref="canvas" />
      <svg viewBox="0 0 1000 252" fill="none">
        <g class="birds" stroke="currentColor" stroke-linecap="round" stroke-width="1.8">
          <path d="M426 73q6-1 10 4 3-7 11-8m14-8q5 0 7 3 3-5 8-5m-86 19q5-1 7 3 3-5 8-5" />
          <path d="M476 85q4 0 6 2 2-4 6-5m-41 6q4 0 6 2 2-4 6-4" stroke-width="1.25" />
        </g>
      </svg>
    </div>
  </div>
</template>
<style scoped>
.panorama {
  position: absolute;
  inset: 0;
  overflow: hidden;
  pointer-events: none;
  mask-image: linear-gradient(180deg, transparent 0, #000 21%, #000 91%, transparent 100%);
}
.paper {
  position: absolute;
  bottom: 0;
  right: -2px;
  height: 100%;
  aspect-ratio: 1000/252;
  mask-image: linear-gradient(90deg, transparent 0%, #0002 17%, #000 44%);
  color: #4d453b;
}
canvas,
svg {
  position: absolute;
  width: 100%;
  height: 100%;
  inset: 0;
}
:global([data-theme="dark"] .panorama .paper) {
  color: #f3e8d2;
}
@media (prefers-reduced-motion: no-preference) {
  .birds {
    animation: glide 32s ease-in-out infinite alternate;
  }
  .paper {
    animation: reveal 0.65s cubic-bezier(0.19, 0.7, 0.25, 1);
  }
}
@keyframes glide {
  0% {
    transform: translate(-25px, 9px);
  }
  100% {
    transform: translate(63px, -7px);
  }
}
@keyframes reveal {
  from {
    opacity: 0.4;
    transform: translateX(9px);
  }
}
</style>
