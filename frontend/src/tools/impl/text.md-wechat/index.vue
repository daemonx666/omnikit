<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, shallowRef, watch } from "vue";
import CopyButton from "../../toolkit/CopyButton.vue";
import { useToolI18n } from "../../toolkit/i18n";
import { usePersisted } from "../../toolkit/persisted";
import { pickTextFile } from "../../toolkit/file";
import { takePendingInput } from "../../../stores/handoff";
import messages from "./messages";
import { copyRich } from "./copyrich";
import { DEFAULT_ACCENT, loadConverter, parseColor, THEME_IDS, type Converter, type ThemeId } from "./wechat";

const ID = "text.md-wechat";
const { t } = useToolI18n(messages);

const text = ref(takePendingInput(ID) ?? "");
const theme = usePersisted<ThemeId>(ID, "theme", "clean");
const accent = usePersisted(ID, "accent", DEFAULT_ACCENT.clean);
const fontSize = usePersisted(ID, "fontSize", 16);
const hardBreaks = usePersisted(ID, "hardBreaks", false);
const imageCaptions = usePersisted(ID, "imageCaptions", true);
const FONT_SIZES = [14, 15, 16, 17, 18];

const converter = shallowRef<Converter | null>(null);
const html = ref("");
const message = ref("");
const failed = ref(false);
const previewNode = ref<HTMLElement>();

const hexInput = computed({
  get: () => accent.value,
  set: (v: string) => {
    const c = parseColor(v, "");
    if (c) accent.value = c;
  },
});
const colorValue = computed(() => parseColor(accent.value, DEFAULT_ACCENT[theme.value]));
function setTheme(id: ThemeId) {
  theme.value = id;
  accent.value = DEFAULT_ACCENT[id];
}

function convert() {
  if (!converter.value) return;
  try {
    html.value = converter.value.convert(text.value, {
      theme: theme.value,
      accent: accent.value,
      fontSize: fontSize.value,
      hardBreaks: hardBreaks.value,
      imageCaptions: imageCaptions.value,
      footnoteTitle: t("refTitle"),
    });
    failed.value = false;
  } catch (e) {
    failed.value = true;
    message.value = t("loadError", { message: e instanceof Error ? e.message : String(e) });
  }
}
let timer: ReturnType<typeof setTimeout> | undefined;
watch([text, theme, accent, fontSize, hardBreaks, imageCaptions], () => {
  clearTimeout(timer);
  if (text.value.length < 60000) convert();
  else timer = setTimeout(convert, 250);
});
onMounted(async () => {
  message.value = t("loading");
  try {
    converter.value = await loadConverter();
    message.value = "";
    convert();
  } catch (e) {
    failed.value = true;
    message.value = t("loadError", { message: e instanceof Error ? e.message : String(e) });
  }
});
onBeforeUnmount(() => {
  clearTimeout(timer);
  clearTimeout(flashTimer);
});

let flashTimer: ReturnType<typeof setTimeout> | undefined;
function flash(msg: string, isError = false) {
  message.value = msg;
  failed.value = isError;
  clearTimeout(flashTimer);
  flashTimer = setTimeout(() => (message.value = ""), 5000);
}
async function copyForWechat() {
  if (!previewNode.value || !html.value) return;
  const method = await copyRich(previewNode.value, html.value, previewNode.value.innerText);
  if (method === "failed") flash(t("copyFailed"), true);
  else flash(method === "selection" ? t("copiedWechat") : t("copiedWechatApi"));
}
async function openFile() {
  const f = await pickTextFile(".md,.markdown,.mdown,.txt");
  if (f) text.value = f.text;
}
</script>

<template>
  <div class="tool-page">
    <div class="opts-row">
      <span class="muted">{{ t("theme") }}</span>
      <div class="seg">
        <button v-for="id in THEME_IDS" :key="id" :class="{ on: theme === id }" @click="setTheme(id)">{{ t(`theme_${id}` as never) }}</button>
      </div>
      <span class="muted">{{ t("accent") }}</span>
      <input type="color" class="color" :value="colorValue" @input="accent = ($event.target as HTMLInputElement).value" />
      <input v-model.lazy="hexInput" type="text" class="hex mono" spellcheck="false" maxlength="7" />
      <button class="icon-btn" @click="accent = DEFAULT_ACCENT[theme]">{{ t("resetAccent") }}</button>
      <span class="muted">{{ t("fontSize") }}</span>
      <select v-model.number="fontSize">
        <option v-for="s in FONT_SIZES" :key="s" :value="s">{{ s }}px</option>
      </select>
      <label class="check" :title="t('hardBreaksTip')"><input v-model="hardBreaks" type="checkbox" /> {{ t("hardBreaks") }}</label>
      <label class="check" :title="t('imageCaptionsTip')"><input v-model="imageCaptions" type="checkbox" /> {{ t("imageCaptions") }}</label>
    </div>

    <div class="grid2">
      <div class="pane">
        <div class="pane-head">
          {{ t("editor") }}<span class="spacer" />
          <button class="icon-btn" @click="openFile">{{ t("open") }}</button>
          <button class="icon-btn" @click="text = t('sampleText')">{{ t("sample") }}</button>
          <button class="icon-btn" :disabled="!text" @click="text = ''">{{ t("clear") }}</button>
        </div>
        <textarea v-model="text" class="mono" spellcheck="false" autocomplete="off" :placeholder="t('placeholder')" autofocus />
      </div>
      <div class="pane">
        <div class="pane-head">
          {{ t("preview") }}<span class="spacer" />
          <button class="btn primary" :disabled="!html" @click="copyForWechat">{{ t("copyWechat") }}</button>
          <CopyButton :text="html" :label="t('copyHtml')" />
        </div>
        <div class="stage">
          <div class="phone">
            <div class="screen">
              <div ref="previewNode" class="wx selectable" v-html="html" />
            </div>
          </div>
        </div>
        <div v-if="message" class="msg" :class="failed ? 'danger' : 'ok'" :title="message">{{ message }}</div>
      </div>
    </div>
    <p class="hint">{{ t("note") }}</p>
  </div>
</template>

<style scoped>
.color {
  width: 30px;
  height: 26px;
  padding: 0;
  border: 1px solid var(--line);
  border-radius: 6px;
  background: none;
}
.hex {
  width: 78px;
}
.grid2 {
  flex: 1;
  min-height: 0;
  display: grid;
  grid-template-columns: minmax(0, 1fr) 412px;
  gap: 12px;
}
textarea {
  flex: 1;
  min-height: 0;
  margin: 0;
  padding: 10px 12px;
  border: 0;
  background: transparent;
  resize: none;
  outline: none;
  font: 12.5px/1.6 var(--mono);
  white-space: pre-wrap;
  word-break: break-word;
}
.stage {
  flex: 1;
  min-height: 0;
  display: flex;
  justify-content: center;
  padding: 10px;
  background: var(--soft);
  border-radius: 0 0 var(--radius) var(--radius);
}
/* The phone is always white on purpose: WeChat articles do not follow the app's dark theme. */
.phone {
  width: 375px;
  max-width: 100%;
  height: 100%;
  border: 6px solid #2b2b2b;
  border-radius: 26px;
  background: #fff;
  overflow: hidden;
  display: flex;
}
.screen {
  flex: 1;
  min-width: 0;
  overflow-y: auto;
  overflow-x: hidden;
  background: #fff;
  color: #333;
}
.wx {
  min-height: 100%;
}
.msg {
  padding: 4px 12px;
  font-size: 12px;
  border-top: 1px solid var(--line);
  overflow: hidden;
  white-space: nowrap;
  text-overflow: ellipsis;
}
</style>
