<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from "vue";
import Icon from "../Icon.vue";
import { locale } from "../../i18n/i18n";
import { load, save } from "./api";
import { findMore, getWeather } from "./weatherClient";
import {
  cachedWeather,
  cityKey,
  cityName,
  condition,
  isCity,
  latestOnly,
  matchCities,
  refreshAfter,
  subtitle,
  type City,
  type Snapshot,
} from "./weather";

const t = (zh: string, en: string) => (locale.value === "zh-CN" ? zh : en);
const zh = computed(() => locale.value === "zh-CN");
const initial = load<unknown>("city", null);
const city = ref<City | null>(isCity(initial) ? initial : null);
const cache = ref<Snapshot | null>(cachedWeather(city.value, load("weather", null)));
const current = computed(() => cache.value?.current);
const sky = computed(() => (current.value ? condition(current.value, zh.value) : null));
const anchor = ref<HTMLButtonElement>();
const popup = ref<HTMLElement>();
const field = ref<HTMLInputElement>();
const open = ref(false),
  editing = ref(false),
  loading = ref(false),
  searching = ref(false);
const query = ref(""),
  active = ref(-1),
  extra = ref<City[]>([]),
  checked = ref(false);
const failed = ref(""),
  searchError = ref(""),
  storageFailed = ref(false);
const placement = ref({ left: "10px", top: "10px", maxHeight: "420px" });
const searchRequests = latestOnly(),
  forecasts = latestOnly();
