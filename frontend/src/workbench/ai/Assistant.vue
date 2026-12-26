<script setup lang="ts">
import { computed, ref, watch } from "vue";
import { useRoute } from "vue-router";
import { records } from "../store";
import { useI18n } from "../../i18n/i18n";
import Chat from "../../tools/impl/ai.chat/index.vue";
import ToolsPanel from "./ToolsPanel.vue";
const { locale } = useI18n();
const route = useRoute();
const attached = ref("");
const note = computed(() =>
  typeof route.query.from === "string" ? records.value.find((r) => r.id === route.query.from && r.kind === "note") : undefined,
);
const zh = () => locale.value !== "en";
type Entry = { id: string; kind: "memory" | "prompt" | "rule"; text: string; enabled: boolean };
function load(): Entry[] {
  try {
    const data: unknown = JSON.parse(localStorage.getItem("workbench.ai.context") || "[]");
    return Array.isArray(data)
      ? data.filter(
          (x): x is Entry =>
            x &&
            typeof x.id === "string" &&
            ["memory", "prompt", "rule"].includes(x.kind) &&
            typeof x.text === "string" &&
            typeof x.enabled === "boolean",
        )
      : [];
  } catch {
    return [];
  }
}
const entries = ref<Entry[]>(load()),
  tools = ref(false),
  show = ref(false),
  kind = ref<Entry["kind"]>("memory"),
  text = ref(""),
  deleting = ref("");
watch(entries, () => localStorage.setItem("workbench.ai.context", JSON.stringify(entries.value)), { deep: true });
const context = computed(() =>
  [...entries.value.filter((e) => e.enabled && e.text.trim()).map((e) => `${e.kind}: ${e.text.trim()}`), attached.value]
    .filter(Boolean)
    .join("\n\n"),
);
function add() {
  if (!text.value.trim()) return;
  entries.value.push({ id: crypto.randomUUID(), kind: kind.value, text: text.value.trim(), enabled: false });
  text.value = "";
}
function remove(id: string) {
  if (deleting.value !== id) {
    deleting.value = id;
    return;
  }
  entries.value = entries.value.filter((e) => e.id !== id);
  deleting.value = "";
}
function label(k: Entry["kind"]) {
  return { memory: zh() ? "记忆" : "Memory", prompt: zh() ? "提示词" : "Prompt", rule: zh() ? "规则" : "Rule" }[k];
}
</script>
<template>
  <div class="assistant">
    <div class="context-bar">
      <button
        class="btn"
        :class="{ primary: tools }"
        @click="
          tools = !tools;
          show = false;
        "
      >
        {{ zh() ? "工具" : "Tools" }}</button><button
        class="btn"
        :class="{ primary: show }"
        @click="
          show = !show;
          tools = false;
        "
      >
        {{ zh() ? "记忆与规则" : "Memory & rules" }} · {{ entries.filter((e) => e.enabled).length }}
      </button>
    </div>
    <div v-if="note" class="notice">
      <span>{{ zh() ? "来源笔记" : "Source note" }}: {{ note.title }}</span
      ><button @click="attached = `${note.title}\n\n${note.body}`">{{ zh() ? "加入对话上下文" : "Add to context" }}</button>
    </div>
    <div v-if="context" class="notice">
      <span>{{
        zh()
          ? "启用的记忆与上下文将发送给当前所选模型或本机 CLI 对应服务。"
          : "Enabled memory and context will be sent to the selected model or local CLI provider."
      }}</span><button v-if="attached" @click="attached = ''">{{ zh() ? "移除附加内容" : "Remove attachment" }}</button>
    </div>
    <section v-if="show" class="context-panel card">
      <p>
        {{ zh() ? "启用的内容会随每次对话发送给所选模型。" : "Enabled entries are sent to the selected model with each request." }}
      </p>
      <div v-for="e in entries" :key="e.id" class="entry">
        <label><input v-model="e.enabled" type="checkbox" /> {{ label(e.kind) }}</label
        ><textarea v-model="e.text" rows="2" :aria-label="label(e.kind)" /><button @click="remove(e.id)">
          {{ deleting === e.id ? (zh() ? "确认删除" : "Confirm") : zh() ? "删除" : "Delete" }}
        </button>
      </div>
      <div class="new-entry">
        <select v-model="kind">
          <option value="memory">{{ label("memory") }}</option>
          <option value="prompt">{{ label("prompt") }}</option>
          <option value="rule">{{ label("rule") }}</option></select
        ><textarea v-model="text" rows="2" :placeholder="zh() ? '输入内容' : 'Enter content'" /><button
          :disabled="!text.trim()"
          @click="add"
        >
          {{ zh() ? "添加" : "Add" }}
        </button>
      </div>
    </section>
    <div v-if="tools" class="tool-wrap"><ToolsPanel @attach="attached = $event" /></div>
    <div class="chat"><Chat :workspace-context="context" /></div>
  </div>
</template>
<style scoped>
.assistant {
  display: flex;
  flex-direction: column;
  height: 100%;
  min-height: 0;
}
.context-bar {
  display: flex;
  justify-content: flex-end;
  gap: 9px;
  padding: 9px 16px;
}
.context-panel {
  margin: 0 16px 8px;
  padding: 12px;
  display: grid;
  gap: 10px;
  max-height: 40%;
  overflow: auto;
}
.context-panel p {
  margin: 0;
  color: #64748b;
  font-size: 12px;
}
.entry,
.new-entry {
  display: flex;
  align-items: start;
  gap: 8px;
}
.entry textarea,
.new-entry textarea {
  flex: 1;
  min-width: 0;
}
.entry label {
  white-space: nowrap;
}
.notice {
  display: flex;
  justify-content: space-between;
  gap: 8px;
  margin: 0 16px 8px;
  padding: 8px;
  background: #eff6ff;
  color: #1e40af;
  font-size: 12px;
}
.tool-wrap {
  margin: 0 16px 8px;
  max-height: 40%;
  overflow: auto;
}
.chat {
  flex: 1;
  min-height: 0;
  display: flex;
  flex-direction: column;
  padding: 0 16px 15px;
}
.context-panel button {
  background: var(--accent-soft);
  color: var(--accent);
  padding: 7px 12px;
  white-space: nowrap;
}
.assistant :deep(.head) {
  flex-wrap: wrap;
}
.assistant :deep(.htitle) {
  flex: 1;
  min-width: 64px;
}
.assistant :deep(.tool-page) {
  min-height: 0;
  flex: 1;
}
@media (max-width: 1120px) {
  .assistant :deep(.ctx .muted) {
    display: none;
  }
  .assistant :deep(.chat .chat) {
    grid-template-columns: 165px minmax(0, 1fr);
  }
}
</style>
