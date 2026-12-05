<script setup lang="ts">
// Shown by AI tools (and the AI category) when no provider is set up.
import { defineMessages, useToolI18n } from "./i18n";

defineProps<{ compact?: boolean }>();
const { t } = useToolI18n(
  defineMessages({
    "zh-CN": {
      title: "先接入一个 AI 服务",
      body: "AI 工具使用你自己的 API Key，直接连接你选择的服务商：OpenAI、Anthropic（Claude）、Google Gemini，或任何 OpenAI 兼容服务（DeepSeek、通义千问、Kimi、OpenRouter，以及本机运行的 Ollama、LM Studio）。OmniKit 没有服务器，不经过任何中转。",
      key: "API Key 保存在系统钥匙串加密的本地存储里，不写入配置文件。",
      go: "前往 设置 → AI",
    },
    en: {
      title: "Connect an AI service first",
      body: "AI tools use your own API key and talk directly to the provider you choose: OpenAI, Anthropic (Claude), Google Gemini, or any OpenAI-compatible service (DeepSeek, Qwen, Kimi, OpenRouter, or Ollama and LM Studio running on this computer). OmniKit has no server and nothing goes through a middleman.",
      key: "API keys are kept in local storage encrypted with a key in the system keychain, never in the settings file.",
      go: "Open Settings → AI",
    },
  }),
);
</script>

<template>
  <div class="ai-setup pane" :class="{ compact }">
    <b>{{ t("title") }}</b>
    <p class="muted">{{ t("body") }}</p>
    <p v-if="!compact" class="muted">{{ t("key") }}</p>
    <RouterLink to="/settings/ai" class="btn primary">{{ t("go") }}</RouterLink>
  </div>
</template>

<style scoped>
.ai-setup {
  padding: 16px;
  gap: 6px;
  align-items: flex-start;
  max-width: 640px;
}
.ai-setup p {
  margin: 0;
}
.ai-setup.compact {
  padding: 12px 14px;
}
</style>
