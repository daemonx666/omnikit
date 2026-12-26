<script setup lang="ts">
import { computed } from "vue";
import { byKind, lang, dayKey, today, editEntry, clock } from "./store";
import { addDays, diffDays, specialOf, outsideCoverage } from "../tools/impl/office.workday/workday";
import Icon from "./Icon.vue";
import Markets from "./insights/Markets.vue";
import Weather from "./insights/Weather.vue";
const dates = computed(() =>
  byKind("event")
    .filter((t) => t.dueAt > clock.value)
    .sort((a, b) => a.dueAt - b.dueAt)
    .slice(0, 6),
);
const holidays = computed(() => {
  const list: { date: string; title: string }[] = [];
  for (let i = 0; i < 365 && list.length < 4; i++) {
    const date = addDays(today.value, i);
    if (outsideCoverage(date)) break;
    const day = specialOf(date);
    if (!day || day.work) continue;
    const name = lang(day.zh, day.en);
    if (!list.some((x) => x.title === name)) list.push({ date, title: name });
  }
  return list;
});
</script>
<template>
  <div class="wb-grid">
    <div class="wb-stack">
      <section class="card wb-panel wb-stack">
        <div class="wb-between">
          <h2>{{ lang("自选行情", "Watchlist") }}</h2>
          <Weather />
        </div>
        <Markets />
      </section>
      <section class="card wb-panel wb-actions">
        <RouterLink
          v-for="[id, label] in [
            ['converters.currency', lang('汇率换算', 'Currency')],
            ['converters.lunar', lang('农历与节气', 'Lunar calendar')],
            ['office.workday', lang('工作日计算', 'Workdays')],
            ['converters.timezone', lang('时区', 'Time zones')],
          ]"
          :key="id"
          class="btn"
          :to="'/tool/' + id"
          >{{ label }}</RouterLink
        >
      </section>
    </div>
    <div class="wb-stack">
      <section class="card wb-panel wb-stack">
        <div class="wb-between">
          <h2>{{ lang("日程倒计时", "Countdowns") }}</h2>
          <button class="wb-iconbtn" :title="lang('新建日程', 'New event')" @click="editEntry('event')">
            <Icon name="plus" />
          </button>
        </div>
        <button v-for="d in dates" :key="d.id" class="wb-between" @click="editEntry('event', d)">
          <span class="wb-clip">{{ d.title }}</span
          ><small>{{ diffDays(today, dayKey(d.dueAt)) }} {{ lang("天", "days") }}</small>
        </button>
        <small v-if="!dates.length">{{ lang("没有即将到来的日程", "No upcoming events") }}</small>
      </section>
      <section class="card wb-panel wb-stack">
        <h2>{{ lang("法定节假日", "China holidays") }}</h2>
        <div v-for="h in holidays" :key="h.date" class="wb-between">
          <span>{{ h.title }}</span
          ><small>{{ h.date }}</small>
        </div>
        <small v-if="!holidays.length">{{ lang("本地日历没有后续节假日数据", "No upcoming dates in the local calendar") }}</small>
      </section>
    </div>
  </div>
</template>
