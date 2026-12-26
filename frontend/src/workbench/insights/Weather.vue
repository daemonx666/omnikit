<script setup lang="ts">
import { onMounted, ref } from "vue";
import Icon from "../Icon.vue";
import { locale } from "../../i18n/i18n";
import { call, load, save } from "./api";
interface City {
  name: string;
  country: string;
  latitude: number;
  longitude: number;
}
interface Weather {
  temperature: number;
  code: number;
  wind: number;
  time: string;
}
const city = ref<City | null>(load("city", null));
const weather = ref<Weather | null>(load("weather", null));
const cities = ref<City[]>([]);
const query = ref("");
const error = ref("");
const open = ref(false);
const busy = ref(false);
const zh = () => locale.value === "zh-CN";
async function search() {
  busy.value = true;
  error.value = "";
  try {
    cities.value = await call<City[]>("Cities", query.value);
  } catch (e) {
    error.value = String(e);
  } finally {
    busy.value = false;
  }
}
async function select(c: City) {
  city.value = c;
  weather.value = null;
  save("city", c);
  save("weather", null);
  cities.value = [];
  await refresh();
}
function disable() {
  city.value = null;
  weather.value = null;
  save("city", null);
  save("weather", null);
  error.value = "";
}
async function refresh() {
  if (!city.value) return;
  busy.value = true;
  error.value = "";
  try {
    weather.value = await call<Weather>("Weather", city.value.latitude, city.value.longitude);
    save("weather", weather.value);
  } catch (e) {
    error.value = String(e);
  } finally {
    busy.value = false;
  }
}
onMounted(() => {
  if (city.value) void refresh();
});
</script>
<template>
  <div class="weather" @keydown.esc.stop="open = false">
    <button class="trigger" :aria-expanded="open" @click="open = !open">
      <Icon name="cloud-sun" :size="15" />{{
        city ? `${city.name} ${weather ? weather.temperature.toFixed(0) + "°C" : "—"}` : zh() ? "设置天气" : "Set weather"
      }}
    </button>
    <div v-if="open" class="pop">
      <strong>{{ zh() ? "选择城市" : "Choose city" }}</strong>
      <form @submit.prevent="search">
        <input v-model="query" :placeholder="zh() ? '输入城市名' : 'City name'" /><button :disabled="busy">
          {{ zh() ? "搜索" : "Search" }}
        </button>
      </form>
      <button v-for="c in cities" :key="`${c.name}-${c.latitude}-${c.longitude}`" class="city" @click="select(c)">
        {{ c.name }}, {{ c.country }}
      </button>
      <p v-if="weather">
        {{ weather.temperature }}°C · {{ zh() ? "风速" : "Wind" }} {{ weather.wind }} km/h · {{ weather.time }}<br /><small
          >Open-Meteo</small
        >
      </p>
      <button v-if="city" @click="refresh">{{ zh() ? "刷新" : "Refresh" }}</button>
      <button v-if="city" @click="disable">{{ zh() ? "关闭天气" : "Disable weather" }}</button>
      <p v-if="error" class="error">{{ error }}</p>
    </div>
  </div>
</template>
<style scoped>
.weather {
  position: relative;
}
.weather .trigger {
  display: flex;
  align-items: center;
  gap: 5px;
  border: 0;
  background: none;
  color: var(--muted);
  cursor: pointer;
}
.trigger:hover {
  color: var(--accent);
}
.pop {
  position: absolute;
  top: 30px;
  right: 0;
  z-index: 20;
  width: 280px;
  padding: 14px;
  background: var(--panel);
  border: 1px solid var(--line);
  border-radius: 10px;
  box-shadow: 0 8px 24px #0003;
  color: var(--text);
}
form {
  display: flex;
  margin: 10px 0;
  gap: 6px;
}
input {
  min-width: 0;
  flex: 1;
}
.city {
  display: block;
  width: 100%;
  text-align: left;
}
p {
  font-size: 12px;
  color: var(--muted);
}
.error {
  color: var(--danger);
}
</style>