const places = computed(() => {
  const primary = matchCities(query.value);
  const seen = new Set(primary.map(cityKey));
  for (const item of extra.value) {
    const key = cityKey(item);
    if (seen.has(key)) continue;
    primary.push(item);
    seen.add(key);
  }
  return primary;
});
const activeId = computed(() => (active.value < 0 ? undefined : "weather-place-" + active.value));
const title = computed(() => (city.value ? cityName(city.value, zh.value) : ""));
const queryLength = computed(() => Array.from(query.value.trim()).length);
const locationTime = computed(() => {
  const date = current.value?.time;
  if (!date) return "";
  return date.slice(5, 10).replace("-", "/") + " " + date.slice(11, 16);
});
function describe(error: unknown) {
  const message = String((error as Error)?.message ?? error);
  if (message.includes("RATE_LIMIT")) return t("天气服务繁忙，请稍后重试。", "The service is busy. Try again later.");
  if (message.includes("TIMEOUT")) return t("连接超时，请检查网络后重试。", "The request timed out. Check your connection.");
  if (message.includes("INVALID_DATA"))
    return t("天气数据不完整，请稍后重试。", "Incomplete weather data. Try again later.");
  return t("暂时无法连接天气服务，请检查网络。", "Couldn’t reach the weather service. Check your connection.");
}
function persist() {
  try {
    save("city", city.value);
    save("weather", cache.value);
    storageFailed.value = false;
  } catch {
    storageFailed.value = true;
  }
}
function resetSearch() {
  searchRequests.cancel();
  searching.value = false;
  searchError.value = "";
  extra.value = [];
  checked.value = false;
  active.value = -1;
}
watch(query, resetSearch, { flush: "sync" });
async function search() {
  const input = query.value.trim();
  if (!input || searching.value) return;
  if (queryLength.value < 2) {
    searchError.value = t("联网查询至少需要两个字。", "Use at least two characters for online search.");
    return;
  }
  if (queryLength.value > 100) {
    searchError.value = t("请缩短城市名称。", "Use a shorter place name.");
    return;
  }
  const valid = searchRequests.begin();
  searching.value = true;
  searchError.value = "";
  extra.value = [];
  checked.value = false;
  try {
    const result = await findMore(input, zh.value);
    if (!valid()) return;
    extra.value = result;
    checked.value = true;
    active.value = -1;
  } catch (e) {
    if (valid()) searchError.value = describe(e);
  } finally {
    if (valid()) searching.value = false;
  }
}
async function refresh() {
  const selected = city.value;
  if (!selected || loading.value) return;
  const valid = forecasts.begin(),
    key = cityKey(selected);
  loading.value = true;
  failed.value = "";
  try {
    const result = await getWeather(selected);
    if (!valid() || !city.value || key !== cityKey(city.value)) return;
    cache.value = { location: key, received: Date.now(), current: result };
    persist();
  } catch (e) {
    if (valid()) failed.value = describe(e);
  } finally {
    if (valid()) loading.value = false;
  }
}
function resetWeather() {
  forecasts.cancel();
  loading.value = false;
  failed.value = "";
}
function select(c: City) {
  const changed = !city.value || cityKey(city.value) !== cityKey(c);
  resetWeather();
  if (changed) cache.value = null;
  city.value = c;
  editing.value = false;
  resetSearch();
  query.value = "";
  persist();
  void refresh();
  void nextTick(() => popup.value?.focus({ preventScroll: true }));
}
function disable() {
  resetWeather();
  city.value = null;
  cache.value = null;
  persist();
  close(true);
}
function place() {
  if (!open.value || !anchor.value) return;
  const r = anchor.value.getBoundingClientRect();
  const width = popup.value?.offsetWidth || 344;
  const below = window.innerHeight - r.bottom - 22;
  const above = r.top - 22;
  const up = below < 285 && above > below;
  const height = Math.max(100, up ? above : below);
  placement.value = {
    left: Math.max(12, Math.min(window.innerWidth - width - 12, r.left - 8)) + "px",
    top: (up ? Math.max(10, r.top - 8 - Math.min(height, popup.value?.offsetHeight ?? height)) : r.bottom + 9) + "px",
    maxHeight: Math.min(height, 468) + "px",
  };
}
async function changeCity() {
  resetSearch();
  query.value = "";
  editing.value = true;
  await nextTick();
  field.value?.focus({ preventScroll: true });
  place();
}
function close(restore = false) {
  if (!open.value) return;
  open.value = false;
  resetSearch();
  if (restore) anchor.value?.focus({ preventScroll: true });
}
async function toggle() {
  if (open.value) {
    close();
    return;
  }
  open.value = true;
  editing.value = !city.value;
  query.value = "";
  if (city.value && (!cache.value || Date.now() - cache.value.received > refreshAfter)) void refresh();
  await nextTick();
  place();
  (field.value || popup.value)?.focus({ preventScroll: true });
}
function onOuter(ev: Event) {
  if (!open.value || !(ev.target instanceof Node)) return;
  if (!popup.value?.contains(ev.target) && !anchor.value?.contains(ev.target)) close();
}
function onKey(e: KeyboardEvent) {
  if (e.isComposing || e.keyCode === 229) return;
  if (e.key === "Escape") {
    e.preventDefault();
    e.stopPropagation();
    close(true);
    return;
  }
  if (e.target !== field.value) return;
  if (e.key === "Enter") {
    e.preventDefault();
    if (active.value >= 0 && places.value[active.value]) select(places.value[active.value]);
    else if (query.value.trim() && places.value.length) select(places.value[0]);
    else void search();
  } else if ((e.key === "ArrowUp" || e.key === "ArrowDown") && places.value.length) {
    e.preventDefault();
    const n = places.value.length;
    active.value =
      active.value === -1 ? (e.key === "ArrowUp" ? n - 1 : 0) : (active.value + (e.key === "ArrowUp" ? -1 : 1) + n) % n;
    document.getElementById(activeId.value!)?.scrollIntoView({ block: "nearest" });
  }
}
function onScroll(e: Event) {
  if (!open.value || !anchor.value) return;
  if (e.target instanceof Node && !e.target.contains(anchor.value)) return;
  // Nested scrollers and initial dashboard layout can scroll independently.
  // Follow the trigger while it remains visible instead of abandoning a search.
  const r = anchor.value.getBoundingClientRect();
  if (r.bottom < 0 || r.top > window.innerHeight) close();
  else place();
}
let resize: ResizeObserver | undefined;
watch(popup, (el) => {
  resize?.disconnect();
  if (el && typeof ResizeObserver !== "undefined") {
    resize = new ResizeObserver(place);
    resize.observe(el);
  }
});
const refreshIfDue = () => {
  if (
    city.value &&
    document.visibilityState === "visible" &&
    (!cache.value || Date.now() - cache.value.received >= refreshAfter)
  )
    void refresh();
};
let timer: number | undefined;
onMounted(() => {
  refreshIfDue();
  timer = window.setInterval(refreshIfDue, refreshAfter);
  document.addEventListener("pointerdown", onOuter, true);
  document.addEventListener("focusin", onOuter);
  window.addEventListener("resize", place);
  window.addEventListener("scroll", onScroll, true);
  document.addEventListener("visibilitychange", refreshIfDue);
});
onBeforeUnmount(() => {
  forecasts.cancel();
  searchRequests.cancel();
  resize?.disconnect();
  clearInterval(timer);
  document.removeEventListener("pointerdown", onOuter, true);
  document.removeEventListener("focusin", onOuter);
  window.removeEventListener("resize", place);
  window.removeEventListener("scroll", onScroll, true);
  document.removeEventListener("visibilitychange", refreshIfDue);
});
</script>

