<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref, watch } from "vue";
import { Call, Events } from "@wailsio/runtime";
import { useRoute, useRouter } from "vue-router";
import { settings, isInApp } from "../../stores/settings";
import { acceleratorFromEvent, shortcutFeedbackText, useShortcutBindings } from "../../tools/toolkit/desktop";
import { useI18n } from "../../i18n/i18n";

type Step = { type: string; value: string; title: string; tool: string; input: string; options: any; allowNetwork: boolean };
type Workflow = {
  id: string;
  name: string;
  enabled: boolean;
  trigger: string;
  intervalMinutes: number;
  at: string;
  weekdays: number[];
  watchPath: string;
  steps: Step[];
  nextRun: string;
  watchStamp: string;
};
type Run = {
  id: string;
  workflowId: string;
  name: string;
  status: string;
  started: string;
  durationMs: number;
  error: string;
  output: string;
};
const { locale } = useI18n();
const zh = () => locale.value !== "en";
const t = (a: string, b: string) => (zh() ? a : b);
const route = useRoute(),
  router = useRouter();
const initialized = ref(false),
  pendingRun = ref(""),
  confirming = ref(false);
const invalidOptions = ref(false);
const workflows = ref<Workflow[]>([]),
  history = ref<Run[]>([]),
  selected = ref(""),
  editing = ref<Workflow | null>(null),
  error = ref(""),
  busy = ref(false);
