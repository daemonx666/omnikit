<script setup lang="ts">
import { useWorkingDocument } from "../../workbench/tools/workingDocument";
/**
 * Standard "input → output" layout (archetype A, text-transform).
 *  - v-model is the input text.
 *  - `output` is shown read-only on the right with Copy and "move to input".
 *  - `status` shows a one-line result on the options row; set `error` to mark it red.
 * Slots: #options (left of the status), #input-actions, #output-actions, #output (custom right pane body),
 *        #footer (below the panes).
 */
import { computed, ref, inject, shallowRef, onMounted, onBeforeUnmount } from "vue";
import { useRouter, useRoute } from "vue-router";
import { outputChannel, stageComparison } from "../../stores/handoff";
import { saveFile } from "./file";
import { say, lang } from "../../workbench/store";
import Icon from "../../workbench/Icon.vue";
import CopyButton from "./CopyButton.vue";
import { defineMessages, useToolI18n } from "./i18n";

const input = defineModel<string>({ required: true });
useWorkingDocument(() => !!input.value);
const props = withDefaults(
  defineProps<{
    output?: string;
    status?: string;
    error?: boolean;
    inputLabel?: string;
    outputLabel?: string;
    placeholder?: string;
    sample?: string;
    mono?: boolean;
    wrapOutput?: boolean;
    swap?: boolean;
    filename?: string;
  }>(),
  { output: "", mono: true, wrapOutput: false, swap: true },
);
const { t } = useToolI18n(
  defineMessages({
    "zh-CN": { compare: "对比前后", input: "输入", output: "输出", sample: "示例", clear: "清空", swap: "输出移到输入" },
    en: {
      compare: "Compare changes",
      input: "Input",
      output: "Output",
      sample: "Sample",
      clear: "Clear",
      swap: "Move output to input",
    },
  }),
);
const route = useRoute();
const body = ref<HTMLElement>(),
  position = ref(50),
  maximized = ref(false),
  previous = ref(""),
  drag = ref(false);
const canRestore = computed(() => !input.value && !!previous.value);
function clearOrRestore() {
  if (canRestore.value) {
    input.value = previous.value;
    previous.value = "";
    return;
  }
  previous.value = input.value.length <= 2_000_000 ? input.value : "";
  input.value = "";
}
function slide(e: PointerEvent) {
  if (!drag.value || !body.value) return;
  const rect = body.value.getBoundingClientRect();
  const min = Math.min(50, Math.max(22, (258 / rect.width) * 100));
  position.value = Math.min(100 - min, Math.max(min, (100 * (e.clientX - rect.x)) / rect.width));
}
function start(e: PointerEvent) {
  if (e.button !== 0) return;
  e.preventDefault();
  (e.currentTarget as HTMLElement).setPointerCapture(e.pointerId);
  drag.value = true;
}
function step(e: KeyboardEvent) {
  if (!["ArrowRight", "ArrowLeft", "Home"].includes(e.key)) return;
  e.preventDefault();
  position.value = e.key === "Home" ? 50 : Math.max(35, Math.min(65, position.value + (e.key === "ArrowLeft" ? -5 : 5)));
}
async function download() {
  if (!props.filename || !output()) return;
  try {
    if (await saveFile(props.filename, props.output)) say(lang("结果已保存", "Saved result"));
  } catch {
    say(lang("保存失败，请检查文件位置", "Check the destination and try again"));
  }
}

const router = useRouter();
const activeOutput = inject(outputChannel, shallowRef<(() => string) | null>(null));
const output = () => (props.error ? "" : props.output);
onMounted(() => {
  if (route.name === "tool") activeOutput.value = output;
});
onBeforeUnmount(() => {
  if (activeOutput.value === output) activeOutput.value = null;
});
async function compare() {
  if (!input.value || !output()) return;
  const clear = stageComparison(input.value, props.output);
  try {
    if (await router.push("/tool/text.diff")) clear();
    else setTimeout(clear, 15000);
  } catch {
    clear();
    say(lang("无法打开对比工具", "Could not open comparison"));
  }
}
</script>

