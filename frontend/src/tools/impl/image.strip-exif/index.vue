<script setup lang="ts">
import { computed } from "vue";
import FileBatch, { type BatchItem } from "../../toolkit/FileBatch.vue";
import { usePersisted } from "../../toolkit/persisted";
import { useToolI18n } from "../../toolkit/i18n";
import messages from "./messages";

const ID = "image.strip-exif";
const EXTS = ["jpg", "jpeg", "png", "webp"];
const { t } = useToolI18n(messages);

const o = usePersisted(ID, "opts", { keepOrientation: false });
const options = computed(() => ({ keepOrientation: o.value.keepOrientation }));

function removed(x: BatchItem): string[] {
  const d = x.result?.data as { removed?: string[] } | undefined;
  return d?.removed ?? [];
}
const none = (x: BatchItem) => x.status === "done" && removed(x).length === 0;
</script>

<template>
  <FileBatch :tool-id="ID" :exts="EXTS" :options="options" thumbs :start-label="t('start')">
    <template #row="{ item }">
      <div v-if="item.status === 'done'" class="fb-detail">
        <span v-if="none(item)" class="muted">{{ t("none") }}</span>
        <template v-else>
          <span v-if="removed(item).includes('GPS')" class="ok">{{ t("gps") }} · </span>
          <span class="muted">{{ t("removed", { list: item.result?.note ?? "" }) }}</span>
        </template>
      </div>
    </template>
    <template #options>
      <div class="field">
        <label class="check"><input v-model="o.keepOrientation" type="checkbox" /> {{ t("keepOrientation") }}</label>
        <p class="hint">{{ t("keepOrientationHint") }}</p>
      </div>
      <p class="hint">{{ t("hint") }}</p>
    </template>
  </FileBatch>
</template>
