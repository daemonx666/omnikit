<script setup lang="ts">
import { computed, onMounted, onBeforeUnmount, ref, watch } from "vue";
import { Call } from "@wailsio/runtime";
import { isInApp } from "../../../stores/settings";
import { takePendingInput } from "../../../stores/handoff";
import { imageBase64, readLocalImage, type LocalImageSource } from "../../toolkit/localImage";
import { onFilesDropped } from "../../toolkit/files";
import { saveFile } from "../../toolkit/file";
import CopyButton from "../../toolkit/CopyButton.vue";
import Icon from "../../../workbench/Icon.vue";
import { useToolI18n } from "../../toolkit/i18n";
import messages from "./messages";
const { t } = useToolI18n(messages);
const api = "github.com/daemonx666/omnikit/internal/tools/officetools.Service.";
const tab = ref<"make" | "scan">("make"),
  size = ref(512),
  level = ref("M"),
  source = ref(takePendingInput("utilities.qr") ?? "");
const result = ref(""),
  png = ref(""),
  file = ref<HTMLInputElement>(),
  busy = ref(false),
  error = ref(""),
  note = ref(""),
  preview = ref("");
const length = computed(() => new TextEncoder().encode(source.value).length);
let serial = 0,
  stop = () => {};
watch(
  [source, size, level, tab],
  (_, prev, cleanup) => {
    const rev = ++serial;
    error.value = note.value = png.value = "";
    busy.value = false;
    if (!isInApp() || tab.value !== "make" || !source.value) return;
    if (length.value > 2953) {
      error.value = t("long");
      return;
    }
    busy.value = true;
    const generate = async () => {
      try {
        const value = await Call.ByName(api + "QRPNG", source.value, size.value, level.value);
        if (rev === serial) png.value = value;
      } catch (e) {
        if (rev === serial) error.value = t(/qr_input|qr_capacity/.test(String(e)) ? "long" : "fail");
      } finally {
        if (rev === serial) busy.value = false;
      }
    };
    // Render the first paste, any replacement and options immediately.
    // A burst of single keystrokes is the only case worth coalescing.
    const typing =
      !!prev?.[0] &&
      prev[3] === "make" &&
      prev[1] === size.value &&
      prev[2] === level.value &&
      Math.abs(source.value.length - prev[0].length) <= 1;
    if (!typing) {
      void generate();
      return;
    }
    const timer = setTimeout(generate, 180);
    cleanup(() => clearTimeout(timer));
  },
  { immediate: true },
);
async function scan(f?: LocalImageSource) {
  if (!f || !isInApp()) return;
  const rev = ++serial;
  result.value = error.value = note.value = preview.value = "";
  busy.value = true;
  try {
    const { blob, name } = await readLocalImage(f, 8 << 20);
    const text = await Call.ByName(api + "QRText", await imageBase64(blob));
    if (rev === serial) {
      result.value = text;
      preview.value = name;
    }
  } catch (e) {
    if (rev === serial) error.value = t(/image_size|qr_size|too large/i.test(String(e)) ? "large" : "bad");
  } finally {
    if (rev === serial) busy.value = false;
  }
}
async function save() {
  if (!png.value) return;
  const rev = serial;
  try {
    const path = await saveFile(
      "OmniKit-QR.png",
      Uint8Array.from(atob(png.value), (c) => c.charCodeAt(0)),
    );
    if (path && rev === serial) note.value = t("saved");
  } catch {
    if (rev === serial) error.value = t("fail");
  }
}
function paste(e: ClipboardEvent) {
  if (tab.value === "scan" && e.clipboardData?.files.length) {
    e.preventDefault();
    void scan(e.clipboardData.files[0]);
  }
}
onMounted(() => {
  window.addEventListener("paste", paste);
  stop = onFilesDropped((p) => {
    if (tab.value === "scan" && p.target === "qr-drop") void scan(p.paths[0]);
  });
});
onBeforeUnmount(() => {
  serial++;
  stop();
  window.removeEventListener("paste", paste);
});
</script>
<template>
  <div class="tool-page scroll">
    <div class="opts-row">
      <div class="seg">
        <button
          v-for="key in ['make', 'scan'] as const"
          :key="key"
          :class="{ on: tab === key }"
          :aria-pressed="tab === key"
          @click="tab = key"
        >
          {{ t(key) }}
        </button>
      </div>
      <template v-if="tab === 'make'">
        <label
          >{{ t("size") }}
          <select v-model.number="size">
            <option v-for="n in [256, 512, 1024]" :key="n" :value="n">{{ n }} px</option>
          </select></label
        >
        <label
          >{{ t("level") }}
          <select v-model="level">
            <option v-for="n in ['L', 'M', 'Q', 'H']" :key="n">{{ n }}</option>
          </select></label
        >
      </template>
      <span class="spacer" /><span role="status" :class="error ? 'danger' : 'muted'">{{
        error || (busy ? t("busy") : note)
      }}</span>
    </div>
    <div class="wb-error" v-if="!isInApp()">{{ t("offline") }}</div>
    <div class="split" v-if="tab === 'make'">
      <section class="pane">
        <div class="pane-head">
          {{ t("payload") }}<span class="spacer" />{{ length }} {{ t("bytes")
          }}<button class="icon-btn" @click="source = 'https://example.com/omnikit'">{{ t("sample") }}</button
          ><button class="icon-btn" :disabled="!source" @click="source = ''">{{ t("clear") }}</button>
        </div>
        <textarea
          v-model="source"
          :aria-label="t('payload')"
          :placeholder="t('placeholder')"
          maxlength="2954"
          spellcheck="false"
        />
      </section>
      <section class="pane display">
        <img v-if="png" :src="'data:image/png;base64,' + png" :alt="t('make')" />
        <template v-else><Icon name="qr-code" :size="52" />{{ busy ? t("busy") : error || t("noData") }}</template>
        <button class="btn primary" :disabled="!png" @click="save">{{ t("save") }}</button>
      </section>
    </div>
    <div v-else class="split">
      <button
        id="qr-drop"
        class="pane display"
        data-file-drop-target
        :disabled="!isInApp()"
        @click="file?.click()"
        @dragover.prevent
        @drop.prevent="!isInApp() && scan($event.dataTransfer?.files[0])"
      >
        <Icon name="image-plus" :size="42" /><b>{{ preview || t("drop") }}</b
        ><small>{{ t("types") }}</small
        ><span class="btn">{{ t("select") }}</span>
      </button>
      <input
        ref="file"
        hidden
        type="file"
        accept="image/png,image/jpeg"
        @change="
          scan(file?.files?.[0]);
          if (file) file.value = '';
        "
      />
      <section class="pane">
        <div class="pane-head">{{ t("content") }}<span class="spacer" /><CopyButton :text="result" /></div>
        <textarea readonly :value="result" :aria-label="t('content')" :placeholder="t('empty')" />
      </section>
    </div>
  </div>
</template>
<style scoped>
.split {
  flex: 1;
  display: grid;
  grid-template-columns: 1fr 1fr;
  min-height: 295px;
  gap: 16px;
}
textarea {
  width: 100%;
  flex: 1;
  padding: 18px;
  background: none;
  border: 0;
  resize: none;
  font: 14px/1.65 var(--mono);
}
.display {
  justify-content: center;
  align-items: center;
  gap: 18px;
  padding: 20px;
  color: var(--muted);
  overflow-wrap: anywhere;
  text-align: center;
}
.display img {
  width: min(320px, 100%, 46vh);
  aspect-ratio: 1;
  image-rendering: pixelated;
}
#qr-drop {
  border-style: dashed;
}
#qr-drop:hover {
  border-color: var(--accent);
}
.display .btn {
  padding: 7px 14px;
}
</style>