const prefix = "github.com/daemonx666/omnikit/internal/automation.Service.";
const action = (): Step => ({
  type: "brief",
  value: "day",
  title: "",
  tool: "image.resize",
  input: "",
  options: {},
  allowNetwork: false,
});
const blank = (): Workflow => ({
  id: "",
  name: "",
  enabled: false,
  trigger: "manual",
  intervalMinutes: 60,
  at: "09:00",
  weekdays: [1, 2, 3, 4, 5],
  watchPath: "",
  steps: [action()],
  nextRun: "",
  watchStamp: "",
});
const current = computed(() => workflows.value.find((w) => w.id === selected.value));
const shortcuts = useShortcutBindings();
const shortcutId = computed(() => current.value ? "flow:" + current.value.id : "");
const shortcutState = computed(() => shortcutId.value ? shortcuts.statusFor(shortcutId.value) : undefined);
const shortcutBusy = computed(() => ["pending", "restoring"].includes(shortcutState.value?.kind ?? ""));
const shortcutNote = computed(() => shortcutFeedbackText(
  shortcutState.value, zh(), !!settings.shortcuts?.[shortcutId.value],
));
async function refresh() {
  if (!isInApp()) return;
  try {
    workflows.value = (await Call.ByName(prefix + "List")) ?? [];
    history.value = (await Call.ByName(prefix + "History", selected.value)) ?? [];
  } catch (e) {
    error.value = String(e);
  }
}
async function choose(id: string) {
  selected.value = id;
  editing.value = null;
  await refresh();
}
function edit(w?: Workflow) {
  invalidOptions.value = false;
  editing.value = w ? JSON.parse(JSON.stringify(w)) : blank();
  if (editing.value && !editing.value.weekdays) editing.value.weekdays = [1, 2, 3, 4, 5];
}
function template(kind: string) {
  const w = blank();
  if (kind === "image") {
    w.name = t("批量图片处理", "Batch image processing");
    w.steps = [{ ...action(), type: "file", tool: "image.compress", input: "" }];
  } else {
    w.name = kind === "day" ? t("每日工作简报", "Daily work brief") : t("每周工作报告", "Weekly work report");
    w.trigger = kind === "day" ? "daily" : "weekly";
    w.weekdays = [1];
    w.steps = [
      { ...action(), value: kind },
      { ...action(), type: "note", title: w.name, value: "" },
    ];
  }
  editing.value = w;
  invalidOptions.value = false;
}
async function save() {
  if (!isInApp()) {
    error.value = t("请在桌面端保存并运行工作流。", "Use the desktop app to save and run workflows.");
    return;
  }
  if (!editing.value) return;
  busy.value = true;
  error.value = "";
  try {
    const w = await Call.ByName(prefix + "Save", editing.value);
    selected.value = w.id;
    editing.value = null;
    await refresh();
  } catch (e) {
    error.value = String(e);
  } finally {
    busy.value = false;
  }
}
async function toggle(w: Workflow) {
  try {
    await Call.ByName(prefix + "SetEnabled", w.id, !w.enabled);
    await refresh();
  } catch (e) {
    error.value = String(e);
  }
}
async function run(id: string) {
  try {
    error.value = "";
    await Call.ByName(prefix + "Run", id);
    await refresh();
  } catch (e) {
    error.value = String(e);
  }
}
async function retry(id: string) {
  try {
    await Call.ByName(prefix + "Retry", id);
    await refresh();
  } catch (e) {
    error.value = String(e);
  }
}
function move(i: number, d: number) {
  if (!editing.value) return;
  const a = editing.value.steps,
    j = i + d;
  if (j < 0 || j >= a.length) return;
  [a[i], a[j]] = [a[j], a[i]];
}
function options(s: Step, event: Event) {
  try {
    s.options = JSON.parse((event.target as HTMLTextAreaElement).value);
    invalidOptions.value = false;
    error.value = "";
  } catch {
    invalidOptions.value = true;
    error.value = t("选项必须是有效的 JSON", "Options must be valid JSON");
  }
}
let off: (() => void) | undefined;
let routeVersion = 0;
async function clearRun(id: string) {
  if (route.query.run === id) {
    const query = { ...route.query };
    delete query.run;
    await router.replace({ query });
  }
}
async function cancelRun() {
  const id = pendingRun.value;
  pendingRun.value = "";
  if (id) await clearRun(id);
}
async function confirmRun() {
  const id = pendingRun.value;
  if (!id || confirming.value) return;
  confirming.value = true;
  error.value = "";
  try {
    await Call.ByName(prefix + "RunShortcut", id);
    await refresh();
  } catch (e) {
    error.value = String(e);
  } finally {
    if (pendingRun.value === id) pendingRun.value = "";
    await clearRun(id);
    confirming.value = false;
  }
}
function shortcut(w: Workflow, e: KeyboardEvent) {
  if (e.key === "Tab") return;
  e.preventDefault();
  e.stopPropagation();
  if (e.key === "Escape") {
    (e.target as HTMLElement).blur();
    return;
  }
  const key = "flow:" + w.id;
  if ((e.key === "Backspace" || e.key === "Delete") && !e.metaKey && !e.ctrlKey && !e.altKey) {
    shortcuts.setShortcut(key, "");
    error.value = "";
    (e.target as HTMLElement).blur();
    return;
  }
  const acc = acceleratorFromEvent(e);
  if (acc === "") return;
  if (acc === null) {
    error.value = t("请使用带修饰键的组合", "Use a shortcut with a modifier");
    return;
  }
  const conflict = shortcuts.setShortcut(key, acc);
  if (conflict) {
    error.value = t("快捷键已被使用：", "Shortcut already in use: ") + conflict;
    return;
  }
  error.value = "";
  (e.target as HTMLElement).blur();
}
function retryShortcut() {
  const retry = shortcutState.value?.retry;
  if (!shortcutId.value || retry === undefined) return;
  const conflict = shortcuts.setShortcut(shortcutId.value, retry);
  error.value = conflict ? t("快捷键已被使用：", "Shortcut already in use: ") + conflict : "";
}
watch(
  () => [initialized.value, route.query.id, route.query.run],
  async () => {
    if (!initialized.value) return;
    const version = ++routeVersion;
    const runId = typeof route.query.run === "string" ? route.query.run : "";
    const id = runId || (typeof route.query.id === "string" ? route.query.id : "");
    if (!id) {
      pendingRun.value = "";
      return;
    }
    await refresh();
    if (version !== routeVersion) return;
    const w = workflows.value.find((x) => x.id === id);
    if (!w) {
      error.value = t("找不到该流程", "Workflow not found");
      if (runId) await clearRun(runId);
      return;
    }
    selected.value = id;
    editing.value = null;
    if (runId) {
      if (!w.enabled || w.trigger !== "shortcut") {
        error.value = t("仅已启用的快捷操作可以通过快捷键触发", "Only enabled quick actions can be triggered by shortcut");
        await clearRun(runId);
        return;
      }
      pendingRun.value = id;
    } else pendingRun.value = "";
  },
);
onMounted(async () => {
  if (!isInApp()) return;
  off = Events.On("automation:update", () => {
    void refresh();
  });
  await refresh();
  initialized.value = true;
});
onUnmounted(() => off?.());
</script>
<template>
  <div class="automation">
    <header>
      <div>
        <h1>{{ t("自动化", "Automation") }}</h1>
        <p>{{ t("把日常工作串成可重复执行的流程", "Turn routines into repeatable workflows") }}</p>
      </div>
      <button class="primary" @click="edit()">＋ {{ t("新建流程", "New workflow") }}</button>
    </header>
    <p v-if="!isInApp()" class="muted">
      {{ t("网页可预览流程，保存和执行需打开桌面端。", "Preview a workflow here. Save and run it in the desktop app.") }}
    </p>
    <div class="templates">
      <span>{{ t("快速开始", "Start from a template") }}</span><button @click="template('day')">
        {{ t("日简报", "Daily brief") }}</button
      ><button @click="template('week')">{{ t("周报", "Weekly report") }}</button
      ><button @click="template('image')">{{ t("批量图片", "Batch images") }}</button>
    </div>
    <p v-if="error" class="error" role="alert">{{ error }}</p>
    <section v-if="pendingRun" class="confirm" role="dialog" aria-modal="true" :aria-label="t('确认运行流程', 'Confirm workflow')">
      <h2>{{ t("确认运行流程", "Confirm workflow") }}</h2>
      <p>{{ workflows.find((w) => w.id === pendingRun)?.name }}</p>
      <p>{{ t("流程会依次执行已配置的动作，请确认后继续。", "The configured actions will run in order. Confirm to continue.") }}</p>
      <div class="buttons">
        <button :disabled="confirming" @click="cancelRun">{{ t("取消", "Cancel") }}</button><button
          class="primary"
          :disabled="confirming"
          @click="confirmRun"
        >
          {{ t("确认运行", "Confirm run") }}
        </button>
      </div>
    </section>
    <div class="layout">
      <aside>
        <button v-for="w in workflows" :key="w.id" class="workflow" :class="{ selected: selected === w.id }" @click="choose(w.id)">
          <span
            ><strong>{{ w.name }}</strong
            ><small>{{ w.trigger }} · {{ w.steps.length }} {{ t("个动作", "actions") }}</small></span
          ><i :class="{ enabled: w.enabled }"></i>
        </button>
        <p v-if="!workflows.length" class="empty">{{ t("还没有流程", "No workflows yet") }}</p>
      </aside>
      <main v-if="editing" class="editor">
        <div class="heading">
          <h2>{{ editing.id ? t("编辑流程", "Edit workflow") : t("新建流程", "New workflow") }}</h2>
          <button @click="editing = null">{{ t("取消", "Cancel") }}</button>
        </div>
        <label
          >{{ t("名称", "Name") }}<input v-model="editing.name" :placeholder="t('例如：每日工作摘要', 'e.g. Daily work brief')"
        /></label>
        <section>
          <h3>1. {{ t("触发方式", "Trigger") }}</h3>
          <div class="fields">
            <label
              >{{ t("类型", "Type")
              }}<select v-model="editing.trigger">
                <option value="manual">{{ t("手动", "Manual") }}</option>
                <option value="shortcut">{{ t("快捷操作", "Quick action") }}</option>
                <option value="daily">{{ t("每天定时", "Daily") }}</option>
                <option value="weekly">{{ t("每周指定日期", "Selected weekdays") }}</option>
                <option value="interval">{{ t("重复间隔", "Repeat interval") }}</option>
                <option value="file">{{ t("文件变化", "File change") }}</option>
              </select></label
            ><label v-if="editing.trigger === 'daily' || editing.trigger === 'weekly'"
              >{{ t("时间", "Time") }}<input v-model="editing.at" type="time" /></label
            ><label v-if="editing.trigger === 'interval'"
              >{{ t("间隔（分钟）", "Interval (minutes)")
              }}<input v-model.number="editing.intervalMinutes" type="number" min="1" /></label
            ><label v-if="editing.trigger === 'file'"
              >{{ t("文件或文件夹路径", "File or folder path") }}<input v-model="editing.watchPath" placeholder="/path/to/file"
            /></label>
          </div>
          <div v-if="editing.trigger === 'weekly'" class="weekdays">
            <label
              v-for="(name, n) in zh()
                ? ['日', '一', '二', '三', '四', '五', '六']
                : ['Sun', 'Mon', 'Tue', 'Wed', 'Thu', 'Fri', 'Sat']"
              :key="n"
              ><input v-model="editing.weekdays" type="checkbox" :value="n" />{{ name }}</label
            >
          </div>
        </section>
        <section>
          <div class="heading">
            <h3>2. {{ t("依次执行", "Actions in order") }}</h3>
            <button @click="editing.steps.push(action())">＋ {{ t("添加动作", "Add action") }}</button>
          </div>
          <div v-for="(s, i) in editing.steps" :key="i" class="step">
            <div class="heading">
              <strong>{{ i + 1 }}</strong>
              <div>
                <button :disabled="i === 0" @click="move(i, -1)">↑</button>
                <button :disabled="i === editing.steps.length - 1" @click="move(i, 1)">↓</button>
                <button :disabled="editing.steps.length === 1" @click="editing.steps.splice(i, 1)">
                  {{ t("移除", "Remove") }}
                </button>
              </div>
            </div>
            <label
              >{{ t("动作", "Action")
              }}<select v-model="s.type">
                <option value="brief">{{ t("生成工作摘要", "Create work brief") }}</option>
                <option value="ai">{{ t("AI 汇总", "AI summary") }}</option>
                <option value="notify">{{ t("系统提醒", "System notification") }}</option>
                <option value="note">{{ t("保存笔记", "Save note") }}</option>
                <option value="inbox">{{ t("保存到收件箱", "Save to inbox") }}</option>
                <option value="file">{{ t("处理本地文件", "Process local file") }}</option>
                <option value="saveFile">{{ t("保存到文件", "Save to file") }}</option>
              </select></label
            >
            <label v-if="s.type === 'brief'"
              >{{ t("范围", "Period")
              }}<select v-model="s.value">
                <option value="day">{{ t("日报", "Daily") }}</option>
                <option value="week">{{ t("周报", "Weekly") }}</option>
              </select></label
            >
            <template v-if="s.type === 'file'"
              ><label
                >{{ t("工具", "Tool")
                }}<select v-model="s.tool">
                  <option value="image.resize">{{ t("调整图片尺寸", "Resize image") }}</option>
                  <option value="image.convert">{{ t("转换图片", "Convert image") }}</option>
                  <option value="image.compress">{{ t("压缩图片", "Compress image") }}</option>
                  <option value="image.strip-exif">{{ t("清除图片元数据", "Strip image metadata") }}</option>
                  <option value="image.compress-target">{{ t("压缩到目标大小", "Compress to target") }}</option>
                  <option value="image.app-icon">{{ t("生成图标", "Create app icon") }}</option>
                  <option value="pdf.compress">{{ t("压缩 PDF", "Compress PDF") }}</option>
                  <option value="office.md-to-word">Markdown → Word</option>
                  <option value="data.convert">{{ t("转换表格", "Convert data") }}</option>
                  <option value="image.watermark-text">{{ t("图片文字水印", "Text watermark") }}</option>
                </select></label
              ><label
                >{{ t("输入文件路径", "Input file path")
                }}<input
                  v-model="s.input"
                  :placeholder="
                    t(
                      '文件或图片文件夹路径；$previous 为上一步，$watch 为监控路径',
                      'File or image folder; $previous for prior output, $watch for watched path',
                    )
                  " /></label
              ><label
                >{{ t("工具选项（JSON）", "Tool options (JSON)")
                }}<textarea :value="JSON.stringify(s.options ?? {}, null, 2)" @change="options(s, $event)"></textarea></label
            ></template>
            <template v-if="s.type === 'saveFile'"
              ><label
                >{{ t("保存路径（必须不存在）", "Output path (must not exist)")
                }}<input v-model="s.input" placeholder="/path/to/report.md" /></label
              ><label>{{ t("附加内容", "Additional text") }}<textarea v-model="s.value"></textarea></label
            ></template>
            <template v-if="['notify', 'note', 'inbox'].includes(s.type)"
              ><label>{{ t("标题", "Title") }}<input v-model="s.title" /></label
              ><label>{{ t("附加内容", "Additional text") }}<textarea v-model="s.value"></textarea></label
            ></template>
            <template v-if="s.type === 'ai'"
              ><label>{{ t("汇总要求", "Summary instructions") }}<textarea v-model="s.value"></textarea></label
              ><label class="check"
                ><input v-model="s.allowNetwork" type="checkbox" />{{
                  t("允许将前一步内容发送至已配置的 AI 服务", "Allow sending the previous output to the configured AI service")
                }}</label
              ></template
            >
          </div>
        </section>
        <div class="footer">
          <button class="primary" :disabled="busy || invalidOptions" @click="save">{{ t("保存流程", "Save workflow") }}</button>
        </div>
      </main>
      <main v-else-if="current">
        <div class="heading">
          <div>
            <h2>{{ current.name }}</h2>
            <p>{{ current.enabled ? t("已启用", "Enabled") : t("已停用", "Disabled") }} · {{ current.trigger }}</p>
          </div>
          <div class="buttons">
            <button @click="edit(current)">{{ t("编辑", "Edit") }}</button><button @click="toggle(current)">
              {{ current.enabled ? t("停用", "Disable") : t("启用", "Enable") }}</button
            ><button class="primary" @click="run(current.id)">{{ t("立即运行", "Run now") }}</button>
          </div>
        </div>
        <section v-if="current.trigger === 'shortcut'">
          <h3>{{ t("全局快捷键", "Global shortcut") }}</h3>
          <input
            readonly
            :disabled="shortcutBusy"
            :value="settings.shortcuts?.['flow:' + current.id] ?? ''"
            :placeholder="t('点击后按组合键；删除键清除', 'Click and press keys; Delete clears')"
            @keydown="shortcut(current, $event)"
          />
          <p v-if="shortcutNote" role="status">{{ shortcutNote }}</p>
          <button v-if="shortcutState?.retry !== undefined && !shortcutBusy" @click="retryShortcut">{{ t("重试", "Retry") }}</button>
        </section>
        <section>
          <h3>{{ t("执行流程", "Actions") }}</h3>
          <div class="chain">
            <span v-for="(s, i) in current.steps" :key="i">{{ i + 1 }} · {{ s.type }}</span>
          </div>
          <p v-if="current.enabled && current.nextRun && !current.nextRun.startsWith('0001')">
            {{ t("下次运行", "Next run") }}: {{ new Date(current.nextRun).toLocaleString() }}
          </p>
        </section>
        <section>
          <h3>{{ t("运行记录", "Run history") }}</h3>
          <p v-if="!history.length" class="empty">{{ t("暂无记录", "No runs yet") }}</p>
          <article v-for="r in history" :key="r.id" class="record">
            <div class="heading">
              <strong :class="r.status">{{ r.status }}</strong><span
                >{{ new Date(r.started).toLocaleString() }} · {{ r.durationMs }} ms</span
              ><span v-if="r.status === 'failed'">{{ t("重试会从头执行全部动作", "Retry runs all actions again") }}</span
              ><button v-if="r.status === 'failed'" @click="retry(r.id)">{{ t("重试", "Retry") }}</button>
            </div>
            <p v-if="r.error" class="error">{{ r.error }}</p>
            <pre v-if="r.output">{{ r.output }}</pre>
          </article>
        </section>
      </main>
      <main v-else class="empty welcome">{{ t("选择一个流程，或新建流程", "Select or create a workflow") }}</main>
    </div>
  </div>
