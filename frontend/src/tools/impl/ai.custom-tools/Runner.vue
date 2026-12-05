<script setup lang="ts">
// Page for /tool/ai.custom.<id>: runs a saved custom AI tool.
import { computed } from "vue";
import { useRoute } from "vue-router";
import { settings } from "../../../stores/settings";
import { useToolI18n } from "../../toolkit/i18n";
import { customSlug } from "../../custom";
import messages from "./messages";
import ToolRun from "./ToolRun.vue";

const { t } = useToolI18n(messages);
const route = useRoute();
const toolId = computed(() => String(route.params.id ?? ""));
const tool = computed(() => (settings.aiCustomTools ?? []).find((x) => x.id === customSlug(toolId.value)));
</script>

<template>
  <div class="tool-page">
    <template v-if="tool">
      <p v-if="tool.description" class="muted desc">{{ tool.description }}</p>
      <ToolRun :key="toolId" :tool="tool" :tool-id="toolId">
        <template #toolbar>
          <RouterLink class="btn" :to="{ path: '/tool/ai.custom-tools', query: { edit: tool.id } }">{{ t("edit") }}</RouterLink>
        </template>
      </ToolRun>
    </template>
    <div v-else class="pane missing">
      <p class="muted">{{ t("missingTool") }}</p>
      <RouterLink class="btn" to="/tool/ai.custom-tools">{{ t("manage") }}</RouterLink>
    </div>
  </div>
</template>

<style scoped>
.desc {
  margin: 0;
}
.missing {
  padding: 24px;
  align-items: center;
  gap: 10px;
}
</style>
