<script setup lang="ts">
import { computed, ref } from "vue";
import { useToolI18n } from "../../toolkit/i18n";
import { offsetLabel, searchZones, zoneName } from "./timezone";
import { tzOffsetMinutes } from "../dev.timestamp/timestamp";
import messages from "./messages";

const props = defineProps<{ placeholder: string; exclude?: string[]; atMs: number }>();
const emit = defineEmits<{ (e: "pick", id: string): void }>();
const { t, locale } = useToolI18n(messages);

const q = ref("");
const open = ref(false);
const matches = computed(() => searchZones(q.value, undefined, 8).filter((z) => !props.exclude?.includes(z)));

function pick(id: string) {
  emit("pick", id);
  q.value = "";
  open.value = false;
}
function onBlur() {
  setTimeout(() => (open.value = false), 150);
}
const label = (id: string) => `${zoneName(id, locale.value)} · ${id} · ${offsetLabel(tzOffsetMinutes(props.atMs, id))}`;
</script>

<template>
  <div class="zp">
    <input
      v-model="q"
      type="text"
      :placeholder="placeholder"
      spellcheck="false"
      @focus="open = true"
      @input="open = true"
      @blur="onBlur"
      @keydown.enter="matches[0] && pick(matches[0])"
      @keydown.esc="open = false"
    />
    <ul v-if="open" class="list">
      <li v-for="z in matches" :key="z" @mousedown.prevent="pick(z)">{{ label(z) }}</li>
      <li v-if="!matches.length" class="muted none">{{ t("noMatch") }}</li>
    </ul>
  </div>
</template>

<style scoped>
.zp {
  position: relative;
}
.zp input {
  width: 100%;
}
.list {
  position: absolute;
  z-index: 20;
  left: 0;
  right: 0;
  top: calc(100% + 2px);
  margin: 0;
  padding: 3px;
  list-style: none;
  background: var(--panel);
  border: 1px solid var(--line);
  border-radius: 6px;
  box-shadow: 0 6px 18px rgb(0 0 0 / 0.18);
  max-height: 240px;
  overflow: auto;
}
.list li {
  padding: 4px 8px;
  border-radius: 4px;
  cursor: pointer;
  font-size: 12px;
}
.list li:hover {
  background: var(--accent-soft);
}
.none {
  cursor: default;
}
</style>