</template>
<style scoped>
.confirm {
  position: sticky;
  top: 0;
  z-index: 10;
  background: var(--panel);
  border: 1px solid var(--accent);
  border-radius: 8px;
  padding: 14px;
  margin-top: 16px;
  display: grid;
  gap: 10px;
}
.templates {
  display: flex;
  align-items: center;
  gap: 8px;
  flex-wrap: wrap;
  margin-top: 16px;
  color: var(--muted);
}
.weekdays {
  display: flex;
  gap: 12px;
  flex-wrap: wrap;
}
.weekdays label {
  display: flex;
  align-items: center;
}
.weekdays input {
  width: auto;
}
.automation {
  padding: 0;
  width: 100%;
  max-width: 1360px;
  margin: 0 auto;
  min-width: 0;
}
header,
.heading {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
}
h1,
h2,
h3,
p {
  margin: 0;
}
h1 {
  font-size: 22px;
}
h2 {
  font-size: 18px;
}
h3 {
  font-size: 14px;
}
header p,
main > div p,
small,
.empty {
  color: var(--muted);
}
header p {
  margin-top: 4px;
}
.layout {
  display: grid;
  grid-template-columns: clamp(192px, 22vw, 285px) minmax(0, 1fr);
  gap: 16px;
  margin-top: 20px;
}
aside,
main {
  border: 1px solid var(--line);
  background: var(--panel);
  border-radius: 10px;
}
aside {
  padding: 6px;
  height: max-content;
  min-height: 100px;
}
main {
  padding: 20px;
  min-height: 350px;
}
.workflow {
  width: 100%;
  border: 0;
  text-align: left;
  background: transparent;
  display: flex;
  align-items: center;
  justify-content: space-between;
  padding: 10px;
  border-radius: 7px;
}
.workflow span {
  display: grid;
}
.workflow.selected {
  background: var(--accent-soft);
}
i {
  width: 8px;
  height: 8px;
  background: var(--muted);
  border-radius: 50%;
}
i.enabled {
  background: var(--ok);
}
button {
  background: var(--panel);
  border: 1px solid var(--line);
  border-radius: 6px;
  padding: 6px 10px;
}
button:disabled {
  opacity: 0.45;
}
.primary {
  background: var(--accent);
  border-color: var(--accent);
  color: var(--accent-text);
}
section {
  border-top: 1px solid var(--line);
  margin-top: 20px;
  padding-top: 18px;
}
section h3 {
  margin-bottom: 12px;
}
.fields {
  display: flex;
  flex-wrap: wrap;
  gap: 12px;
}
.fields label {
  flex: 1;
  min-width: 170px;
}
label {
  display: grid;
  gap: 5px;
  margin-top: 12px;
  color: var(--muted);
}
input,
select,
textarea {
  width: 100%;
  background: var(--bg);
  border: 1px solid var(--line);
  border-radius: 6px;
  padding: 7px;
  color: var(--text);
}
textarea {
  resize: vertical;
  min-height: 64px;
}
.step {
  background: var(--bg);
  border: 1px solid var(--line);
  border-radius: 8px;
  padding: 12px;
  margin-top: 10px;
}
.check {
  display: flex;
  align-items: center;
  color: var(--text);
}
.check input {
  width: auto;
}
.footer {
  margin-top: 20px;
}
.buttons {
  display: flex;
  gap: 6px;
}
.chain {
  display: flex;
  gap: 8px;
  flex-wrap: wrap;
}
.chain span {
  background: var(--soft);
  padding: 7px 10px;
  border-radius: 6px;
}
.record {
  border-top: 1px solid var(--line);
  padding: 12px 0;
}
.record .heading {
  justify-content: flex-start;
}
.record .heading span {
  color: var(--muted);
  font-size: 12px;
}
.record .heading button {
  margin-left: auto;
}
.done {
  color: var(--ok);
}
.failed,
.error {
  color: var(--danger);
}
.error {
  overflow-wrap: anywhere;
}
pre {
  white-space: pre-wrap;
  overflow-wrap: anywhere;
  max-height: 180px;
  overflow: auto;
  background: var(--bg);
  padding: 10px;
  border-radius: 6px;
}
.welcome {
  display: grid;
  place-items: center;
}
@media (max-width: 700px) {
  .layout {
    grid-template-columns: 1fr;
  }
  aside {
    min-height: 0;
  }
  .heading {
    flex-wrap: wrap;
  }
  .buttons {
    flex-wrap: wrap;
  }
}
</style>
