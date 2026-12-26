<script setup lang="ts">
import { nextTick, onBeforeUnmount, ref, watch } from "vue";
import { locale } from "../i18n/i18n";
import { question, reply } from "./confirmation";
const box = ref<HTMLDialogElement>();
const cancel = ref<HTMLButtonElement>();
function choose(value: boolean) {
  const active = question.value;
  if (!active) return;
  box.value?.close();
  reply(active.key, value);
}
watch(
  question,
  async (q) => {
    if (!q) {
      box.value?.close();
      return;
    }
    await nextTick();
    if (q.key !== question.value?.key) return;
    try {
      if (!box.value) throw Error("confirmation unavailable");
      if (!box.value.open) box.value.showModal();
      cancel.value?.focus({ preventScroll: true });
    } catch {
      reply(q.key, false);
    }
  },
  { immediate: true },
);
onBeforeUnmount(() => choose(false));
</script>
<template>
  <dialog
    ref="box"
    class="omni-confirm"
    role="alertdialog"
    aria-labelledby="omni-confirm-title"
    aria-describedby="omni-confirm-description"
    @cancel.prevent="choose(false)"
    @keydown.stop
    @click.self="choose(false)"
  >
    <div v-if="question" class="content">
      <h3 id="omni-confirm-title">{{ locale === "zh-CN" ? "请确认操作" : "Confirm action" }}</h3>
      <p id="omni-confirm-description">{{ question.message }}</p>
      <footer>
        <button type="button" ref="cancel" class="btn" autofocus @click="choose(false)">
          {{ locale === "zh-CN" ? "取消" : "Cancel" }}
        </button>
        <button type="button" class="btn primary" :class="{ destructive: question.destructive }" @click="choose(true)">
          {{ question.accept }}
        </button>
      </footer>
    </div>
  </dialog>
</template>
<style scoped>
.omni-confirm {
  width: min(424px, calc(100vw - 40px));
  max-height: calc(100vh - 40px);
  border: 1px solid var(--line);
  border-radius: 16px;
  box-shadow: var(--shadow-float);
  padding: 0;
  margin: auto;
  background: var(--panel);
  color: var(--text);
  --wails-draggable: no-drag;
}
.omni-confirm::backdrop {
  background: rgb(15 16 20 / 28%);
}
.content {
  padding: 20px 22px;
}
h3 {
  margin: 0;
  font-size: 16px;
  line-height: 1.4;
}
p {
  white-space: pre-wrap;
  overflow-wrap: anywhere;
  overflow: auto;
  max-height: 45vh;
  margin: 10px 0 20px;
  font-size: 13px;
  line-height: 1.65;
  user-select: text;
  color: var(--muted);
}
footer {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: flex-end;
  gap: 9px;
}
button {
  min-width: 74px;
}
.destructive {
  background: var(--danger);
  border-color: transparent;
  color: var(--panel);
}
</style>
