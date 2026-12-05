<script setup lang="ts">
// The pinned copy of the translate popup: stays open when it loses focus (close with Esc or ×).
import TranslateCard from "../tools/impl/ai.selection-translate/TranslateCard.vue";
</script>

<template>
  <TranslateCard name="ai-translate-pin" pinned />
</template>
