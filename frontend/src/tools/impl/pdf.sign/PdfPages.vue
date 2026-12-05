<script setup lang="ts">
// A scrolling column of PDF pages rendered lazily by the Go side (PDFium).
// Shared by the sign and redact tools. Overlay content for a page goes in the `overlay` slot.
import { computed, onMounted, onUnmounted, reactive, ref, watch } from "vue";
import { errorMessage, Pdf } from "./pdfdoc";

const props = withDefaults(
  defineProps<{
    docId: string;
    pages: { w: number; h: number }[];
    /** 1 = fit the width of the area; 0.5–3 zooms. */
    zoom?: number;
  }>(),
  { zoom: 1 },
);
const emit = defineEmits<{ (e: "current", page: number): void }>();

const scroller = ref<HTMLElement>();
const areaW = ref(600);
const imgs = reactive<Record<number, string>>({});
const errs = reactive<Record<number, string>>({});
const near = new Set<number>();
const current = ref(1);
let renderedWidth = 0;
let io: IntersectionObserver | null = null;
let ro: ResizeObserver | null = null;
let running = 0;
let gen = 0;
const queue: number[] = [];

/** Width of a displayed page in CSS px. */
const displayW = computed(() => Math.max(120, Math.round((areaW.value - 28) * props.zoom)));
/** Width of the bitmap to ask for: about 1.0–1.5x of what is shown, capped. */
const bitmapW = computed(() => Math.min(1600, Math.max(480, Math.round(displayW.value * Math.min(1.5, Math.max(1, window.devicePixelRatio || 1))))));

function pump() {
  while (running < 2 && queue.length) {
    const page = queue.shift()!;
    if (!near.has(page) || imgs[page]) continue;
    running++;
    const myGen = gen;
    Pdf.RenderPage(props.docId, page, bitmapW.value)
      .then((u) => {
        if (myGen === gen) imgs[page] = u;
      })
      .catch((e) => {
        if (myGen === gen) errs[page] = errorMessage(e);
      })
      .finally(() => {
        running--;
        pump();
      });
  }
}

function want(page: number) {
  near.add(page);
  if (!imgs[page] && !errs[page] && !queue.includes(page)) queue.push(page);
  // Nearest to the reading position first.
  queue.sort((a, b) => Math.abs(a - current.value) - Math.abs(b - current.value));
  pump();
}

function trimCache() {
  const keys = Object.keys(imgs).map(Number);
  if (keys.length <= 24) return;
  keys.sort((a, b) => Math.abs(b - current.value) - Math.abs(a - current.value));
  for (const k of keys.slice(0, keys.length - 24)) delete imgs[k];
}

function reset() {
  gen++;
  queue.length = 0;
  for (const k of Object.keys(imgs)) delete imgs[Number(k)];
  for (const k of Object.keys(errs)) delete errs[Number(k)];
  renderedWidth = bitmapW.value;
  // Pages currently near the viewport come back through want().
  const keep = [...near];
  near.clear();
  keep.forEach(want);
}

function observe() {
  io?.disconnect();
  if (!scroller.value) return;
  io = new IntersectionObserver(
    (entries) => {
      for (const e of entries) {
        const page = Number((e.target as HTMLElement).dataset.page);
        if (e.isIntersecting) want(page);
        else near.delete(page);
      }
      trimCache();
    },
    { root: scroller.value, rootMargin: "500px 0px" },
  );
  scroller.value.querySelectorAll<HTMLElement>("[data-page]").forEach((el) => io!.observe(el));
}

function onScroll() {
  const el = scroller.value;
  if (!el) return;
  const probe = el.scrollTop + el.clientHeight / 3;
  let page = 1;
  el.querySelectorAll<HTMLElement>("[data-page]").forEach((p) => {
    if (p.offsetTop <= probe) page = Number(p.dataset.page);
  });
  if (page !== current.value) {
    current.value = page;
    emit("current", page);
  }
}

function scrollToPage(n: number) {
  const el = scroller.value?.querySelector<HTMLElement>(`[data-page="${n}"]`);
  if (el && scroller.value) scroller.value.scrollTo({ top: el.offsetTop - 8, behavior: "auto" });
}

/** The element of a page (for pointer maths in overlays). */
function pageEl(n: number): HTMLElement | null {
  return scroller.value?.querySelector<HTMLElement>(`[data-page="${n}"]`) ?? null;
}

defineExpose({ scrollToPage, pageEl, current });

onMounted(() => {
  ro = new ResizeObserver((es) => {
    areaW.value = es[0].contentRect.width;
  });
  if (scroller.value) {
    ro.observe(scroller.value);
    areaW.value = scroller.value.clientWidth;
  }
  observe();
});
onUnmounted(() => {
  io?.disconnect();
  ro?.disconnect();
  gen++;
});

// A different document or a clearly different bitmap size: start over.
watch(
  () => props.docId,
  () => {
    current.value = 1;
    emit("current", 1);
    reset();
    if (scroller.value) scroller.value.scrollTop = 0;
    requestAnimationFrame(observe);
  },
);
let resizeTimer: ReturnType<typeof setTimeout> | undefined;
watch(bitmapW, (w) => {
  if (Math.abs(w - renderedWidth) < renderedWidth * 0.2) return;
  clearTimeout(resizeTimer);
  resizeTimer = setTimeout(reset, 250);
});
watch(
  () => props.pages,
  () => requestAnimationFrame(observe),
);
renderedWidth = bitmapW.value;
</script>

<template>
  <div ref="scroller" class="pv" tabindex="-1" @scroll.passive="onScroll">
    <div
      v-for="(p, i) in pages"
      :key="docId + ':' + i"
      class="pv-page"
      :data-page="i + 1"
      :style="{ width: displayW + 'px', aspectRatio: `${p.w} / ${p.h}` }"
    >
      <img v-if="imgs[i + 1]" :src="imgs[i + 1]" class="pv-img" draggable="false" alt="" />
      <div v-else class="pv-ph" :class="{ danger: errs[i + 1] }">{{ errs[i + 1] || i + 1 }}</div>
      <div class="pv-overlay"><slot name="overlay" :page="i + 1" /></div>
    </div>
  </div>
</template>

<style scoped>
.pv {
  flex: 1;
  min-height: 0;
  overflow: auto;
  background: var(--soft);
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 12px;
  padding: 12px 0;
}
.pv-page {
  position: relative;
  flex: none;
  background: #fff;
  box-shadow: 0 1px 4px color-mix(in srgb, var(--text) 25%, transparent);
  user-select: none;
}
.pv-img {
  position: absolute;
  inset: 0;
  width: 100%;
  height: 100%;
  display: block;
  pointer-events: none;
}
.pv-ph {
  position: absolute;
  inset: 0;
  display: flex;
  align-items: center;
  justify-content: center;
  color: var(--muted);
  font-size: 24px;
  padding: 12px;
  text-align: center;
}
.pv-ph.danger {
  font-size: 12px;
  color: var(--danger);
}
.pv-overlay {
  position: absolute;
  inset: 0;
}
</style>
