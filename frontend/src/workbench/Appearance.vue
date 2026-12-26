<script setup lang="ts">
import { computed } from "vue";
import { prefs } from "./preferences";
import { lang } from "./store";
import { settings } from "../stores/settings";
import Icon from "./Icon.vue";
const colors = computed(() => [
  ["ember", "#df642e", lang("陶橙", "Ember")],
  ["jade", "#20816e", lang("松绿", "Pine")],
  ["blue", "#466ac6", lang("靛蓝", "Indigo")],
  ["ink", "#5c6875", lang("石墨", "Graphite")],
]);
const modes = computed(() => [
  ["light", lang("浅色", "Light"), "sun"],
  ["dark", lang("深色", "Dark"), "moon"],
  ["system", lang("跟随系统", "System"), "monitor"],
]);
</script>
<template>
  <section class="appearance card wb-panel">
    <h2>{{ lang("外观", "Appearance") }}</h2>
    <div class="mode" role="group" :aria-label="lang('窗口外观', 'Window appearance')">
      <button
        v-for="[id, label, icon] in modes"
        :key="id"
        :aria-pressed="settings.theme === id"
        @click="settings.theme = id"
      >
        <Icon :name="icon" :size="15" />{{ label }}
      </button>
    </div>
    <div class="tones" role="group" :aria-label="lang('主题色', 'Accent')">
      <button
        v-for="[id, color, label] in colors"
        :key="id"
        :aria-pressed="prefs.pigment === id"
        @click="prefs.pigment = id"
      >
        <i :style="{ '--pigment': color }"><Icon name="check" :size="15" v-if="prefs.pigment === id" /></i>{{ label }}
      </button>
    </div>
    <label class="wb-between">{{ lang("首页插画", "Home artwork") }}<input type="checkbox" v-model="prefs.artwork" /></label>
  </section>
</template>
<style scoped>
.appearance {
  display: grid;
  gap: 15px;
}
.appearance .mode,
.appearance .tones {
  display: flex;
  gap: 4px;
}
.appearance button {
  display: flex;
  align-items: center;
  justify-content: center;
  gap: 5px;
  min-width: 0;
  flex: 1;
  font-size: 12px;
  color: var(--muted);
  padding: 6px 2px;
}
.appearance .mode {
  background: var(--soft);
  border-radius: 10px;
  padding: 3px;
}
.appearance .mode button[aria-pressed="true"] {
  background: var(--panel);
  box-shadow: var(--lift);
  color: var(--text);
}
.appearance .tones button {
  flex-direction: column;
  gap: 8px;
}
.appearance .tones button:hover {
  background: var(--soft);
}
.appearance i {
  display: grid;
  place-items: center;
  width: 24px;
  height: 24px;
  border-radius: 50%;
  background: var(--pigment);
  color: #fff;
}
.appearance [aria-pressed="true"] i {
  outline: 1.5px solid var(--pigment);
  outline-offset: 2px;
}
.appearance label {
  font-size: 13px;
}
@media (max-width: 1160px) {
  .mode button {
    flex-direction: column;
  }
}
</style>
