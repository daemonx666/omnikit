<script setup lang="ts">
/**
 * Standard "input → output" layout (archetype A, text-transform).
 *  - v-model is the input text.
 *  - `output` is shown read-only on the right with Copy and "move to input".
 *  - `status` shows a one-line result on the options row; set `error` to mark it red.
 * Slots: #options (left of the status), #input-actions, #output-actions, #output (custom right pane body),
 *        #footer (below the panes).
 */
import CopyButton from "./CopyButton.vue";
import { defineMessages, useToolI18n } from "./i18n";

const input = defineModel<string>({ required: true });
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
  }>(),
  { output: "", mono: true, wrapOutput: false, swap: true },
);
const { t } = useToolI18n(
  defineMessages({
    "zh-CN": { input: "输入", output: "输出", sample: "示例", clear: "清空", swap: "输出移到输入" },
    en: { input: "Input", output: "Output", sample: "Sample", clear: "Clear", swap: "Move output to input" },
  }),
);
</script>

<template>
  <div class="text-panes">
    <div class="opts-row">
      <slot name="options" />
      <span class="spacer" />
      <span v-if="status" class="status" :class="error ? 'danger' : 'ok'" :title="status">{{ status }}</span>
    </div>
    <div class="panes">
      <div class="pane">
        <div class="pane-head">
          {{ inputLabel ?? t("input") }}<span class="spacer" />
          <slot name="input-actions" />
          <button v-if="sample !== undefined" class="icon-btn" @click="input = sample">{{ t("sample") }}</button>
          <button class="icon-btn" :disabled="!input" @click="input = ''">{{ t("clear") }}</button>
        </div>
        <textarea
          v-model="input"
          :class="{ mono }"
          spellcheck="false"
          autocomplete="off"
          :placeholder="placeholder"
          autofocus
        />
      </div>
      <div class="pane">
        <div class="pane-head">
          {{ outputLabel ?? t("output") }}<span class="spacer" />
          <slot name="output-actions" />
          <button v-if="swap" class="icon-btn" :disabled="!props.output" @click="input = props.output">{{ t("swap") }}</button>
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
  grid-template-columns: 1fr 1fr;
  gap: 12px;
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
</style>
