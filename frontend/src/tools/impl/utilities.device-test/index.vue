<script setup lang="ts">
import { useToolI18n } from "../../toolkit/i18n";
import { usePersisted } from "../../toolkit/persisted";
import CameraTest from "./CameraTest.vue";
import MicTest from "./MicTest.vue";
import SpeakerTest from "./SpeakerTest.vue";
import messages from "./messages";

const { t } = useToolI18n(messages);
const tab = usePersisted<"camera" | "mic" | "speaker">("utilities.device-test", "tab", "camera");
</script>

<template>
  <div class="tool-page dt">
    <div class="seg" role="tablist">
      <button role="tab" :class="{ on: tab === 'camera' }" :aria-selected="tab === 'camera'" @click="tab = 'camera'">{{ t("tabCamera") }}</button>
      <button role="tab" :class="{ on: tab === 'mic' }" :aria-selected="tab === 'mic'" @click="tab = 'mic'">{{ t("tabMic") }}</button>
      <button role="tab" :class="{ on: tab === 'speaker' }" :aria-selected="tab === 'speaker'" @click="tab = 'speaker'">{{ t("tabSpeaker") }}</button>
    </div>
    <!-- v-if: leaving a tab stops its tracks and audio context -->
    <CameraTest v-if="tab === 'camera'" />
    <MicTest v-else-if="tab === 'mic'" />
    <SpeakerTest v-else />
    <p class="hint">{{ t("local") }}</p>
  </div>
</template>

<style scoped>
.dt {
  gap: 12px;
}
.seg {
  align-self: flex-start;
  flex: none;
}
</style>
