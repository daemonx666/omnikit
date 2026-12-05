<script setup lang="ts">
// Model selector for an AI tool. "Default" follows Settings → AI; picking a model
// saves an override for this tool. Shows a link to settings when nothing is set up.
import { computed } from "vue";
import { settings } from "../../stores/settings";
import { defineMessages, useToolI18n } from "./i18n";
import { effectiveModel, modelChoices, setToolModel } from "./ai";

const props = defineProps<{ toolId: string }>();
const { t } = useToolI18n(
  defineMessages({
    "zh-CN": { model: "模型", useDefault: "默认（{model}）", none: "未设置模型", setup: "设置 AI" },
    en: { model: "Model", useDefault: "Default ({model})", none: "No model set up", setup: "Set up AI" },
  }),
);
const override = computed(() => settings.aiToolModels?.[props.toolId]);
const value = computed({
  get: () => (override.value?.model ? `${override.value.provider}\u0000${override.value.model}` : ""),
  set: (v: string) => {
    if (!v) return setToolModel(props.toolId, null);
    const [provider, model] = v.split("\u0000");
    setToolModel(props.toolId, { provider, model });
  },
});
const defaultLabel = computed(() => {
  const d = effectiveModel("");
  return d ? d.label : t("none");
});
</script>

<template>
  <label class="ai-model">
    <span class="muted">{{ t("model") }}</span>
    <select v-if="modelChoices.length" v-model="value">
      <option value="">{{ t("useDefault", { model: defaultLabel }) }}</option>
      <option v-for="c in modelChoices" :key="c.label" :value="`${c.ref.provider}\u0000${c.ref.model}`">{{ c.label }}</option>
    </select>
    <RouterLink v-else to="/settings/ai" class="btn">{{ t("setup") }}</RouterLink>
  </label>
</template>

<style scoped>
.ai-model {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  min-width: 0;
}
.ai-model select {
  max-width: 280px;
}
</style>
