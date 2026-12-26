<script setup lang="ts">
import { onMounted, onUnmounted, ref } from "vue";
import { Call } from "@wailsio/runtime";
import { useI18n } from "../../i18n/i18n";
import { isInApp } from "../../stores/settings";
const { locale } = useI18n();
const zh = () => locale.value !== "en";
const labels: Record<string, string> = { codex: "Codex", claude: "Claude Code", gemini: "Gemini CLI", ollama: "Ollama" };
type Window = { bucket: string; minutes: number; remaining: number; resetsAt: number };
type Client = { id: string; state: string; plan?: string; auth?: string; issue?: string; windows?: Window[] };
const clients = ref<Client[]>([]),
  loading = ref(false),
  error = ref(false),
  checked = ref(0);
const auto = ref(localStorage.getItem("workbench.ai.auto") !== "false");
const threshold = ref(Number(localStorage.getItem("workbench.ai.threshold") ?? 15));
let timer: ReturnType<typeof setInterval> | undefined;
async function refresh(force = false) {
  if (loading.value || !isInApp() || (!force && document.hidden)) return;
  loading.value = true;
  error.value = false;
  try {
    const result = await Call.ByName("github.com/daemonx666/omnikit/internal/localai.Service.Refresh", force);
    clients.value = result.clients ?? [];
    checked.value = result.checkedAt ?? 0;
  } catch {
    clients.value = [];
    error.value = true;
  } finally {
    loading.value = false;
  }
}
function settings() {
  threshold.value = Math.min(100, Math.max(0, Number(threshold.value) || 0));
  localStorage.setItem("workbench.ai.auto", String(auto.value));
  localStorage.setItem("workbench.ai.threshold", String(threshold.value));
}
function status(state: string) {
  const m: Record<string, [string, string]> = {
    signedIn: ["已登录", "Signed in"],
    signedOut: ["未登录", "Signed out"],
    installed: ["已安装", "Installed"],
    configured: ["已配置", "Configured"],
    absent: ["未检测到", "Not found"],
    unsupported: ["暂不支持", "Unsupported"],
    unknown: ["状态未知", "Unknown"],
  };
  return m[state]?.[zh() ? 0 : 1] ?? state;
}
function planName(c: Client) {
  const plans: Record<string, string> = {
    self_serve_business_prolite: "Self Serve Business ProLite",
    self_serve_business_usage_based: "Business · Usage Based",
    plus: "Plus",
    pro: "Pro",
    prolite: "Pro",
    promax: "Pro Max",
    team: "Team",
    business: "Business",
    enterprise: "Enterprise",
    free: "Free",
    max: "Max",
  };
  const auth: Record<string, string> = {
    chatgpt: "ChatGPT",
    chatgptauthtokens: "ChatGPT",
    apikey: "API key",
    oauth_token: "OAuth",
    "claude.ai": "Claude.ai",
  };
  return [plans[(c.plan || "").toLowerCase()] || c.plan, auth[(c.auth || "").toLowerCase()] || c.auth].filter(Boolean).join(" · ");
}
function problem(issue: string) {
  const m: Record<string, [string, string]> = {
    noLimits: ["未返回额度信息", "No quota information returned"],
    timeout: ["读取超时，请重试", "Timed out; retry"],
    incompatible: ["客户端版本不兼容", "Client version is incompatible"],
    unavailable: ["服务暂不可用", "Service unavailable"],
    cliError: ["客户端启动失败", "Could not start client"],
    cancelled: ["读取已取消", "Request cancelled"],
  };
  return m[issue]?.[zh() ? 0 : 1] || (zh() ? "状态暂不可用" : "Status unavailable");
}
function period(w: Window) {
  const t =
    w.minutes === 10080
      ? zh()
        ? "周"
        : "week"
      : w.minutes === 1440
        ? zh()
          ? "日"
          : "day"
        : `${w.minutes} ${zh() ? "分钟" : "min"}`;
  return `${w.bucket} · ${t}`;
}
onMounted(() => {
  if (auto.value) void refresh();
  timer = setInterval(() => {
    if (auto.value) void refresh();
  }, 300000);
});
onUnmounted(() => {
  if (timer) clearInterval(timer);
});
</script>
<template>
  <div class="ai-services">
    <header>
      <div>
        <h1>{{ zh() ? "AI 服务" : "AI services" }}</h1>
        <p>{{ zh() ? "本机客户端与订阅额度" : "Local clients and subscription limits" }}</p>
      </div>
      <button :disabled="loading" @click="refresh(true)">
        {{ loading ? (zh() ? "读取中…" : "Loading…") : zh() ? "刷新" : "Refresh" }}
      </button>
    </header>
    <p v-if="error" class="error">{{ zh() ? "读取失败，请重试。" : "Could not read status. Please retry." }}</p>
    <div v-if="!clients.length && !loading && !error" class="card wb-panel">
      <p>
        {{
          isInApp()
            ? zh()
              ? "点击刷新，读取本机配置。"
              : "Refresh to read local status."
            : zh()
              ? "本机订阅识别需使用桌面版。"
              : "Local subscription status is available on desktop."
        }}
      </p>
    </div>
    <div class="cards">
      <section v-for="c in clients" :key="c.id" class="card client">
        <div class="line">
          <h2>{{ labels[c.id] || c.id }}</h2>
          <span class="badge">{{ status(c.state) }}</span>
        </div>
        <p>{{ planName(c) }}</p>
        <div v-for="(w, i) in c.windows" :key="i" class="quota">
          <div class="line">
            <span>{{ period(w) }} · {{ zh() ? "剩余" : "left" }}</span
            ><strong :class="{ low: threshold > 0 && w.remaining <= threshold }">{{
              w.resetsAt && w.resetsAt * 1000 <= Date.now() ? (zh() ? "待刷新" : "Refresh needed") : Math.floor(w.remaining) + "%"
            }}</strong>
          </div>
          <progress max="100" :value="w.remaining"></progress
          ><small v-if="w.resetsAt">{{ zh() ? "重置于" : "Resets" }} {{ new Date(w.resetsAt * 1000).toLocaleString() }}</small>
        </div>
        <p v-if="c.issue" class="error">{{ problem(c.issue) }}</p>
      </section>
    </div>
    <section class="card options">
      <label><input v-model="auto" type="checkbox" @change="settings" /> {{ zh() ? "自动刷新" : "Automatic refresh" }}</label
      ><label
        >{{ zh() ? "低额度提醒 (%)" : "Low balance threshold (%)" }}
        <input v-model.number="threshold" type="number" min="0" max="100" @change="settings" /></label
      ><small v-if="checked">{{ zh() ? "上次读取" : "Last checked" }} {{ new Date(checked * 1000).toLocaleString() }}</small>
    </section>
  </div>
</template>
<style scoped>
.ai-services {
  display: grid;
  gap: 16px;
  padding: 24px;
  max-width: 1100px;
}
header,
.line {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
}
h1,
h2,
p {
  margin: 0;
}
h1 {
  font-size: 22px;
}
h2 {
  font-size: 16px;
}
p,
small {
  color: #64748b;
}
header p {
  margin-top: 5px;
}
.cards {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(250px, 1fr));
  gap: 12px;
}
.client,
.options {
  padding: 18px;
  display: grid;
  gap: 12px;
}
.badge {
  font-size: 12px;
  color: #2563eb;
  background: #eff6ff;
  border-radius: 12px;
  padding: 4px 9px;
}
.quota {
  display: grid;
  gap: 8px;
  padding-top: 10px;
  border-top: 1px solid #e2e8f0;
}
progress {
  width: 100%;
  height: 7px;
  accent-color: #3b82f6;
}
.low,
.error {
  color: #d97706;
}
.options {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
}
.options input[type="number"] {
  width: 60px;
}
button {
  cursor: pointer;
  padding: 7px 14px;
}
</style>