<template>
  <div class="weather">
    <button
      ref="anchor"
      type="button"
      class="trigger"
      :class="{ expanded: open }"
      aria-haspopup="dialog"
      :aria-expanded="open"
      @click="toggle"
      @keydown.esc="close(true)"
    >
      <Icon :name="sky?.name || 'cloud-sun'" :size="16" />
      <span>{{ city ? title : t("设置天气", "Set weather") }}</span>
      <template v-if="city">
        <span v-if="current">{{ Math.round(current.temperature) }}°C</span>
        <span v-else>{{ loading ? t("更新中…", "Updating…") : t("未更新", "Unavailable") }}</span>
        <span v-if="failed && current" class="stale">{{ t("缓存", "Saved") }}</span>
      </template>
    </button>
    <Teleport to="body">
      <div
        v-if="open"
        class="weather-pop"
        ref="popup"
        role="dialog"
        tabindex="-1"
        :aria-label="t('城市与天气', 'City and weather')"
        :style="placement"
        @keydown="onKey"
      >
        <header>
          <strong>{{ editing ? t("选择城市", "Choose a city") : title }}</strong>
          <button
            v-if="editing && city"
            class="link"
            type="button"
            @click="
              editing = false;
              resetSearch();
            "
          >
            {{ t("返回", "Back") }}
          </button>
          <button v-else-if="!editing" type="button" class="link" @click="changeCity">
            {{ t("更换城市", "Change city") }}
          </button>
          <button class="close" type="button" :aria-label="t('关闭', 'Close')" @click="close(true)">
            <Icon name="x" :size="15" />
          </button>
        </header>
        <template v-if="editing">
          <div class="search">
            <Icon name="search" :size="15" />
            <input
              ref="field"
              v-model="query"
              type="text"
              spellcheck="false"
              maxlength="100"
              role="combobox"
              aria-controls="weather-options"
              aria-autocomplete="list"
              :aria-expanded="!!places.length"
              :aria-activedescendant="activeId"
              :aria-label="t('输入城市名', 'City name')"
              :placeholder="t('搜索城市或拼音', 'Search for a city')"
            />
            <button
              type="button"
              v-if="query"
              class="clear"
              :aria-label="t('清空', 'Clear')"
              @click="
                query = '';
                field?.focus();
              "
            >
              <Icon name="x" :size="13" />
            </button>
          </div>
          <p v-if="!query.trim()" class="caption">{{ t("常用城市", "Popular cities") }}</p>
          <div
            class="results"
            :class="{ quick: !query.trim() }"
            id="weather-options"
            role="listbox"
            :aria-label="t('城市', 'Cities')"
          >
            <button
              v-for="(c, i) in places"
              :key="cityKey(c)"
              :id="'weather-place-' + i"
              type="button"
              role="option"
              :aria-selected="i === active"
              :class="{ active: i === active }"
              @pointermove="active = i"
              @click="select(c)"
            >
              <Icon v-if="query.trim()" name="map-pin" :size="15" />
              <span>{{ cityName(c, zh) }}</span>
              <small v-if="query.trim()">{{ subtitle(c, zh) }}</small>
              <Icon v-if="city && cityKey(city) === cityKey(c)" name="check" :size="14" />
            </button>
          </div>
          <p v-if="searchError" role="alert" class="problem">{{ searchError }}</p>
          <p v-else-if="query.trim() && !places.length && !searching" role="status" class="empty">
            {{
              checked
                ? t("没有找到城市，试试英文名或加上省份。", "No matches. Try another name or add a region.")
                : t("本地未匹配到城市", "No local match")
            }}
          </p>
          <button
            v-if="query.trim() && (!checked || searching)"
            type="button"
            class="online"
            @click="search"
            :disabled="searching || queryLength < 2"
          >
            <Icon :name="searching ? 'refresh-cw' : 'search'" :class="{ spin: searching }" :size="14" />
            {{
              searching
                ? t("正在搜索…", "Searching…")
                : queryLength < 2
                  ? t("联网查询至少两个字", "Enter two or more characters")
                  : places.length
                    ? t("联网搜索更多城市", "Search more cities online")
                    : t("联网搜索", "Search online")
            }}
          </button>
          <p v-else-if="checked && query.trim() && places.length" class="caption" role="status">
            {{ t("搜索完成", "Search complete") }}
          </p>
        </template>
        <template v-else-if="city">
          <div class="summary" v-if="current && sky">
            <Icon :name="sky.name" class="sky" :size="32" />
            <strong>{{ Math.round(current.temperature) }}°</strong>
            <div class="measure">
              <b>{{ sky.label }}</b><span>{{ t("风速", "Wind") }} {{ Number(current.wind.toFixed(1)) }} km/h</span>
            </div>
          </div>
          <p class="caption" v-if="current" :title="current.timezone">
            {{ failed ? t("上次数据", "Last available") : t("当地时间", "Local time") }} · {{ locationTime }}
          </p>
          <p v-if="failed" role="alert" class="problem">{{ failed }}</p>
          <p v-if="loading && !current" class="loading" role="status">{{ t("正在获取天气…", "Getting the weather…") }}</p>
          <div class="actions">
            <button type="button" class="link" :disabled="loading" @click="refresh">
              <Icon name="refresh-cw" :class="{ spin: loading }" :size="13" />{{
                loading ? t("更新中…", "Updating…") : failed ? t("重试", "Retry") : t("刷新", "Refresh")
              }}
            </button>
            <button class="link quiet" type="button" @click="disable">{{ t("关闭天气", "Disable weather") }}</button>
          </div>
        </template>
        <p v-if="storageFailed" role="alert" class="problem">
          {{ t("本地存储不可用，设置仅在当前页面生效。", "Storage is unavailable. Changes apply on this page only.") }}
        </p>
        <footer>GeoNames <span>·</span> Open-Meteo</footer>
      </div>
    </Teleport>
  </div>
