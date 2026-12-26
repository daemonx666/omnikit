<script setup lang="ts">
import { computed } from "vue";
import mem from "lucide-static/icons/memory-stick.svg?raw";
import disk from "lucide-static/icons/hard-drive.svg?raw";
import i0 from "lucide-static/icons/panels-top-left.svg?raw";
import i1 from "lucide-static/icons/inbox.svg?raw";
import i2 from "lucide-static/icons/sparkles.svg?raw";
import i3 from "lucide-static/icons/cpu.svg?raw";
import i4 from "lucide-static/icons/circle-check-big.svg?raw";
import i5 from "lucide-static/icons/calendar-days.svg?raw";
import i6 from "lucide-static/icons/book-open.svg?raw";
import i7 from "lucide-static/icons/heart-pulse.svg?raw";
import i8 from "lucide-static/icons/newspaper.svg?raw";
import i9 from "lucide-static/icons/chart-no-axes-combined.svg?raw";
import i10 from "lucide-static/icons/layout-grid.svg?raw";
import i11 from "lucide-static/icons/workflow.svg?raw";
import i12 from "lucide-static/icons/clipboard-list.svg?raw";
import i13 from "lucide-static/icons/refresh-cw.svg?raw";
import i14 from "lucide-static/icons/bell.svg?raw";
import i15 from "lucide-static/icons/timer.svg?raw";
import i16 from "lucide-static/icons/sliders-horizontal.svg?raw";
import i17 from "lucide-static/icons/history.svg?raw";
import i18 from "lucide-static/icons/calendar-clock.svg?raw";
import i19 from "lucide-static/icons/notebook-text.svg?raw";
import i20 from "lucide-static/icons/list-checks.svg?raw";
import i21 from "lucide-static/icons/plus.svg?raw";
import i22 from "lucide-static/icons/chevron-left.svg?raw";
import i23 from "lucide-static/icons/chevron-right.svg?raw";
import i24 from "lucide-static/icons/chevrons-up-down.svg?raw";
import i25 from "lucide-static/icons/search.svg?raw";
import i26 from "lucide-static/icons/panel-left.svg?raw";
import i27 from "lucide-static/icons/settings.svg?raw";
import i28 from "lucide-static/icons/clock-3.svg?raw";
import i29 from "lucide-static/icons/check.svg?raw";
import i30 from "lucide-static/icons/x.svg?raw";
import i31 from "lucide-static/icons/pencil.svg?raw";
import i32 from "lucide-static/icons/star.svg?raw";
import i33 from "lucide-static/icons/book-open-check.svg?raw";
import i34 from "lucide-static/icons/file-text.svg?raw";
import i35 from "lucide-static/icons/image-down.svg?raw";
import i36 from "lucide-static/icons/image.svg?raw";
import i37 from "lucide-static/icons/files.svg?raw";
import i38 from "lucide-static/icons/scan.svg?raw";
import i39 from "lucide-static/icons/languages.svg?raw";
import i40 from "lucide-static/icons/braces.svg?raw";
import i41 from "lucide-static/icons/code-xml.svg?raw";
import i42 from "lucide-static/icons/sheet.svg?raw";
import i43 from "lucide-static/icons/calculator.svg?raw";
import i44 from "lucide-static/icons/square-pen.svg?raw";
import i45 from "lucide-static/icons/arrow-right.svg?raw";
import i46 from "lucide-static/icons/arrow-up.svg?raw";
import i47 from "lucide-static/icons/arrow-down.svg?raw";
import i48 from "lucide-static/icons/grip-vertical.svg?raw";
import i49 from "lucide-static/icons/pin.svg?raw";
import i50 from "lucide-static/icons/cloud-sun.svg?raw";
import i51 from "lucide-static/icons/sun.svg?raw";
import i52 from "lucide-static/icons/moon.svg?raw";
import i53 from "lucide-static/icons/circle-plus.svg?raw";
import i54 from "lucide-static/icons/circle-check.svg?raw";
import i55 from "lucide-static/icons/archive.svg?raw";
import i56 from "lucide-static/icons/undo-2.svg?raw";
import i57 from "lucide-static/icons/list-plus.svg?raw";
import i58 from "lucide-static/icons/notebook-pen.svg?raw";
import i59 from "lucide-static/icons/target.svg?raw";
import i60 from "lucide-static/icons/coffee.svg?raw";
import i61 from "lucide-static/icons/briefcase-business.svg?raw";
import i62 from "lucide-static/icons/focus.svg?raw";
import i63 from "lucide-static/icons/layout-dashboard.svg?raw";
import i64 from "lucide-static/icons/external-link.svg?raw";
import i65 from "lucide-static/icons/bookmark.svg?raw";
import i66 from "lucide-static/icons/droplet.svg?raw";
import i67 from "lucide-static/icons/droplets.svg?raw";
import i68 from "lucide-static/icons/person-standing.svg?raw";
import i69 from "lucide-static/icons/eye.svg?raw";
import i70 from "lucide-static/icons/play.svg?raw";
import i71 from "lucide-static/icons/pause.svg?raw";
import i72 from "lucide-static/icons/skip-forward.svg?raw";
import i73 from "lucide-static/icons/rotate-ccw.svg?raw";
import i74 from "lucide-static/icons/circle-help.svg?raw";
import i75 from "lucide-static/icons/import.svg?raw";
import i76 from "lucide-static/icons/download.svg?raw";
import i77 from "lucide-static/icons/folder-open.svg?raw";
import i78 from "lucide-static/icons/upload.svg?raw";
import i79 from "lucide-static/icons/sticky-note.svg?raw";
import i80 from "lucide-static/icons/tag.svg?raw";
import i81 from "lucide-static/icons/headphones.svg?raw";
import i82 from "lucide-static/icons/video.svg?raw";
import i83 from "lucide-static/icons/palette.svg?raw";
import i84 from "lucide-static/icons/hammer.svg?raw";
import i85 from "lucide-static/icons/folder-key.svg?raw";
import i86 from "lucide-static/icons/shield-check.svg?raw";
import i87 from "lucide-static/icons/wrench.svg?raw";
import i88 from "lucide-static/icons/folder.svg?raw";
import i89 from "lucide-static/icons/list-filter.svg?raw";
import i90 from "lucide-static/icons/columns-2.svg?raw";
import i91 from "lucide-static/icons/book-marked.svg?raw";
import i92 from "lucide-static/icons/link-2.svg?raw";
import i93 from "lucide-static/icons/expand.svg?raw";
import i94 from "lucide-static/icons/shrink.svg?raw";
import i95 from "lucide-static/icons/calendar-plus.svg?raw";
import i96 from "lucide-static/icons/menu.svg?raw";
import i97 from "lucide-static/icons/file-plus-2.svg?raw";
import i98 from "lucide-static/icons/circle-alert.svg?raw";
import i99 from "lucide-static/icons/pointer.svg?raw";
import i100 from "lucide-static/icons/text-align-start.svg?raw";
import i101 from "lucide-static/icons/clipboard-copy.svg?raw";
import i102 from "lucide-static/icons/command.svg?raw";
import i103 from "lucide-static/icons/messages-square.svg?raw";
import glyph1 from "lucide-static/icons/git-compare-arrows.svg?raw";
import glyph2 from "lucide-static/icons/table-properties.svg?raw";
import glyph4 from "lucide-static/icons/scan-line.svg?raw";
import glyph5 from "lucide-static/icons/logs.svg?raw";
import glyph6 from "lucide-static/icons/network.svg?raw";
import glyph7 from "lucide-static/icons/clock-4.svg?raw";
import glyph8 from "lucide-static/icons/alarm-clock.svg?raw";
import glyph9 from "lucide-static/icons/list-tree.svg?raw";
import glyph10 from "lucide-static/icons/regex.svg?raw";
import glyph11 from "lucide-static/icons/binary.svg?raw";
import glyph13 from "lucide-static/icons/globe-2.svg?raw";
import glyph14 from "lucide-static/icons/database.svg?raw";
import glyph15 from "lucide-static/icons/file-code.svg?raw";
import glyph16 from "lucide-static/icons/file-json.svg?raw";
import glyph17 from "lucide-static/icons/file-diff.svg?raw";
import glyph19 from "lucide-static/icons/file-stack.svg?raw";
import glyph23 from "lucide-static/icons/fingerprint.svg?raw";
import glyph25 from "lucide-static/icons/arrow-left-right.svg?raw";
import glyph26 from "lucide-static/icons/file-search.svg?raw";
import glyph27 from "lucide-static/icons/file-check-2.svg?raw";
import glyph28 from "lucide-static/icons/archive-restore.svg?raw";
import glyph29 from "lucide-static/icons/keyboard.svg?raw";
import glyph30 from "lucide-static/icons/arrow-left.svg?raw";
import glyph31 from "lucide-static/icons/corner-down-left.svg?raw";
import glyph32 from "lucide-static/icons/list.svg?raw";
import glyph33 from "lucide-static/icons/grid-2x2.svg?raw";
import glyph34 from "lucide-static/icons/monitor.svg?raw";
import glyph35 from "lucide-static/icons/moon-star.svg?raw";
import glyph36 from "lucide-static/icons/sun-medium.svg?raw";
import glyph37 from "lucide-static/icons/laptop.svg?raw";
import glyph39 from "lucide-static/icons/qr-code.svg?raw";
import glyph40 from "lucide-static/icons/case-sensitive.svg?raw";
import glyph41 from "lucide-static/icons/text-cursor.svg?raw";
import glyph44 from "lucide-static/icons/file-spreadsheet.svg?raw";
import glyph45 from "lucide-static/icons/table-2.svg?raw";
import glyph46 from "lucide-static/icons/file-input.svg?raw";
import glyph47 from "lucide-static/icons/split.svg?raw";
import glyph48 from "lucide-static/icons/calendar-range.svg?raw";
import glyph49 from "lucide-static/icons/scan-text.svg?raw";
import glyph50 from "lucide-static/icons/gallery-horizontal-end.svg?raw";
import glyph51 from "lucide-static/icons/notebook-tabs.svg?raw";
import glyph52 from "lucide-static/icons/ellipsis.svg?raw";
import glyph53 from "lucide-static/icons/panel-left-close.svg?raw";
import glyph54 from "lucide-static/icons/panel-left-open.svg?raw";
import glyph55 from "lucide-static/icons/terminal.svg?raw";
import glyph56 from "lucide-static/icons/square-terminal.svg?raw";
import glyph57 from "lucide-static/icons/layout-list.svg?raw";
import glyph58 from "lucide-static/icons/cloud-upload.svg?raw";
import glyph59 from "lucide-static/icons/arrow-up-right.svg?raw";
import glyph60 from "lucide-static/icons/scan-eye.svg?raw";
import glyph61 from "lucide-static/icons/image-plus.svg?raw";
import glyph63 from "lucide-static/icons/file-down.svg?raw";
import glyph64 from "lucide-static/icons/zoom-in.svg?raw";
import glyph65 from "lucide-static/icons/zoom-out.svg?raw";
import glyph66 from "lucide-static/icons/save.svg?raw";
import glyph68 from "lucide-static/icons/file-up.svg?raw";
import glyph69 from "lucide-static/icons/check-check.svg?raw";
import glyph70 from "lucide-static/icons/search-code.svg?raw";
import glyph72 from "lucide-static/icons/panel-right-close.svg?raw";
import glyph73 from "lucide-static/icons/panel-right-open.svg?raw";
import glyph74 from "lucide-static/icons/sparkle.svg?raw";
import glyph75 from "lucide-static/icons/globe.svg?raw";
import glyph77 from "lucide-static/icons/audio-lines.svg?raw";
import glyph78 from "lucide-static/icons/pen-tool.svg?raw";
import glyph79 from "lucide-static/icons/hash.svg?raw";
import glyph80 from "lucide-static/icons/globe-lock.svg?raw";
import glyph82 from "lucide-static/icons/layers-2.svg?raw";
import glyph83 from "lucide-static/icons/clock-arrow-up.svg?raw";
import glyph84 from "lucide-static/icons/type.svg?raw";
import glyph86 from "lucide-static/icons/pencil-ruler.svg?raw";
import glyph87 from "lucide-static/icons/ruler.svg?raw";
import glyph88 from "lucide-static/icons/film.svg?raw";
import glyph91 from "lucide-static/icons/images.svg?raw";
import glyph92 from "lucide-static/icons/crop.svg?raw";
import glyph93 from "lucide-static/icons/scaling.svg?raw";
import glyph94 from "lucide-static/icons/file-archive.svg?raw";
import glyph95 from "lucide-static/icons/scan-search.svg?raw";
import glyph96 from "lucide-static/icons/text-search.svg?raw";
import glyph97 from "lucide-static/icons/message-circle.svg?raw";
import glyph98 from "lucide-static/icons/send.svg?raw";
import glyph99 from "lucide-static/icons/arrow-up-down.svg?raw";
import glyph101 from "lucide-static/icons/chevrons-left-right.svg?raw";
import item0 from "lucide-static/icons/clipboard-check.svg?raw";
import item1 from "lucide-static/icons/clipboard-paste.svg?raw";
import item2 from "lucide-static/icons/arrow-down-left.svg?raw";
import item5 from "lucide-static/icons/calendar-check.svg?raw";
import item6 from "lucide-static/icons/list-end.svg?raw";
import item9 from "lucide-static/icons/layers-3.svg?raw";
import item10 from "lucide-static/icons/book-open-text.svg?raw";
import item11 from "lucide-static/icons/panel-top.svg?raw";
import item12 from "lucide-static/icons/slash.svg?raw";
import item14 from "lucide-static/icons/pin-off.svg?raw";
import item15 from "lucide-static/icons/arrow-up-to-line.svg?raw";
import item17 from "lucide-static/icons/arrow-right-left.svg?raw";
import item18 from "lucide-static/icons/chevron-down.svg?raw";
import item19 from "lucide-static/icons/arrow-down-to-line.svg?raw";
import item20 from "lucide-static/icons/home.svg?raw";
import item23 from "lucide-static/icons/maximize-2.svg?raw";
import item24 from "lucide-static/icons/minimize-2.svg?raw";
import item25 from "lucide-static/icons/arrow-down-up.svg?raw";
import item30 from "lucide-static/icons/grip.svg?raw";
import item32 from "lucide-static/icons/square-dashed-mouse-pointer.svg?raw";
import item33 from "lucide-static/icons/text-cursor-input.svg?raw";
import item34 from "lucide-static/icons/mouse-pointer-2.svg?raw";
import item36 from "lucide-static/icons/list-ordered.svg?raw";
import item37 from "lucide-static/icons/circle-dashed.svg?raw";
import tool5 from "lucide-static/icons/captions.svg?raw";
import tool13 from "lucide-static/icons/file-key.svg?raw";
import tool18 from "lucide-static/icons/key-round.svg?raw";
import wx0 from "lucide-static/icons/map-pin.svg?raw";
import wx1 from "lucide-static/icons/cloud.svg?raw";
import wx2 from "lucide-static/icons/cloud-rain.svg?raw";
import wx3 from "lucide-static/icons/cloud-snow.svg?raw";
import wx4 from "lucide-static/icons/cloud-lightning.svg?raw";
import wx5 from "lucide-static/icons/cloud-fog.svg?raw";
import wx6 from "lucide-static/icons/cloud-moon.svg?raw";
import wx7 from "lucide-static/icons/wind.svg?raw";
const paths: Record<string, string> = {
  "map-pin": wx0,
  "cloud": wx1,
  "cloud-rain": wx2,
  "cloud-snow": wx3,
  "cloud-lightning": wx4,
  "cloud-fog": wx5,
  "cloud-moon": wx6,
  "wind": wx7,
  "key-round": tool18,
  "file-key": tool13,
  captions: tool5,
  "clipboard-check": item0,
  "clipboard-paste": item1,
  "arrow-down-left": item2,
  "calendar-check": item5,
  "list-end": item6,
  "layers-3": item9,
  "book-open-text": item10,
  "panel-top": item11,
  slash: item12,
  "pin-off": item14,
  "arrow-up-to-line": item15,
  "arrow-right-left": item17,
  "chevron-down": item18,
  "arrow-down-to-line": item19,
  home: item20,
  "maximize-2": item23,
  "minimize-2": item24,
  "arrow-down-up": item25,
  grip: item30,
  "square-dashed-mouse-pointer": item32,
  "text-cursor-input": item33,
  "mouse-pointer-2": item34,
  "list-ordered": item36,
  "circle-dashed": item37,
  "git-compare-arrows": glyph1,
  "table-properties": glyph2,
  "scan-line": glyph4,
  logs: glyph5,
  network: glyph6,
  "clock-4": glyph7,
  "alarm-clock": glyph8,
  "list-tree": glyph9,
  regex: glyph10,
  binary: glyph11,
  "globe-2": glyph13,
  database: glyph14,
  "file-code": glyph15,
  "file-json": glyph16,
  "file-diff": glyph17,
  "file-stack": glyph19,
  fingerprint: glyph23,
  "arrow-left-right": glyph25,
  "file-search": glyph26,
  "file-check-2": glyph27,
  "archive-restore": glyph28,
  keyboard: glyph29,
  "arrow-left": glyph30,
  "corner-down-left": glyph31,
  list: glyph32,
  "grid-2x2": glyph33,
  monitor: glyph34,
  "moon-star": glyph35,
  "sun-medium": glyph36,
  laptop: glyph37,
  "qr-code": glyph39,
  "case-sensitive": glyph40,
  "text-cursor": glyph41,
  "file-spreadsheet": glyph44,
  "table-2": glyph45,
  "file-input": glyph46,
  split: glyph47,
  "calendar-range": glyph48,
  "scan-text": glyph49,
  "gallery-horizontal-end": glyph50,
  "notebook-tabs": glyph51,
  ellipsis: glyph52,
  "panel-left-close": glyph53,
  "panel-left-open": glyph54,
  terminal: glyph55,
  "square-terminal": glyph56,
  "layout-list": glyph57,
  "cloud-upload": glyph58,
  "arrow-up-right": glyph59,
  "scan-eye": glyph60,
  "image-plus": glyph61,
  "file-down": glyph63,
  "zoom-in": glyph64,
  "zoom-out": glyph65,
  save: glyph66,
  "file-up": glyph68,
  "check-check": glyph69,
  "search-code": glyph70,
  "panel-right-close": glyph72,
  "panel-right-open": glyph73,
  sparkle: glyph74,
  globe: glyph75,
  "audio-lines": glyph77,
  "pen-tool": glyph78,
  hash: glyph79,
  "globe-lock": glyph80,
  "layers-2": glyph82,
  "clock-arrow-up": glyph83,
  type: glyph84,
  "pencil-ruler": glyph86,
  ruler: glyph87,
  film: glyph88,
  images: glyph91,
  crop: glyph92,
  scaling: glyph93,
  "file-archive": glyph94,
  "scan-search": glyph95,
  "text-search": glyph96,
  "message-circle": glyph97,
  send: glyph98,
  "arrow-up-down": glyph99,
  "chevrons-left-right": glyph101,
  "memory-stick": mem,
  "hard-drive": disk,
  "panels-top-left": i0,
  inbox: i1,
  sparkles: i2,
  cpu: i3,
  "circle-check-big": i4,
  "calendar-days": i5,
  "book-open": i6,
  "heart-pulse": i7,
  newspaper: i8,
  "chart-no-axes-combined": i9,
  "layout-grid": i10,
  workflow: i11,
  "clipboard-list": i12,
  "refresh-cw": i13,
  bell: i14,
  timer: i15,
  "sliders-horizontal": i16,
  history: i17,
  "calendar-clock": i18,
  "notebook-text": i19,
  "list-checks": i20,
  plus: i21,
  "chevron-left": i22,
  "chevron-right": i23,
  "chevrons-up-down": i24,
  search: i25,
  "panel-left": i26,
  settings: i27,
  "clock-3": i28,
  check: i29,
  x: i30,
  pencil: i31,
  star: i32,
  "book-open-check": i33,
  "file-text": i34,
  "image-down": i35,
  image: i36,
  files: i37,
  scan: i38,
  languages: i39,
  braces: i40,
  "code-xml": i41,
  sheet: i42,
  calculator: i43,
  "square-pen": i44,
  "arrow-right": i45,
  "arrow-up": i46,
  "arrow-down": i47,
  "grip-vertical": i48,
  pin: i49,
  "cloud-sun": i50,
  sun: i51,
  moon: i52,
  "circle-plus": i53,
  "circle-check": i54,
  archive: i55,
  "undo-2": i56,
  "list-plus": i57,
  "notebook-pen": i58,
  target: i59,
  coffee: i60,
  "briefcase-business": i61,
  focus: i62,
  "layout-dashboard": i63,
  "external-link": i64,
  bookmark: i65,
  droplet: i66,
  droplets: i67,
  "person-standing": i68,
  eye: i69,
  play: i70,
  pause: i71,
  "skip-forward": i72,
  "rotate-ccw": i73,
  "circle-help": i74,
  import: i75,
  download: i76,
  "folder-open": i77,
  upload: i78,
  "sticky-note": i79,
  tag: i80,
  headphones: i81,
  video: i82,
  palette: i83,
  hammer: i84,
  "folder-key": i85,
  "shield-check": i86,
  wrench: i87,
  folder: i88,
  "list-filter": i89,
  "columns-2": i90,
  "book-marked": i91,
  "link-2": i92,
  expand: i93,
  shrink: i94,
  "calendar-plus": i95,
  menu: i96,
  "file-plus-2": i97,
  "circle-alert": i98,
  pointer: i99,
  "text-align-start": i100,
  "clipboard-copy": i101,
  command: i102,
  "messages-square": i103,
};
const props = withDefaults(defineProps<{ name: string; size?: number }>(), { size: 18 });
const svg = computed(() => paths[props.name] ?? paths["layout-grid"]);
</script>
<template>
  <span class="wb-icon" :style="{ width: size + 'px', height: size + 'px' }" aria-hidden="true" v-html="svg" />
</template>
<style scoped>
.wb-icon {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  flex: none;
  vertical-align: middle;
}
.wb-icon :deep(svg) {
  width: 100%;
  height: 100%;
  stroke-width: 1.8;
}
</style>
