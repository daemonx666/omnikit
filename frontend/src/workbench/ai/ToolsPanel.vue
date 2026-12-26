<script setup lang="ts">
import { ref } from "vue";
import { Call } from "@wailsio/runtime";
import { useRouter } from "vue-router";
import { useI18n } from "../../i18n/i18n";
import { completeAI, userMessage } from "../../tools/toolkit/ai";
import { sendToTool } from "../../stores/handoff";
import { getTool } from "../../tools/registry";
import { entry, persist, records } from "../store";
import { useConfirmation } from "../../components/confirmation";
const ask = useConfirmation();
const emit = defineEmits<{ attach: [text: string] }>();
const { locale } = useI18n(),
  router = useRouter();
const zh = () => locale.value !== "en";
const mode = ref("trim"),
  input = ref(""),
  second = ref(""),
  endpoint = ref(""),
  name = ref(""),
  target = ref(""),
  result = ref(""),
  error = ref(""),
  loading = ref(false),
  suggestion = ref("");
const options = ["trim", "sha256", "json", "count", "timestamp", "compare", "search", "task", "tool", "mcp"];
async function suggest() {
  if (
    !(await ask(
      zh()
        ? "将输入内容发送给已配置的 AI 模型，以生成工具建议？"
        : "Send the input to your configured AI model to suggest a tool?",
    ))
  )
    return;
  loading.value = true;
  error.value = "";
  try {
    const response = await completeAI({
      toolId: "ai.chat",
      system:
        'Suggest exactly one tool for the input. Return only JSON {"tool":string,"input":string,"second":string}. Allowed tools: trim, sha256, json, count, timestamp, compare, search, task, tool. Never execute anything. For tool set second to a tool id. Do not suggest MCP.',
      messages: [userMessage(input.value)],
      json: true,
    });
    const raw = response.text
      .trim()
      .replace(/^```(?:json)?\s*/i, "")
      .replace(/\s*```$/, "");
    const proposed = JSON.parse(raw) as { tool?: unknown; input?: unknown; second?: unknown };
    if (
      typeof proposed.tool !== "string" ||
      !options.includes(proposed.tool) ||
      proposed.tool === "mcp" ||
      typeof proposed.input !== "string" ||
      proposed.input.length > 100000 ||
      (proposed.second !== undefined && typeof proposed.second !== "string")
    )
      throw new Error("Invalid tool suggestion");
    suggestion.value = JSON.stringify(proposed, null, 2);
  } catch (e) {
    error.value = String(e);
  } finally {
    loading.value = false;
  }
}
function accept() {
  try {
    const p = JSON.parse(suggestion.value);
    if (!options.includes(p.tool) || p.tool === "mcp" || typeof p.input !== "string") throw new Error("Invalid suggestion");
    mode.value = p.tool;
    input.value = p.input;
    second.value = typeof p.second === "string" ? p.second : "";
    if (p.tool === "tool") target.value = second.value;
    suggestion.value = "";
  } catch (e) {
    error.value = String(e);
  }
}
async function list() {
  const requestedEndpoint = endpoint.value;
  if (!(await ask((zh() ? "连接 MCP 服务并读取工具列表？\n" : "Connect to MCP server and list tools?\n") + endpoint.value)))
    return;
  if (endpoint.value !== requestedEndpoint) return;
  loading.value = true;
  error.value = "";
  try {
    result.value = await Call.ByName("github.com/daemonx666/omnikit/internal/localai.Service.MCPList", requestedEndpoint);
  } catch (e) {
    error.value = String(e);
  } finally {
    loading.value = false;
  }
}
async function run() {
  const identity = JSON.stringify([mode.value, endpoint.value, name.value, input.value, second.value, target.value]);
  const description =
    mode.value === "mcp"
      ? `${endpoint.value}\n${name.value}\n${input.value}`
      : `${mode.value}\n${input.value}\n${mode.value === "tool" ? target.value : second.value}`;
  if (!(await ask((zh() ? "确认执行以下操作？\n\n" : "Run this operation?\n\n") + description))) return;
  if (identity !== JSON.stringify([mode.value, endpoint.value, name.value, input.value, second.value, target.value])) return;
  loading.value = true;
  error.value = "";
  result.value = "";
  try {
    switch (mode.value) {
      case "mcp":
        result.value = await Call.ByName(
          "github.com/daemonx666/omnikit/internal/localai.Service.MCPCall",
          endpoint.value,
          name.value,
          input.value,
        );
        break;
      case "trim":
      case "sha256":
        result.value = await Call.ByName(
          "github.com/daemonx666/omnikit/internal/localai.Service.LocalTool",
          mode.value,
          input.value,
        );
        break;
      case "json":
        result.value = JSON.stringify(JSON.parse(input.value), null, 2);
        break;
      case "count":
        result.value = JSON.stringify(
          {
            characters: [...input.value].length,
            words: input.value.trim() ? input.value.trim().split(/\s+/).length : 0,
            lines: input.value ? input.value.split(/\r?\n/).length : 0,
          },
          null,
          2,
        );
        break;
      case "timestamp": {
        const value = input.value.trim();
        const date = value
          ? new Date(/^\d+$/.test(value) ? Number(value) * (value.length <= 10 ? 1000 : 1) : value)
          : new Date();
        if (isNaN(date.getTime())) throw new Error("Invalid date");
        result.value = `${date.toISOString()}\n${Math.floor(date.getTime() / 1000)}\n${date.getTime()}`;
        break;
      }
      case "compare":
        result.value =
          input.value === second.value
            ? zh()
              ? "内容相同"
              : "Identical"
            : (zh() ? "内容不同" : "Different") + `\nA: ${[...input.value].length}\nB: ${[...second.value].length}`;
        break;
      case "search": {
        const q = input.value.trim().toLowerCase();
        if (!q) throw new Error("Search query is empty");
        result.value = JSON.stringify(
          records.value
            .filter((r) => r.kind === "note" && `${r.title}\n${r.body}`.toLowerCase().includes(q))
            .map((r) => ({ id: r.id, title: r.title, body: r.body })),
          null,
          2,
        );
        break;
      }
      case "task":
        if (!input.value.trim()) throw new Error("Task title is empty");
        await persist(entry("task", input.value.trim(), { body: second.value, dueAt: Date.now(), nextAt: 0 }));
        result.value = zh() ? "待办已创建" : "Task created";
        break;
      case "tool":
        if (!/^[a-z0-9][a-z0-9._-]*$/i.test(target.value) || !getTool(target.value)) throw new Error("Invalid tool id");
        await sendToTool(router, target.value, input.value);
        break;
    }
  } catch (e) {
    error.value = String(e);
  } finally {
    loading.value = false;
  }
}
</script>
<template>
  <section class="card tools">
    <div class="row">
      <strong>{{ zh() ? "手动工具" : "Manual tools" }}</strong><select v-model="mode">
        <option v-for="o in options" :key="o" :value="o">{{ o }}</option>
      </select>
    </div>
    <template v-if="mode === 'mcp'"
      ><input v-model="endpoint" placeholder="https://example.com/mcp" aria-label="MCP URL" /><input
        v-model="name"
        :placeholder="zh() ? '工具名' : 'Tool name'"
      /><button :disabled="loading || !endpoint" @click="list">
        {{ zh() ? "确认并发现工具" : "Confirm and list tools" }}</button
      ><small>{{
        zh() ? "MCP 参数为 JSON 对象；暂不支持凭据。" : "MCP arguments are JSON objects; credentials are not supported."
      }}</small></template
    ><template v-if="mode === 'tool'"
      ><input v-model="target" :placeholder="zh() ? '目标工具 ID' : 'Target tool ID'" /><small>{{
        zh()
          ? "仅支持接收输入的工具会自动填入内容，其他工具可手动粘贴。"
          : "Only tools supporting handoff fill input automatically; otherwise paste it manually."
      }}</small></template
    ><textarea v-model="input" rows="3" :placeholder="mode === 'mcp' ? '{}' : zh() ? '输入内容' : 'Input'" /><textarea
      v-if="mode === 'compare' || mode === 'task'"
      v-model="second"
      rows="2"
      :placeholder="zh() ? '第二段内容或待办描述' : 'Second text or task description'"
    />
    <div class="row">
      <button :disabled="loading" @click="suggest">{{ zh() ? "请模型建议工具" : "Ask model for suggestion" }}</button><button
        :disabled="loading || (mode === 'mcp' && (!endpoint || !name))"
        @click="run"
      >
        {{ loading ? "…" : zh() ? "预览并执行" : "Preview and run" }}
      </button>
    </div>
    <div v-if="suggestion">
      <textarea v-model="suggestion" rows="5" aria-label="Suggestion" /><button @click="accept">
        {{ zh() ? "采用建议并预览" : "Use suggestion for preview" }}
      </button>
    </div>
    <p v-if="error" class="error">{{ error }}</p>
    <template v-if="result">
      <textarea :value="result" rows="4" readonly />
      <div class="row">
        <button @click="input = result">{{ zh() ? "作为下一步输入" : "Use as next input" }}</button><button
          @click="emit('attach', result)"
        >
          {{ zh() ? "加入对话上下文" : "Add to conversation context" }}
        </button>
      </div></template
    >
  </section>
</template>
<style scoped>
.tools {
  display: grid;
  gap: 8px;
  padding: 12px;
}
.row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
}
.tools textarea,
.tools input {
  width: 100%;
  box-sizing: border-box;
}
.tools small {
  color: #64748b;
}
.error {
  color: #b45309;
  overflow-wrap: anywhere;
}
</style>
