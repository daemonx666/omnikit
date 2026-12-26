<script lang="ts">
const glyphs: Record<string, string> = {
  "file.folder-diff": "folder-open",
  "dev.env": "list-checks",
  "data.clean": "sheet",
  "text.batch": "list",
  "ai.custom-tools": "sparkles",
  "ai.ask-screen": "monitor",
  "ai.chat-files": "files",
  "ai.extract-json": "braces",
  "ai.summarize": "list-filter",
  "ai.polish": "pen-tool",
  "ai.selection-translate": "text-cursor-input",
  "ai.translate": "languages",
  "ai.chat": "messages-square",
  "security.totp": "clock-3",
  "security.file-encrypt": "folder-key",
  "security.text-encrypt": "file-key",
  "security.password-strength": "shield-check",
  "security.password-gen": "key-round",
  "video.compress": "shrink",
  "video.convert": "video",
  "video.extract-audio": "audio-lines",
  "video.subtitles": "captions",
  "audio.convert": "headphones",
  "audio.speech-to-text": "audio-lines",
  "utilities.wifi-passwords": "network",
  "utilities.device-test": "video",
  "utilities.smart-clipboard": "clipboard-check",
  "converters.mortgage": "home",
  "converters.income-tax": "calculator",
  "converters.cny-numerals": "type",
  "converters.lunar": "calendar-days",
  "converters.temperature": "sun",
  "converters.length": "ruler",
  "design.icon-library": "layout-grid",
  "design.color-picker": "palette",
  "design.color-convert": "droplet",
  "office.ofd": "files",
  "office.invoice-layout": "panels-top-left",
  "pdf.redact": "eye",
  "file.batch-rename": "text-cursor",
  "file.encoding": "file-code",
  "image.remove-bg": "scan",
  "image.app-icon": "layout-grid",
  "image.strip-exif": "scan-eye",
  "image.watermark-text": "droplet",
  "image.compress-target": "target",
  "text.dictionary": "book-open-text",
  "text.cjk-spacing": "chevrons-left-right",
  "text.md-wechat": "message-circle",
  "text.diff": "columns-2",
  "image.compare": "scan-eye",
  "data.table-diff": "table-properties",
  "text.list-compare": "list-checks",
  "dev.json-format": "braces",
  "dev.json-convert": "file-json",
  "dev.escape": "case-sensitive",
  "dev.base64": "binary",
  "dev.regex": "regex",
  "dev.cidr": "network",
  "dev.log-viewer": "logs",
  "dev.cron": "alarm-clock",
  "dev.timestamp": "clock-3",
  "dev.hash": "hash",
  "dev.http-client": "globe",
  "dev.url": "link-2",
  "dev.id-gen": "fingerprint",
  "dev.jwt": "shield-check",
  "dev.xml-format": "file-code",
  "dev.sql-format": "database",
  "dev.code-format": "code-xml",
  "data.json-query": "list-tree",
  "data.csv-editor": "table-2",
  "data.quick-chart": "chart-no-axes-combined",
  "data.convert": "arrow-left-right",
  "data.sql": "database",
  "utilities.qr": "qr-code",
  "utilities.command-palette": "command",
  "utilities.clipboard-history": "clipboard-list",
  "utilities.screenshot": "scan",
  "text.find-replace": "text-search",
  "text.counter": "type",
  "text.markdown": "notebook-pen",
  "text.zh-convert": "languages",
  "text.to-image": "image",
  "office.merge-sheets": "file-spreadsheet",
  "office.invoice-reader": "scan-text",
  "office.workday": "calendar-range",
  "office.md-to-word": "file-text",
  "pdf.merge": "file-stack",
  "pdf.split": "split",
  "pdf.compress": "shrink",
  "pdf.from-images": "images",
  "pdf.to-images": "image-down",
  "pdf.sign": "pen-tool",
  "image.compress": "shrink",
  "image.convert": "images",
  "image.resize": "scaling",
  "image.crop": "crop",
  "image.ocr": "scan-text",
  "image.annotate": "pencil",
  "file.checksum": "file-check-2",
  "file.duplicates": "file-search",
  "file.archive": "file-archive",
  "file.extract": "archive-restore",
  "file.lan-transfer": "network",
  "converters.timezone": "globe",
  "converters.currency": "arrow-left-right",
  "design.contrast": "moon-star",
  "video.screen-recorder": "monitor",
  "audio.recorder": "audio-lines",
};
const categories: Record<string, [string, string]> = {
  dev: ["square-terminal", "#3069ed"],
  data: ["sheet", "#08867e"],
  text: ["notebook-text", "#5260d9"],
  image: ["image", "#089676"],
  pdf: ["files", "#e05243"],
  file: ["folder", "#c47d16"],
  security: ["shield-check", "#526582"],
  office: ["sheet", "#188157"],
  utilities: ["wrench", "#576787"],
  video: ["film", "#8855d2"],
  audio: ["headphones", "#c54484"],
  ai: ["sparkles", "#8450cc"],
  converters: ["calculator", "#367eb8"],
  design: ["palette", "#d34f83"],
};
const tones: Record<string, string> = {
  "file.folder-diff": "#bd7136",
  "dev.env": "#616ab8",
  "data.clean": "#158375",
  "text.batch": "#466ca1",
  "text.diff": "#c65b2a",
  "dev.json-format": "#5c6372",
  "dev.cron": "#bc5630",
  "dev.timestamp": "#168495",
  "dev.log-viewer": "#4b5557",
  "data.json-query": "#386bc8",
  "dev.cidr": "#527f88",
  "dev.base64": "#485885",
  "dev.url": "#1f8379",
  "dev.sql-format": "#8860bb",
  "dev.hash": "#414451",
  "dev.regex": "#9260a1",
  "dev.code-format": "#376953",
  "dev.xml-format": "#bc6938",
  "dev.jwt": "#41404b",
  "dev.escape": "#b34d37",
  "ai.summarize": "#32796d",
  "ai.translate": "#4879bf",
  "ai.polish": "#ad5e2d",
  "ai.chat-files": "#396983",
  "data.quick-chart": "#b55e40",
  "data.convert": "#496da7",
  "text.markdown": "#3b444d",
  "utilities.screenshot": "#c3532f",
  "text.list-compare": "#a055be",
  "image.compare": "#c65376",
  "dev.http-client": "#0a8996",
  "utilities.qr": "#384963",
};
</script>
<script setup lang="ts">
import { computed } from "vue";
import Icon from "../Icon.vue";
const props = withDefaults(defineProps<{ id: string; size?: number; solid?: boolean }>(), { size: 36 });
const painted: Record<string, string> = {
  "file.folder-diff": "folders",
  "dev.env": "environment",
  "data.clean": "clean",
  "text.batch": "batch",
  "text.diff": "diff",
  "dev.json-format": "json",
  "dev.log-viewer": "logs",
  "dev.cron": "cron",
  "dev.timestamp": "time",
  "data.table-diff": "table",
  "data.json-query": "tree",
  "dev.cidr": "network",
  "image.compare": "image",
  "text.list-compare": "lists",
  "dev.http-client": "web",
  "dev.json-convert": "convert",
};
const art = computed(() => painted[props.id]);
const category = computed(() => categories[props.id.split(".")[0]] ?? categories.ai);
</script>
<template>
  <span
    class="tool-glyph"
    :class="{ solid, illustrated: art && size >= 28 }"
    :data-art="art"
    :style="{ '--ink': tones[id] || category[1], '--unit': size + 'px' }"
    aria-hidden="true"
  >
    <svg
      v-if="art && size >= 28"
      class="drawing"
      viewBox="0 0 64 64"
      fill="none"
      stroke-linecap="round"
      stroke-linejoin="round"
    >
      <g v-if="art === 'folders'">
        <path d="M10 18q0-4 4-4h10l5 5h16q4 0 4 4v19H10z" fill="#cb702c" />
        <path d="M11 22h37q3 0 3 3l-3 16H14q-3 0-3-3L8 25q0-3 3-3" fill="#ffb15c" />
        <path d="M20 32q0-4 4-4h8l5 4h14q4 0 4 4v15H20z" fill="#257164" />
        <path d="M20 36h33q4 0 3 3l-2 10q0 3-4 3H24q-4 0-4-3l-2-10q-1-3 2-3" fill="#55a28e" />
        <path d="M29 42h16m-4-3 4 3-4 3m-8-1-4 3h16" stroke="#fff" stroke-width="2.3" />
      </g>
      <g v-else-if="art === 'environment'">
        <rect x="11" y="13" width="42" height="38" rx="7" fill="#3f4876" />
        <path d="M12 22h40" stroke="#ffffff" stroke-opacity=".45" stroke-width="1.5" />
        <path d="M17 18h.1m4 0h.1m4 0h.1" stroke-width="2.3" stroke="#e5d6ff" />
        <path d="M18 29h8m-8 7h6m-6 7h12m6-14h9m-11 7h6" stroke-width="2.7" stroke="#c2ccfd" />
        <circle cx="47" cy="45" r="10" fill="#4aa382" stroke="#f6f8ff" stroke-width="2" />
        <path d="m43 45 3 3 5-6" stroke-width="2.5" stroke="#fff" />
      </g>
      <g v-else-if="art === 'clean'">
        <rect x="11" y="12" width="36" height="40" rx="6" fill="#217766" />
        <path d="M12 23h35M12 32h35M12 41h35M23 23v28m13-28v28" stroke="#e7fff5" stroke-width="1.9" />
        <path d="m32 43 13-16q2-3 6 0l6 5q3 3 0 6L44 53H39l-7-6q-2-2 0-4" fill="#ea9460" stroke="#fffaf5" stroke-width="2" />
        <path d="m38 36 12 10" stroke="#fffaf5" stroke-width="2.4" />
      </g>
      <g v-else-if="art === 'batch'">
        <rect x="13" y="11" width="33" height="41" rx="5" fill="#4971ae" />
        <path d="M21 19h17m-17 7h12m-12 7h17m-17 7h7" stroke="white" stroke-width="2.8" />
        <path d="m41 40-5 4 5 4m-5-4h16m-5 0 5 0m-5-9 5-4h-5m5 0-5-4" stroke-width="2.8" stroke="#adb9ce" opacity=".3" />
        <circle cx="46" cy="44" r="11.5" fill="#263f68" stroke="#f5f9ff" stroke-width="2" />
        <path d="M41 41h10m-4-3 4 3-4 3m4 3H41" stroke-width="2.1" stroke="#fff" />
      </g>
      <g v-else-if="art === 'diff'">
        <rect x="12" y="13" width="18" height="38" rx="4" fill="#e97643" />
        <rect x="34" y="13" width="18" height="38" rx="4" fill="#508973" />
        <path d="M17 22h8m-8 6h5m-5 13h8m14-19h8m-8 6h6m-6 7h8m-8 6h4" stroke="#fff" stroke-width="2.5" />
        <path d="M15 34h12" stroke="#ae3d15" stroke-width="2.8" />
      </g>
      <g v-else-if="art === 'json'">
        <path
          d="M23 14c-5 0-6 3-6 7v4q0 6-6 7 6 1 6 7v4c0 4 1 7 6 7m18-36c5 0 6 3 6 7v4q0 6 6 7-6 1-6 7v4c0 4-1 7-6 7"
          stroke="#333b40"
          stroke-width="4.7"
        />
        <circle cx="32" cy="26" r="3.2" fill="#e86532" />
        <circle cx="32" cy="38" r="3.2" fill="#e86532" />
      </g>
      <g v-else-if="art === 'logs'">
        <circle cx="14" cy="15" r="1.75" fill="#ff966b" />
        <circle cx="20" cy="15" r="1.75" fill="#e1c385" />
        <circle cx="26" cy="15" r="1.75" fill="#85caaf" />
        <path d="m15 26 7 6-7 6" stroke="#98e0be" stroke-width="3.6" />
        <path d="M29 32h18" stroke="#fff" stroke-width="3.3" />
        <path d="M15 46h11m6 0h8" stroke="#aaaeb3" stroke-width="3" />
      </g>
      <g v-else-if="art === 'table'">
        <rect x="11" y="12" width="42" height="40" rx="5" fill="#278163" />
        <path d="M12 24h40M12 33h40M12 42h40M25 25v26m14-26v26" stroke="#e3fff1" stroke-width="2.2" />
        <path d="M17 18h12" stroke="#fff" stroke-width="2.8" />
        <path fill="#90e1b1" d="M26.5 34.5h11v6h-11z" />
      </g>
      <g v-else-if="art === 'cron'">
        <rect x="10" y="15" width="44" height="37" rx="6" stroke="#c8c4bb" stroke-width="1.6" fill="#fff" />
        <path d="M10 25v-5q0-6 6-6h32q6 0 6 6v5z" fill="#e05a34" />
        <path d="M21 11v8m22-8v8" stroke="#35363a" stroke-width="3" />
        <g fill="#707377">
          <circle v-for="i in 6" :key="i" :cx="18 + ((i - 1) % 3) * 8" :cy="32 + Math.floor((i - 1) / 3) * 8" r="1.7" />
        </g>
        <circle cx="46" cy="43" r="11.5" fill="#303538" stroke="#fff" stroke-width="2" />
        <path d="M46 37v6l4 2" stroke="white" stroke-width="2.3" />
      </g>
      <g v-else-if="art === 'time'">
        <circle cx="32" cy="32" r="23" fill="#22282b" />
        <circle cx="32" cy="32" r="20.2" fill="#fbfaf5" />
        <path
          v-for="i in 12"
          :key="i"
          d="M32 14v2.4"
          :transform="'rotate(' + 30 * i + ' 32 32)'"
          stroke="#5e6465"
          stroke-width="1.55"
        />
        <path d="M22 26l10 6 9-11" stroke="#2a3136" stroke-width="3.4" />
        <path d="M31 36l6-19" stroke="#e14f22" stroke-width="1.6" />
        <circle cx="32" cy="32" r="2.5" fill="#fe6733" />
      </g>
      <g v-else-if="art === 'tree' || art === 'convert'">
        <path d="M16 11h22l11 11v29q0 3-3 3H16q-3 0-3-3V14q0-3 3-3" fill="#527fc0" />
        <path d="M38 11v9q0 2 2 2h9z" fill="#c2dcfa" />
        <path d="M21 22h10m-10 7h19m-19 7h11m-11 7h7" stroke="#fff" stroke-width="2.7" />
        <g v-if="art === 'tree'">
          <path d="m48 46 8 8" stroke="#243c52" stroke-width="5" />
          <circle cx="43" cy="40" r="9" fill="#cce3fa" stroke="#203952" stroke-width="3.5" />
          <path d="M39 39q0-3 4-3" stroke="white" stroke-width="2.3" />
        </g>
        <g v-else>
          <circle cx="44" cy="43" r="13" fill="#26425b" />
          <path d="M37 40h14l-4-4m4 10H37l4 4" stroke="white" stroke-width="2" />
        </g>
      </g>
      <g v-else-if="art === 'network'">
        <path d="M32 21v13M15 43V33h34v10M32 33v10" stroke="#3c656a" stroke-width="3.5" />
        <rect x="23" y="10" width="18" height="15" rx="4" fill="#214c55" />
        <rect
          v-for="i in 3"
          :key="i"
          :x="9 + (i - 1) * 17"
          y="40"
          width="12"
          height="12"
          rx="3.5"
          :fill="i === 2 ? '#de743f' : '#5c9294'"
        />
      </g>
      <g v-else-if="art === 'image'">
        <rect x="9" y="14" width="46" height="36" rx="5" fill="#d6dfe9" />
        <circle cx="23" cy="24" r="5" fill="#ef8947" />
        <path d="M9 41l15-11 8 8 9-13 14 14v6q0 5-5 5H14q-5 0-5-5Z" fill="#506570" />
        <path d="M33 10v44" stroke="#fff" stroke-width="5" />
        <path d="M33 10v44" stroke="#262f38" stroke-width="2.5" />
      </g>
      <g v-else-if="art === 'lists'">
        <circle cx="24" cy="32" r="16" fill="#438578" />
        <circle cx="40" cy="32" r="16" fill="#d8854a" />
        <path d="M32 18a16 16 0 0 0 0 28 16 16 0 0 0 0-28" fill="#584d43" />
      </g>
      <g v-else stroke="#3a7b93" stroke-width="3">
        <circle cx="32" cy="32" r="21" />
        <ellipse cx="32" cy="32" rx="10" ry="21" />
        <path d="M13 25h38M13 39h38" />
      </g>
    </svg>
    <Icon v-else :name="glyphs[id] || category[0]" :size="Math.round(size * 0.57)" />
  </span>
