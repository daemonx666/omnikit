<script setup lang="ts">
import { computed, onMounted, ref } from "vue";
import FileBatch from "../../toolkit/FileBatch.vue";
import { isInApp } from "../../../stores/settings";
import { usePersisted } from "../../toolkit/persisted";
import { useToolI18n } from "../../toolkit/i18n";
import * as Vision from "../../../../bindings/github.com/daemonx666/omnikit/internal/tools/visiontools/service";
import BgOptions from "./BgOptions.vue";
import OnnxQueue from "./OnnxQueue.vue";
import messages from "./messages";

const ID = "image.remove-bg";
const EXTS = ["jpg", "jpeg", "png", "webp", "bmp", "tif", "tiff", "avif", "heic", "heif", "gif"];
const { t } = useToolI18n(messages);

const o = usePersisted(ID, "opts", { background: "transparent" as "transparent" | "color", color: "#ffffff", format: "png" as "png" | "jpg", crop: false });
const options = computed(() => ({
  background: o.value.background === "color" ? o.value.color : "transparent",
  format: o.value.format,
  crop: o.value.crop,
}));

// null = still checking.
const native = ref<{ native: boolean; engine: string } | null>(null);
onMounted(async () => {
  if (!isInApp()) {
    native.value = { native: false, engine: "" };
    return;
  }
  try {
    native.value = await Vision.RemoveBgInfo();
  } catch {
    native.value = { native: false, engine: "" };
  }
});
</script>

<template>
  <div v-if="!native" class="muted checking">{{ t("engineChecking") }}</div>
  <FileBatch v-else-if="native.native" :tool-id="ID" :exts="EXTS" :options="options" thumbs :start-label="t('start')">
    <template #options>
      <p class="engine">
        <span class="muted">{{ t("engine") }}</span><br />
        <b>{{ t("engineVision") }}</b>
      </p>
      <BgOptions v-model="o" id="rb" />
      <p class="hint">{{ t("hint") }}</p>
    </template>
  </FileBatch>
  <OnnxQueue v-else :tool-id="ID" :exts="EXTS" :options="options">
    <template #options>
      <BgOptions v-model="o" id="rb" />
      <p class="hint">{{ t("hint") }}</p>
      <p class="hint">{{ t("hintOnnx") }}</p>
    </template>
  </OnnxQueue>
</template>

<style scoped>
.checking {
  padding: 24px;
}
.engine {
  margin: 0 0 12px;
  font-size: 13px;
}
</style>
