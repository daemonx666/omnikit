<script setup lang="ts">
// Options shared by both engines (Vision job and ONNX queue).
import { defineModel } from "vue";
import { useToolI18n } from "../../toolkit/i18n";
import messages from "./messages";

const o = defineModel<{ background: "transparent" | "color"; color: string; format: "png" | "jpg"; crop: boolean }>({ required: true });
const { t } = useToolI18n(messages);
defineProps<{ id: string }>();
</script>

<template>
  <div class="field">
    <span class="label">{{ t("background") }}</span>
    <div class="bgrow">
      <div class="seg">
        <button :class="{ on: o.background === 'transparent' }" @click="o.background = 'transparent'">{{ t("transparent") }}</button>
        <button :class="{ on: o.background === 'color' }" @click="o.background = 'color'">{{ t("color") }}</button>
      </div>
      <input v-if="o.background === 'color'" :id="id + '-c'" v-model="o.color" type="color" class="swatch" :aria-label="t('color')" />
    </div>
  </div>
  <div class="field">
    <label :for="id + '-f'">{{ t("format") }}</label>
    <select :id="id + '-f'" v-model="o.format">
      <option value="png">{{ t("pngHint") }}</option>
      <option value="jpg">{{ t("jpgHint") }}</option>
    </select>
  </div>
  <label class="check" style="margin-bottom: 12px"><input v-model="o.crop" type="checkbox" /> {{ t("crop") }}</label>
</template>

<style scoped>
.bgrow {
  display: flex;
  align-items: center;
  gap: 8px;
}
.swatch {
  width: 36px;
  height: 26px;
  padding: 0;
  border: 1px solid var(--line);
  border-radius: 6px;
  background: var(--panel);
}
</style>