<template>
  <div class="text-panes" @keydown.esc="maximized = false">
    <div class="opts-row">
      <slot name="options" />
      <span class="spacer" />
      <button
        class="btn compare"
        v-if="
          route.name === 'tool' &&
          input &&
          output() &&
          input !== output() &&
          input.length <= 500000 &&
          output().length <= 500000
        "
        @click="compare"
      >
        <Icon name="columns-2" :size="14" /> {{ t("compare") }}
      </button>
      <span v-if="status" class="status" :class="error ? 'danger' : 'ok'" :title="status">{{ status }}</span>
    </div>
    <div ref="body" class="panes" :class="{ maximized, drag }" :style="{ '--left': position + '%' }">
      <div class="pane input-pane" v-show="!maximized">
        <div class="pane-head">
          {{ inputLabel ?? t("input") }}<span class="spacer" />
          <slot name="input-actions" />
          <button v-if="sample !== undefined" class="icon-btn" @click="input = sample">{{ t("sample") }}</button>
          <button class="icon-btn" :disabled="!input && !canRestore" @click="clearOrRestore">
            {{ canRestore ? lang("撤销清空", "Restore") : t("clear") }}
          </button>
        </div>
        <textarea
          :aria-label="inputLabel ?? t('input')"
          v-model="input"
          :class="{ mono }"
          spellcheck="false"
          autocomplete="off"
          :placeholder="placeholder"
          autofocus
          @input="previous = ''"
        />
      </div>
      <div
        v-if="!maximized"
        role="separator"
        aria-orientation="vertical"
        :aria-label="lang('调整分栏宽度', 'Resize panes')"
        :title="lang('拖动调整分栏，双击平分', 'Drag to resize, double-click to reset')"
        tabindex="0"
        class="divider"
        :aria-valuenow="Math.round(position)"
        aria-valuemin="22"
        aria-valuemax="78"
        @pointerdown="start"
        @pointermove="slide"
        @lostpointercapture="drag = false"
        @dblclick="position = 50"
        @keydown="step"
      />
      <div class="pane output-pane">
        <div class="pane-head">
          {{ outputLabel ?? t("output") }}<span class="spacer" />
          <slot name="output-actions" />
          <button
            v-if="swap"
            class="icon-btn"
            :title="t('swap')"
            :aria-label="t('swap')"
            :disabled="!props.output"
            @click="
              input = props.output;
              maximized = false;
              previous = '';
            "
          >
            <Icon name="arrow-left" :size="15" />
          </button>
          <button
            v-if="filename"
            class="icon-btn"
            :title="lang('保存结果', 'Save result')"
            :disabled="!output()"
            @click="download"
          >
            <Icon name="download" :size="15" />
          </button>
          <button
            class="icon-btn"
            :title="maximized ? lang('恢复分栏', 'Restore split') : lang('放大结果', 'Expand result')"
            :aria-pressed="maximized"
            @click="maximized = !maximized"
          >
            <Icon :name="maximized ? 'minimize-2' : 'maximize-2'" :size="15" />
          </button>
          <CopyButton :text="props.output" />
        </div>
        <slot name="output">
          <pre class="out selectable" :class="{ mono, wrap: wrapOutput }">{{ props.output }}</pre>
        </slot>
      </div>
    </div>
    <slot name="footer" />
  </div>
</template>

<style scoped>
.text-panes {
  flex: 1;
  min-height: 0;
  display: flex;
  flex-direction: column;
  gap: 10px;
}
.opts-row {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 8px 10px;
  min-height: 28px;
}
.status {
  max-width: 55%;
  overflow: hidden;
  white-space: nowrap;
  text-overflow: ellipsis;
}
.panes {
  flex: 1;
  min-height: 0;
  display: grid;
  grid-template-columns: minmax(0, calc(var(--left) - 6px)) 12px minmax(0, 1fr);
}
textarea,
.out {
  flex: 1;
  min-height: 0;
  margin: 0;
  padding: 10px 12px;
  border: 0;
  background: transparent;
  resize: none;
  outline: none;
  overflow: auto;
  font-size: 13px;
  line-height: 1.6;
}
.mono {
  font: 12.5px/1.55 var(--mono);
}
textarea {
  white-space: pre-wrap;
  word-break: break-word;
}
.out {
  white-space: pre;
}
.out.wrap {
  white-space: pre-wrap;
  word-break: break-word;
}
.compare {
  display: flex;
  align-items: center;
  gap: 6px;
  font-size: 12px;
  color: var(--accent);
}
.panes.maximized {
  grid-template-columns: minmax(0, 1fr);
}
.pane {
  overflow: hidden;
}
.divider {
  position: relative;
  cursor: col-resize;
  touch-action: none;
  display: grid;
  place-items: center;
}
.divider:before {
  content: "";
  position: absolute;
  height: 32px;
  width: 3px;
  border-radius: 4px;
  background: var(--wb-edge);
  transition:
    height 0.2s var(--ease),
    background-color 0.2s;
}
.divider:hover:before,
.divider:focus-visible:before,
.drag .divider:before {
  height: 55px;
  background: var(--brand);
}
.panes.drag :is(textarea, .out) {
  pointer-events: none;
}
.panes .pane-head {
  background: color-mix(in srgb, var(--bg) 55%, var(--panel));
  gap: 4px;
}
.pane-head .icon-btn {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  min-height: 25px;
  padding: 3px 6px;
}
.pane-head .icon-btn:disabled {
  opacity: 0.4;
}
.maximized .output-pane {
  animation: fade-in 0.18s var(--ease);
}
@media (max-width: 840px) {
  .panes {
    grid-template-columns: minmax(0, 1fr);
    grid-template-rows: 1fr 1fr;
    gap: 10px;
  }
  .panes.maximized {
    grid-template-rows: 1fr;
  }
  .divider {
    display: none;
  }
}
.pane-head {
  flex-wrap: wrap;
}
.text-panes .pane textarea:focus-visible {
  outline: 0;
}
.out,
.text-panes textarea {
  padding: 14px 16px;
  line-height: 1.7;
}
.out:empty {
  background: linear-gradient(125deg, var(--panel), var(--wb-bg));
}
</style>
