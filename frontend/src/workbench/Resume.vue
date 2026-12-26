<script setup lang="ts">
import { computed, onMounted, ref } from "vue";
import { lang, byKind, when, clock, editEntry } from "./store";
import { settings } from "../stores/settings";
import { getTool } from "../tools/registry";
import { toolName } from "../lib/search";
import { locale } from "../i18n/i18n";
import { loadDraft } from "../tools/impl/text.markdown/draft";
import { listChats } from "../tools/impl/ai.chat/chatstore";
import ToolGlyph from "./tools/ToolGlyph.vue";
import Icon from "./Icon.vue";
defineProps<{ compact?: boolean }>();
type Row = { name: string; desc: string; url: string; time: number; icon: string; tone: string; toolId?: string };
const chats = ref<Row[]>([]);
onMounted(async () => {
  try {
    const list = (await listChats()).filter((c) => c.messages > 0).slice(0, 20);
    chats.value = list.map((c) => ({
      name: c.title,
      desc: lang("AI 对话", "Chat"),
      url: "/workspace/ai?chat=" + encodeURIComponent(c.id),
      time: c.updated,
      tone: "#8652dc",
      icon: "sparkles",
    }));
  } catch {
    chats.value = [];
  }
});
const draft = loadDraft();
const rows = computed<Row[]>(() => {
  const notes = byKind("note")
    .slice(0, 20)
    .map((n) => ({
      name: n.title,
      desc: n.data.format === "document" ? lang("文档", "Document") : lang("笔记", "Note"),
      url: "/workspace/notes?item=" + n.id,
      time: n.updatedAt,
      icon: "file-text",
      tone: "var(--accent)",
    }));
  const pending = byKind("resume")
    .filter((n) => getTool(n.data.toolId))
    .map((n) => ({
      name: n.title,
      desc: lang("文件任务", "File batch"),
      url: "/tool/" + n.data.toolId + "?resume=" + encodeURIComponent(n.id),
      time: n.updatedAt,
      icon: "files",
      tone: "#199473",
    }));
  if (draft)
    notes.push({
      name:
        draft
          .trim()
          .split("\n")[0]
          .replace(/^#+\s*/, "")
          .slice(0, 60) || "Markdown",
      desc: lang("Markdown 草稿", "Markdown draft"),
      url: "/tool/text.markdown",
      time: Number(localStorage.getItem("omnikit.md.updatedAt") || 0),
      icon: "notebook-pen",
      tone: "var(--accent)",
    });
  const result: Row[] = [...pending, ...notes, ...chats.value].sort((a, b) => b.time - a.time);
  for (const key of settings.recent ?? []) {
    const t = getTool(key);
    if (!t || result.some((x) => x.url.split("?")[0] === "/tool/" + key)) continue;
    result.push({
      name: toolName(t, locale.value).primary,
      desc: lang("最近使用", "Recent tool"),
      url: "/tool/" + key,
      toolId: key,
      time: 0,
      icon: "layout-grid",
      tone: "#199473",
    });
  }
  return result;
});
function since(ts: number) {
  const mins = Math.floor((clock.value - ts) / 60000);
  return !ts ? "" : mins <= 0 ? lang("刚刚", "Now") : mins < 60 ? lang(mins + " 分钟前", mins + "m ago") : when(ts);
}
</script>
<template>
  <div :class="compact ? 'resume-body' : 'wb-page'">
    <div v-if="!compact" class="wb-page-title">
      <h1>{{ lang("继续工作", "Continue working") }}</h1>
    </div>
    <div :class="compact ? '' : 'card wb-panel'">
      <RouterLink v-for="r in rows.slice(0, compact ? 3 : 100)" :key="r.url" class="recent" :to="r.url">
        <ToolGlyph v-if="r.toolId" :id="r.toolId" :size="32" /><span v-else class="wb-tile" :style="{ '--tone': r.tone }"
          ><Icon :name="r.icon" :size="20"
        /></span>
        <div class="wb-grow">
          <span class="wb-clip">{{ r.name }}</span><small>{{ r.desc }}</small>
        </div>
        <small>{{ since(r.time) }}</small><Icon name="chevron-right" :size="15" />
      </RouterLink>
      <template v-if="!rows.length">
        <button class="recent" @click="editEntry('note')">
          <span class="wb-tile"><Icon name="notebook-pen" /></span>
          <div class="wb-grow">
            {{ lang("写一篇笔记", "Write a note") }}<small>{{ lang("知识库", "Knowledge") }}</small>
          </div>
          <Icon name="chevron-right" :size="15" />
        </button>
        <RouterLink class="recent" to="/workspace/ai"
          ><span class="wb-tile" style="--tone: #8652dc"><Icon name="sparkles" /></span>
          <div class="wb-grow">
            {{ lang("开始 AI 对话", "Start a conversation") }}<small>{{ lang("AI 助手", "AI assistant") }}</small>
          </div>
          <Icon name="chevron-right" :size="15"
        /></RouterLink>
        <RouterLink class="recent" to="/workspace/tools"
          ><span class="wb-tile" style="--tone: #199473"><Icon name="layout-grid" /></span>
          <div class="wb-grow">
            {{ lang("浏览全部工具", "Browse all tools") }}<small>{{ lang("工具中心", "Tool center") }}</small>
          </div>
          <Icon name="chevron-right" :size="15"
        /></RouterLink>
      </template>
    </div>
  </div>
</template>
<style scoped>
.recent {
  display: flex;
  width: 100%;
  text-align: left;
  align-items: center;
  color: var(--wb-ink);
  gap: 12px;
  height: calc(4 * var(--task-h, 45px) / 3);
  min-width: 0;
  font-weight: 510;
}
.recent:not(:first-child) {
  border-top: 1px solid var(--line);
  border-radius: 0;
}
.recent:hover {
  color: var(--accent);
}
.recent small {
  white-space: nowrap;
  font-weight: 400;
}
.recent > .wb-icon {
  color: var(--muted);
}
.recent .wb-grow small {
  display: block;
  line-height: 1.5;
}
@media (max-width: 1080px) {
  .recent {
    font-size: 13px;
    gap: 9px;
  }
  .recent > .wb-icon {
    display: none;
  }
}
.resume-body .recent {
  font-size: 13.5px;
  gap: 12px;
  height: clamp(48px, 6.7vh, 63px);
  font-weight: 520;
}
.resume-body .recent .wb-tile {
  height: 32px;
  width: 32px;
  background: var(--bg);
  border: 1px solid var(--line);
  color: var(--wb-ink);
  border-radius: 9px;
}
.resume-body .recent .wb-tile :deep(svg) {
  width: 17px;
  height: 17px;
}
.resume-body .wb-grow {
  min-width: 0;
  display: flex;
  align-items: center;
  gap: 11px;
}
.resume-body .recent small {
  font-size: 11.5px;
}
.resume-body .wb-grow small {
  max-width: 35%;
  overflow: hidden;
  text-overflow: ellipsis;
}
.resume-body .recent > .wb-icon {
  transition:
    transform 0.23s var(--ease),
    opacity 0.2s;
  transform: translateX(-3px);
  opacity: 0;
}
.resume-body .recent:is(:hover, :focus-visible) > .wb-icon {
  transform: none;
  opacity: 1;
  color: var(--accent);
}
.resume-body .recent:hover .wb-tile {
  background: var(--accent-soft);
  color: var(--accent);
}
@media (max-width: 1110px) {
  .resume-body .recent .wb-grow small {
    display: none;
  }
}
</style>
