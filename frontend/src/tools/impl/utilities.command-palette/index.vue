<script setup lang="ts">
import { useToolI18n } from "../../toolkit/i18n";
import { paletteOpen } from "../../../stores/ui";
import { settings } from "../../../stores/settings";
import { formatAccelerator } from "../../toolkit/desktop";
import messages from "./messages";

const { t } = useToolI18n(messages);
const mod = navigator.platform.startsWith("Mac") ? "⌘" : "Ctrl+";
</script>

<template>
  <div class="tool-page scroll">
    <div class="pane intro">
      <h2>{{ t("title") }}</h2>
      <p class="muted">{{ t("intro") }}</p>
      <button class="btn primary" @click="paletteOpen = true">{{ t("open") }} · {{ mod }}K</button>
    </div>
    <div class="stats">
      <div class="stat"><small>{{ t("inApp") }}</small><b>{{ mod }}K</b></div>
      <div class="stat">
        <small>{{ t("global") }}</small>
        <b v-if="settings.shortcuts?.palette">{{ formatAccelerator(settings.shortcuts.palette) }}</b>
        <b v-else class="small">{{ t("globalOff") }}</b>
        <RouterLink class="small" to="/settings/shortcuts">{{ t("change") }}</RouterLink>
      </div>
    </div>
    <div class="pane list">
      <div class="pane-head">{{ t("tips") }}</div>
      <ul>
        <li>{{ t("tipJson") }}</li>
        <li>{{ t("tipMortgage") }}</li>
        <li>{{ t("tipKeys") }}</li>
      </ul>
    </div>
  </div>
</template>

<style scoped>
.intro {
  padding: 16px;
  align-items: flex-start;
  gap: 4px;
}
h2 {
  margin: 0;
  font-size: 16px;
}
p {
  margin: 0 0 8px;
}
.small {
  font-size: 13px !important;
  font-weight: 500;
}
ul {
  margin: 0;
  padding: 10px 12px 12px 30px;
  line-height: 1.9;
}
</style>
