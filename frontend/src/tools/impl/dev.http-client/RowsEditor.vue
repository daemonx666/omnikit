<script setup lang="ts">
// Editable name/value table with enable checkboxes. Edits the rows array in place.
import type { Row } from "./request";

const props = defineProps<{ rows: Row[]; namePlaceholder: string; valuePlaceholder: string; addLabel: string; removeLabel: string; mono?: boolean }>();

function add() {
  props.rows.push({ enabled: true, name: "", value: "" });
}
function remove(i: number) {
  props.rows.splice(i, 1);
}
</script>

<template>
  <div class="rows">
    <div v-for="(r, i) in rows" :key="i" class="row">
      <input v-model="r.enabled" type="checkbox" />
      <input v-model="r.name" type="text" :class="{ mono }" :placeholder="namePlaceholder" spellcheck="false" autocomplete="off" />
      <input v-model="r.value" type="text" :class="{ mono }" :placeholder="valuePlaceholder" spellcheck="false" autocomplete="off" />
      <button class="icon-btn" :title="removeLabel" :aria-label="removeLabel" @click="remove(i)">✕</button>
    </div>
    <button class="btn add" @click="add">+ {{ addLabel }}</button>
  </div>
</template>

<style scoped>
.rows {
  display: flex;
  flex-direction: column;
  gap: 6px;
}
.row {
  display: grid;
  grid-template-columns: 18px minmax(0, 1fr) minmax(0, 1.4fr) 28px;
  gap: 6px;
  align-items: center;
}
.row input[type="text"] {
  min-width: 0;
  width: 100%;
}
.add {
  align-self: flex-start;
}
</style>