</template>
<style scoped>
.tool-glyph {
  display: inline-grid;
  place-items: center;
  flex: none;
  width: var(--unit);
  height: var(--unit);
  border-radius: 26%;
  color: var(--ink);
  background: color-mix(in srgb, var(--ink) 9%, var(--panel));
}
.tool-glyph .drawing {
  width: 100%;
  height: 100%;
  filter: drop-shadow(0 1px 0.5px #26180515);
}
.tool-glyph.solid,
.tool-glyph.illustrated {
  background: linear-gradient(160deg, #fff 10%, #f7f7f5 70%, #e9e9e6);
  box-shadow:
    inset 0 0.5px 1px #ffffffa8,
    inset 0 0 0 1px #241c1512,
    0 1px 1px #29170816,
    0 3px 5px #4639220e;
}
.tool-glyph.solid:not(.illustrated) {
  background: linear-gradient(
    155deg,
    #fff 3%,
    color-mix(in srgb, var(--ink) 6%, #fff) 57%,
    color-mix(in srgb, var(--ink) 14%, #faf8f2)
  );
  color: color-mix(in srgb, var(--ink) 86%, #191e21);
}
.tool-glyph.illustrated[data-art="logs"] {
  background: linear-gradient(145deg, #525656, #24282b 68%);
  box-shadow:
    inset 0 1px 1px #ffffff45,
    0 2px 5px #12161420;
}
:global([data-theme="dark"] .tool-glyph:not(.solid):not(.illustrated)) {
  color: color-mix(in srgb, var(--ink) 53%, white);
  background: color-mix(in srgb, var(--ink) 21%, var(--panel));
}
:global([data-theme="dark"] .tool-glyph.illustrated:not([data-art="logs"])) {
  background: linear-gradient(150deg, #fbfaf7, #cacbc6);
}
.tool-glyph :deep(.wb-icon svg) {
  stroke-width: 1.9;
}
.solid:not(.illustrated) :deep(.wb-icon svg) {
  stroke-width: 2;
  filter: drop-shadow(0 1px 0.6px #1615120c);
}
:global([data-theme="dark"] .tool-glyph.solid:not(.illustrated)) {
  color: color-mix(in srgb, var(--ink) 40%, #fff);
  background: linear-gradient(
    155deg,
    color-mix(in srgb, var(--ink) 30%, #414143),
    color-mix(in srgb, var(--ink) 36%, #212125)
  );
  box-shadow:
    inset 0 1px 1px #fff2,
    0 1px 2px #07080933;
}
</style>
