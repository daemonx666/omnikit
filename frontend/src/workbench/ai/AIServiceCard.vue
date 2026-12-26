<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref } from "vue";
import { Call } from "@wailsio/runtime";
import { isInApp } from "../../stores/settings";
import { lang, when, clock } from "../store";
import Icon from "../Icon.vue";
type WindowInfo = { remaining: number; bucket: string; minutes: number; resetsAt: number };
type Client = { id: string; plan?: string; state: string; auth?: string; windows?: WindowInfo[]; issue?: string };
const client = ref<Client>(),
  progress = ref(false),
  problem = ref(false);
const threshold = Number(localStorage.getItem("workbench.ai.threshold") ?? 15);
const auto = () => localStorage.getItem("workbench.ai.auto") !== "false";
const active = computed(() => {
  const available = client.value?.windows?.filter((w) => !w.resetsAt || w.resetsAt * 1000 > clock.value) ?? [];
  return available.find((w) => threshold > 0 && w.remaining <= threshold) ?? available[0];
});
const plan = computed(() => {
  const p = client.value?.plan;
  return p === "self_serve_business_prolite" ? "Business ProLite" : p?.replaceAll("_", " ") || "";
});
const state = computed(() => {
  if (progress.value && !client.value) return lang("读取中", "Checking");
  if (!isInApp()) return lang("桌面端可用", "Desktop only");
  if (problem.value) return lang("读取失败", "Unavailable");
  return (
    (
      {
        configured: lang("已配置", "Configured"),
        installed: lang("已安装", "Installed"),
        unknown: lang("状态未知", "Unknown"),
        absent: lang("未检测到", "Not found"),
        signedOut: lang("未登录", "Signed out"),
        signedIn: lang("已登录", "Signed in"),
      } as Record<string, string>
    )[client.value?.state || ""] || lang("未读取", "Not checked")
  );
});
const bucket = computed(() =>
  active.value?.bucket && active.value.bucket.toLowerCase() !== "codex" ? active.value.bucket + " · " : "",
);
const label = computed(() => {
  const m = active.value?.minutes ?? 0;
  return m === 10080
    ? lang("周额度剩余", "Week left")
    : m === 1440
      ? lang("日额度剩余", "Day left")
      : m > 0
        ? (m % 60 === 0 ? m / 60 + lang(" 小时", "h") : m + lang(" 分钟", " min")) + lang("额度剩余", " left")
        : lang("剩余额度", "Remaining");
});
async function refresh(force = false) {
  if (progress.value || !isInApp() || (!force && (!auto() || document.hidden))) return;
  progress.value = true;
  try {
    const result = await Call.ByName("github.com/daemonx666/omnikit/internal/localai.Service.Refresh", force);
    client.value = result.clients?.find((x: Client) => x.id === "codex");
    problem.value = false;
  } catch {
    problem.value = true;
    client.value = undefined;
  } finally {
    progress.value = false;
  }
}
let timer: ReturnType<typeof setInterval> | undefined;
const onVisible = () => {
  if (!document.hidden) void refresh();
};
onMounted(() => {
  void refresh();
  timer = setInterval(onVisible, 300000);
  document.addEventListener("visibilitychange", onVisible);
});
onUnmounted(() => {
  clearInterval(timer);
  document.removeEventListener("visibilitychange", onVisible);
});
</script>
<template>
  <section class="card wb-row ai-strip">
    <RouterLink to="/workspace/services" class="wb-row"
      ><Icon name="sparkles" /><b>{{ lang("AI 服务", "AI services") }}</b></RouterLink
    >
    <div class="wb-row wb-grow">
      <b>Codex</b><span class="wb-badge" :class="{ green: client?.state === 'signedIn' }">{{ state }}</span
      ><small class="wb-clip">{{ plan }}</small>
    </div>
    <template v-if="active">
      <div class="meter" :class="{ low: threshold > 0 && active.remaining <= threshold }">
        <div class="wb-between">
          <small class="wb-clip" :title="bucket + label">{{ bucket + label }}</small><b
            >{{ Math.floor(active.remaining) }}%</b
          >
        </div>
        <div class="track"><i :style="{ width: active.remaining + '%' }" /></div>
      </div>
      <small v-if="active.resetsAt" class="reset">{{ when(active.resetsAt * 1000) }} {{ lang("重置", "reset") }}</small>
    </template>
    <small v-else-if="client?.issue">{{ lang("暂无额度数据", "Quota unavailable") }}</small>
    <button
      v-if="isInApp()"
      :disabled="progress"
      class="wb-iconbtn"
      :title="lang('刷新额度', 'Refresh')"
      @click="refresh(true)"
    >
      <Icon name="refresh-cw" :size="15" />
    </button>
    <RouterLink class="wb-iconbtn" to="/workspace/services" :title="lang('管理 AI 服务', 'Manage AI services')"
      ><Icon name="chevron-right" :size="17"
    /></RouterLink>
  </section>
</template>
<style scoped>
.ai-strip {
  gap: 14px;
  min-height: clamp(53px, 7.5vh, 70px);
  padding: 7px var(--in, 18px);
}
.ai-strip > a:first-child {
  padding-right: 15px;
  border-right: 1px solid var(--line);
}
.ai-strip > a b {
  font-size: 15px;
  color: var(--text);
  white-space: nowrap;
}
.meter {
  width: 28%;
  max-width: 290px;
  font-size: 13px;
}
.track {
  border-radius: 5px;
  background: var(--soft);
  height: 5px;
  margin-top: 4px;
  overflow: hidden;
}
.track i {
  display: block;
  height: 100%;
  background: var(--accent);
}
.low i {
  background: #de8127;
}
.low b {
  color: var(--danger);
}
.wb-iconbtn {
  margin-inline: -5px;
}
@media (max-width: 1080px) {
  .reset {
    display: none;
  }
  .ai-strip {
    gap: 10px;
  }
}
.ai-strip {
  font-size: 13px;
}
.ai-strip > a b {
  font-size: 13.5px;
}
.ai-strip .track i {
  transition: width 0.48s var(--ease);
}
.ai-strip .wb-badge.green {
  color: var(--ok);
  background: color-mix(in srgb, var(--ok) 9%, var(--panel));
}
button[disabled] :deep(svg) {
  animation: rotating 1.2s linear infinite;
}
@keyframes rotating {
  to {
    transform: rotate(360deg);
  }
}
</style>
