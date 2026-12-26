<script setup lang="ts">
import { computed, ref } from "vue";
import { lang, say } from "./store";
import { prefs, widgets, modes, modeLabel, def, sections } from "./preferences";
import Appearance from "./Appearance.vue";
import Icon from "./Icon.vue";
const keys = computed(() => [...prefs.layout, ...widgets.filter((k) => !prefs.layout.includes(k))]);
const drag = ref(-1),
  selected = ref(-1);
function toggle(k: string) {
  if (prefs.layout.length === 1 && prefs.layout[0] === k) return say(lang("至少保留一个模块", "Keep one section"));
  prefs.layout = prefs.layout.includes(k) ? prefs.layout.filter((x) => x !== k) : [...prefs.layout, k];
  prefs.mode = "custom";
}
function move(i: number, j: number) {
  if (i < 0 || j < 0 || i >= prefs.layout.length || j >= prefs.layout.length) return;
  const [k] = prefs.layout.splice(i, 1);
  prefs.layout.splice(j, 0, k);
  prefs.mode = "custom";
  drag.value = -1;
  selected.value = -1;
}
function choose(k: string) {
  prefs.layout = [...modes[k]];
  prefs.wide = [];
  prefs.mode = k;
}
</script>
<template>
  <div class="wb-page">
    <div class="wb-page-title">
      <h1>{{ lang("工作台设置", "Personalize") }}</h1>
      <RouterLink to="/" class="btn primary">{{ lang("返回首页", "Back to today") }}</RouterLink>
    </div>
    <div class="wb-grid">
      <section class="card wb-panel wb-stack">
        <h2>{{ lang("首页布局", "Home layout") }}</h2>
        <div class="presets">
          <button v-for="(k, i) in Object.keys(modes)" :key="k" :class="{ chosen: prefs.mode === k }" @click="choose(k)">
            <Icon :name="['layout-dashboard', 'briefcase-business', 'coffee', 'focus'][i]" :size="21" />{{ modeLabel(k) }}
          </button>
        </div>
        <div>
          <div
            v-for="(k, i) in keys"
            :key="k"
            :draggable="prefs.layout.includes(k)"
            class="wb-row row"
            :class="{ over: selected === i }"
            @dragstart="drag = i"
            @dragend="
              drag = -1;
              selected = -1;
            "
            @dragover.prevent="selected = i"
            @drop.prevent="move(drag, i)"
          >
            <Icon name="grip-vertical" :size="16" /><Icon :name="def(k).icon" /><span class="wb-grow">{{
              def(k).label
            }}</span>
            <template v-if="prefs.layout.includes(k)">
              <label v-if="!['quick', 'services'].includes(k)" class="check"
                ><input type="checkbox" :value="k" v-model="prefs.wide" />{{ lang("整行", "Full row") }}</label
              >
              <button class="wb-iconbtn" @click="move(i, i - 1)" :disabled="i === 0" :title="lang('上移', 'Move up')">
                <Icon name="arrow-up" :size="15" />
              </button>
              <button
                class="wb-iconbtn"
                @click="move(i, i + 1)"
                :disabled="i === prefs.layout.length - 1"
                :title="lang('下移', 'Move down')"
              >
                <Icon name="arrow-down" :size="15" />
              </button>
            </template>
            <input type="checkbox" :aria-label="def(k).label" :checked="prefs.layout.includes(k)" @change="toggle(k)" />
          </div>
        </div>
      </section>
      <div class="wb-stack">
        <Appearance />
        <section class="card wb-panel wb-form">
          <label class="wb-field"
            >{{ lang("显示名称", "Name")
            }}<input maxlength="18" v-model.trim="prefs.name" :placeholder="lang('个人空间', 'Personal space')"
          /></label>
          <label class="wb-field"
            >{{ lang("启动页面", "Start page")
            }}<select v-model="prefs.start">
              <option v-for="k in sections.flat()" :key="k" :value="k">{{ def(k).label }}</option>
            </select></label
          >
          <label class="wb-field"
            >{{ lang("默认复习时间", "Review time")
            }}<input
              type="time"
              :value="prefs.reviewTime"
              @change="prefs.reviewTime = ($event.target as HTMLInputElement).value || '20:00'"
          /></label>
          <label class="wb-between">
            <span
              >{{ lang("切换工具时保留临时标签", "Keep edited tools in tabs") }}
              <small class="session-note">{{
                lang(
                  "仅在本窗口生效，最多 5 个。关闭标签后有 15 秒可撤销。",
                  "In this window only. Up to 5 tabs, with 15 seconds to undo closing.",
                )
              }}</small>
            </span>
            <input type="checkbox" v-model="prefs.rememberEditors" />
          </label>
          <label class="wb-between"
            >{{ lang("底部系统监控", "System status bar") }}<input type="checkbox" v-model="prefs.metrics"
          /></label>
          <label class="wb-between"
            >{{ lang("首页天气入口", "Show weather") }}<input type="checkbox" v-model="prefs.weather"
          /></label>
          <RouterLink to="/settings/shortcuts">{{ lang("快捷键与后台运行", "Shortcuts & background") }} →</RouterLink>
        </section>
        <section class="card wb-panel">
          <h2>{{ lang("侧栏导航", "Navigation") }}</h2>
          <label class="wb-between item" v-for="k in sections.flat().slice(1)" :key="k"
            >{{ def(k).label
            }}<input
              type="checkbox"
              :checked="!prefs.hidden.includes(k)"
              @change="prefs.hidden = prefs.hidden.includes(k) ? prefs.hidden.filter((x) => x !== k) : [...prefs.hidden, k]"
          /></label>
        </section>
      </div>
    </div>
  </div>
</template>
<style scoped>
.session-note {
  display: block;
  margin-top: 4px;
  font-size: 11px;
  line-height: 1.5;
  color: var(--muted);
  font-weight: 400;
}
.presets {
  display: grid;
  grid-template-columns: repeat(4, 1fr);
  gap: 10px;
}
.presets button {
  display: grid;
  justify-items: center;
  gap: 9px;
  padding: 14px 3px;
  border: 1px solid var(--line);
  border-radius: 10px;
}
.presets .chosen {
  color: var(--accent);
  border-color: var(--accent);
  background: var(--accent-soft);
}
.row {
  min-height: 47px;
  border-top: 1px solid var(--line);
}
.row[draggable="true"] {
  cursor: grab;
}
.row.over {
  border-top-color: var(--accent);
}
.check,
.item {
  font-size: 13px;
  display: flex;
  align-items: center;
  gap: 6px;
}
.item {
  padding: 6px 0;
}
.row button:disabled {
  opacity: 0.32;
}
.row > .wb-icon:first-child {
  color: var(--muted);
}
</style>
