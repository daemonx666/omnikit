<script setup lang="ts">
// Hosts a floating window's page: src/float/<name>.vue, shown without the sidebar.
import { computed, defineAsyncComponent, type Component } from "vue";

const props = defineProps<{ name: string }>();
const pages = import.meta.glob<{ default: Component }>("../float/*.vue");
const page = computed(() => {
  const load = pages[`../float/${props.name}.vue`];
  return load ? defineAsyncComponent(load) : null;
});
</script>

<template>
  <component :is="page" v-if="page" />
  <p v-else class="muted float-missing">{{ name }}</p>
</template>

<style scoped>
.float-missing {
  padding: 16px;
}
</style>
