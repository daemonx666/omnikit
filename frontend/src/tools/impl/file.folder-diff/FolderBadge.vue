<script setup lang="ts">
import { useId } from "vue";
defineProps<{ right?: boolean }>();
const id = useId().replace(/[^a-z0-9]/gi, "");
</script>
<template>
  <svg aria-hidden="true" class="folder-mark" :class="{ cool: right }" viewBox="0 0 112 90" fill="none">
    <defs>
      <linearGradient :id="id + 'tab'" x1=".3" y1="0" x2=".6" y2="1">
        <stop stop-color="var(--upper)" />
        <stop offset="1" stop-color="var(--back)" />
      </linearGradient>
      <linearGradient :id="id + 'face'" x1="0" y1=".2" x2=".2" y2="1">
        <stop stop-color="var(--paper)" />
        <stop offset=".11" stop-color="var(--top)" />
        <stop offset="1" stop-color="var(--foot)" />
      </linearGradient>
    </defs>
    <path
      d="M8 20Q8 10 18 10H40C47 10 48 18 55 18H94Q104 18 104 28V68Q104 79 94 79H18Q8 79 8 69Z"
      :fill="'url(#' + id + 'tab)'"
    />
    <rect x="16" y="26" width="80" height="45" rx="5" fill="#fffdfa" transform="rotate(-3 56 49)" />
    <rect x="13" y="31" width="85" height="41" rx="5" fill="#f8faf9" stroke="#82725f" stroke-opacity=".12" />
    <path
      d="M5 44Q4.4 34 14 34H98Q108 34 107 44L104 71Q103 81 93 81H19Q9 81 8 71Z"
      :fill="'url(#' + id + 'face)'"
      stroke="var(--foot)"
      stroke-width=".8"
    />
    <path d="M8 38Q10 35 15 35H97Q101 35 104 38" stroke="#fff" stroke-opacity=".6" />
    <path d="M75 67H92" stroke="var(--back)" stroke-opacity=".55" stroke-width="4" stroke-linecap="round" />
  </svg>
</template>
<style scoped>
.folder-mark {
  --upper: #e69148;
  --back: #bf571d;
  --top: #ffb475;
  --paper: #ffdcaf;
  --foot: #e87e3e;
  filter: drop-shadow(0 5px 3px #45231619);
  display: block;
  flex: none;
}
.cool {
  --upper: #59948d;
  --back: #22615f;
  --top: #95c8b9;
  --paper: #c9f0e4;
  --foot: #529b8f;
}
</style>
