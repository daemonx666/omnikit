<script setup lang="ts">
import { computed, ref } from "vue";
import { useRouter } from "vue-router";
import { agenda, tasks, reviews, dayKey, today, clock, hm, lang, entry, persist, call, say, errorText } from "./store";
import { isInApp } from "../stores/settings";
import { copyText } from "../tools/toolkit/clipboard";
import { aiConfigured, streamAI, userMessage, effectiveModel } from "../tools/toolkit/ai";
import Icon from "./Icon.vue";
defineProps<{ compact?: boolean }>();
import { useConfirmation } from "../components/confirmation";
const ask = useConfirmation();
const router = useRouter(),
  week = ref(false),
  ai = ref(""),
  busy = ref(false);
const due = computed(() => tasks.value.filter((t) => !t.done && t.dueAt && dayKey(t.dueAt) <= today.value));
const done = computed(() =>
  tasks.value.filter((t) => t.done && !t.data.skipped && dayKey(t.data.completedAt || t.updatedAt) === today.value),
);
const brief = computed(() =>
  [
    "## " + today.value,
    lang("待处理", "To do") +
      " " +
      due.value.length +
      " · " +
      lang("已完成", "Done") +
      " " +
      done.value.length +
      " · " +
      lang("待回顾", "Review") +
      " " +
      reviews.value.length,
    ...due.value.map((e) => "- [ ] " + (e.data.allDay ? "" : hm(e.dueAt) + " ") + e.title),
    ...done.value.map((e) => "- [x] " + e.title),
    "### " + lang("日程", "Schedule"),
    ...agenda.value.map((e) => "- " + hm(e.dueAt) + " " + e.title),
    "### " + lang("待回顾", "Review"),
    ...reviews.value.map((e) => "- " + e.title),
  ].join("\n"),
);
const report = ref(""),
  output = computed(() => ai.value || (week.value ? report.value : brief.value));
async function weekly() {
  ai.value = "";
  week.value = true;
  try {
    report.value = isInApp()
      ? await call<string>("Summary", "week")
      : tasks.value
          .filter((t) => t.updatedAt >= clock.value - 7 * 86400000)
          .map((t) => (t.done ? "✓ " : "· ") + t.title)
          .join("\n");
  } catch (e) {
    say(errorText(e));
  }
}
async function save() {
  const note = await persist(
    entry("note", (week.value ? lang("本周回顾", "Week") : lang("今日简报", "Today")) + " · " + today.value, {
      body: output.value,
      data: { format: "summary" },
    }),
  );
  void router.push("/workspace/notes?item=" + note.id);
}
async function summarize() {
  const model = effectiveModel("ai.summarize");
  if (
    !model ||
    !(await ask(lang("将当前简报发送给 ", "Send this brief to ") + model.provider + " · " + model.ref.model + "?"))
  )
    return;
  busy.value = true;
  try {
    const data = await streamAI({
      toolId: "ai.summarize",
      messages: [
        userMessage(
          lang(
            "请按完成事项、待跟进事项、下一步整理这份简报，不要补写事实。",
            "Summarize completed work and next steps using only this brief.",
          ) +
            "\n" +
            output.value,
        ),
      ],
    });
    ai.value = data.text;
  } catch (e) {
    say(errorText(e));
  } finally {
    busy.value = false;
  }
}
</script>
<template>
  <div v-if="compact" class="summary wb-stack">
    <div class="wb-row">
      {{ lang("待办", "Tasks") }} <b>{{ due.length }}</b>　{{ lang("日程", "Events") }} <b>{{ agenda.length }}</b>　{{
        lang("回顾", "Review")
      }}
      <b>{{ reviews.length }}</b>
    </div>
    <p v-for="t in due.slice(0, 2)" :key="t.id" class="wb-clip">{{ t.title }}</p>
    <RouterLink to="/workspace/summary" class="wb-action">{{ lang("查看简报", "Open brief") }} →</RouterLink>
  </div>
  <div v-else class="wb-page">
    <div class="wb-page-title">
      <h1>{{ lang("个人简报", "Briefing") }}</h1>
      <div class="wb-tabs">
        <button
          :class="{ active: !week }"
          @click="
            week = false;
            ai = '';
          "
        >
          {{ lang("今天", "Today") }}</button><button :class="{ active: week }" @click="weekly">
          {{ lang("本周", "This week") }}
        </button>
      </div>
    </div>
    <div class="card wb-panel wb-stack">
      <div class="wb-actions">
        <button class="btn" :disabled="!output" @click="copyText(output).then(() => say(lang('已复制', 'Copied')))">
          {{ lang("复制", "Copy") }}
        </button>
        <button v-if="aiConfigured" class="btn" :disabled="!output || busy" @click="summarize">
          <Icon name="sparkles" :size="16" />{{ busy ? lang("整理中", "Summarizing") : lang("AI 整理", "Summarize") }}
        </button>
        <button class="btn primary" :disabled="!output || busy" @click="save">{{ lang("存入知识库", "Save note") }}</button>
        <RouterLink to="/workspace/automation">{{ lang("配置定时简报", "Schedule a brief") }} →</RouterLink>
      </div>
      <pre>{{ output }}</pre>
    </div>
  </div>
</template>
<style scoped>
.summary b {
  font-size: 19px;
  color: var(--accent);
}
pre {
  font: inherit;
  line-height: 2;
  white-space: pre-wrap;
  overflow-wrap: anywhere;
  user-select: text;
}
</style>