</template>

<style scoped>
.weather {
  min-width: 0;
}
.trigger,
.weather-pop button {
  background: none;
  border: 0;
  display: inline-flex;
  align-items: center;
  gap: 6px;
  color: inherit;
  cursor: pointer;
  border-radius: 7px;
  transition:
    color 0.14s,
    background 0.14s;
}
.trigger {
  color: var(--muted);
  padding: 3px 4px;
  margin: -3px -4px;
  max-width: 100%;
  white-space: nowrap;
}
.trigger span:first-of-type {
  max-width: 160px;
  overflow: hidden;
  text-overflow: ellipsis;
}
.trigger:hover,
.trigger.expanded {
  color: var(--accent);
}
.stale {
  font-size: 11px;
}
.weather-pop {
  position: fixed;
  z-index: 220;
  width: min(348px, calc(100vw - 24px));
  background: var(--panel);
  border: 1px solid var(--line);
  border-radius: 16px;
  padding: 14px;
  color: var(--text);
  box-shadow: var(--shadow-float);
  font-size: 13px;
  overflow: auto;
  overscroll-behavior: contain;
  animation: weather-in 0.15s var(--ease);
  outline: none;
}
.weather-pop header,
.actions,
.summary,
.search {
  display: flex;
  align-items: center;
  gap: 8px;
}
.weather-pop header {
  margin-bottom: 12px;
}
.weather-pop header strong {
  font-size: 14px;
  flex: 1;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.weather-pop button:focus-visible,
.trigger:focus-visible {
  outline: 2px solid var(--accent);
  outline-offset: 1px;
}
.close,
.clear {
  width: 25px;
  height: 25px;
  justify-content: center;
}
.weather-pop .close,
.weather-pop .clear,
.weather-pop .quiet {
  color: var(--muted);
}
.weather-pop .link {
  font-weight: 550;
  color: var(--accent);
  padding: 4px 6px;
}
.weather-pop .link.quiet {
  color: var(--muted);
}
.weather-pop button:not(:disabled):hover,
.results button.active {
  background: var(--soft);
}
.weather-pop button:disabled {
  opacity: 0.62;
  cursor: default;
}
.weather-pop .search {
  border: 1px solid var(--line);
  color: var(--muted);
  padding: 0 6px 0 10px;
  border-radius: 9px;
  min-height: 36px;
}
.search:focus-within {
  border-color: var(--accent);
  box-shadow: 0 0 0 3px var(--accent-soft);
}
.search input {
  min-width: 0;
  flex: 1;
  height: 34px;
  color: var(--text);
  background: none;
  border: 0;
  outline: none;
  font: inherit;
  padding: 0;
  box-shadow: none;
}
.results {
  margin-top: 8px;
  max-height: 212px;
  overflow: auto;
  overscroll-behavior: contain;
}
.results button {
  display: flex;
  width: 100%;
  min-height: 36px;
  text-align: left;
  padding: 7px 9px;
}
.results span {
  font-weight: 520;
  overflow-wrap: anywhere;
}
.results :deep(svg) {
  color: var(--muted);
}
.results small {
  margin-left: auto;
  font-size: 12px;
  color: var(--muted);
  text-align: right;
}
.results.quick {
  display: grid;
  grid-template-columns: repeat(4, minmax(0, 1fr));
  gap: 5px;
}
.quick button {
  background: var(--bg);
  padding: 6px 3px;
  min-height: 34px;
  justify-content: center;
  text-align: center;
  font-size: 12.5px;
}
.quick button.active {
  background: var(--accent-soft);
  color: var(--accent);
}
.caption,
.empty,
.loading,
.problem {
  margin: 10px 2px 0;
  line-height: 1.5;
  font-size: 12px;
  color: var(--muted);
}
.problem {
  color: var(--danger);
}
.weather-pop .online {
  width: 100%;
  padding: 8px 9px;
  margin-top: 6px;
  color: var(--accent);
  font-weight: 550;
}
.summary {
  padding: 10px 4px 3px;
  gap: 13px;
}
.sky {
  color: var(--accent);
}
.summary strong {
  font-size: 34px;
  line-height: 1;
  font-weight: 570;
  font-variant-numeric: tabular-nums;
  letter-spacing: -0.035em;
}
.measure {
  display: flex;
  flex-direction: column;
  gap: 2px;
  margin-inline-start: auto;
  text-align: right;
}
.measure span,
.weather-pop footer {
  font-size: 11.5px;
  color: var(--muted);
}
.actions {
  justify-content: space-between;
  margin-top: 12px;
}
.weather-pop footer {
  display: flex;
  justify-content: center;
  gap: 5px;
  padding-top: 10px;
  margin-top: 11px;
  border-top: 1px solid var(--line);
  font-size: 10.5px;
}
.spin {
  animation: weather-spin 0.85s linear infinite;
}
@keyframes weather-spin {
  from {
    transform: rotate(0);
  }
  to {
    transform: rotate(360deg);
  }
}
@keyframes weather-in {
  from {
    opacity: 0;
    transform: translateY(-3px);
  }
  to {
    opacity: 1;
    transform: translateY(0);
  }
}
@media (prefers-reduced-motion: reduce) {
  .weather-pop,
  .spin {
    animation: none;
  }
}
</style>
