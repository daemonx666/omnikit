<script setup lang="ts">
import { computed } from "vue";
import { dayKey, editEntry, lang } from "../store";
import { habits, checkHabit, streak } from "./wellness";
const list = computed(() => habits().slice(0, 4));
</script>
<template>
  <div class="habit-card">
    <div v-if="!list.length" class="muted">
      {{ lang("还没有习惯", "No habits yet") }} <button class="link" @click="editEntry('habit')">{{ lang("添加", "Add") }}</button>
    </div>
    <div v-for="e in list" :key="e.id" class="row">
      <span
        ><strong>{{ e.title }}</strong
        ><small>{{ lang("连续", "Streak") }} {{ streak(e.data.days || []) }} {{ lang("天", "days") }}</small></span
      ><button class="btn" @click="checkHabit(e, dayKey())">
        {{ (e.data.days || []).includes(dayKey()) ? lang("已打卡", "Done") : lang("打卡", "Check in") }}
      </button>
    </div>
  </div>
</template>
<style scoped>
.habit-card {
  min-width: 0;
}
.row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  padding: 7px 0;
}
.row span {
  min-width: 0;
  display: flex;
  flex-direction: column;
  gap: 3px;
}
.row strong {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.row small,
.muted {
  color: var(--muted);
  font-size: 12px;
}
.link {
  border: 0;
  background: none;
  color: var(--accent);
  cursor: pointer;
}
</style>
