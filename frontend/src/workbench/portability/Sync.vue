<script setup lang="ts">
import { onUnmounted, ref, watch } from "vue";
import { previewSnapshots } from "./preview";
import { isInApp } from "../../stores/settings";
import { saveFile } from "../../tools/toolkit/file";
import { Call } from "@wailsio/runtime";
import { locale } from "../../i18n/i18n";
import { records, mergeEntries, type Entry } from "../store";
type Core = {
  encrypt: (entries: Entry[], pass: string) => Promise<string>;
  decrypt: (raw: string, pass: string) => Promise<Entry[]>;
  compare: (local: Entry[], incoming: Entry[]) => { accepted: Entry[]; conflicts: string[] };
  exportable: (entries: Entry[]) => Entry[];
};
const corePath = "/companion/core.js";
const core = import(/* @vite-ignore */ corePath) as Promise<Core>;
const method = (name: string, ...args: unknown[]) =>
  Call.ByName(`github.com/daemonx666/omnikit/internal/portability.Service.${name}`, ...args);
const pass = ref("");
const directory = ref("");
const message = ref("");
const preview = ref("");
const pending = ref<Entry[]>([]);
const busy = ref(false);
const auto = ref(false);
const minutes = ref(30);
let timer: ReturnType<typeof setInterval> | undefined;
const baseline = new Map<string, string>();
const zh = () => locale.value === "zh-CN";
let closed = false;
function resetPreview() {
  pending.value = [];
  preview.value = "";
  message.value = "";
}
watch(
  [pass, directory],
  () => {
    resetPreview();
    baseline.clear();
    auto.value = false;
  },
  { flush: "sync" },
);
function failure(e: unknown) {
  if (closed) return;
  const text = String(e);
  if (e instanceof Error && (e.name === "OperationError" || !e.message)) {
    message.value = zh() ? "密码不正确或快照已损坏，请核对后重试。" : "Wrong password or damaged snapshot.";
  } else if (text.includes("WORKSPACE_SNAPSHOT_LIMIT")) {
    message.value = zh()
      ? "待合并内容超过 10 MiB 或 10,000 条。请分别选择单个快照。"
      : "Preview exceeds 10 MiB or 10,000 entries. Choose individual snapshots.";
  } else if (
    text.includes("snapshot incomplete") ||
    text.includes("invalid snapshot") ||
    text.includes("invalid encrypted snapshot")
  ) {
    message.value = zh()
      ? "目录中有不完整或已损坏的快照，本次未合并。请等待同步完成后重试。"
      : "A snapshot is incomplete or damaged. Wait for synchronization and retry.";
  } else {
    message.value = text;
  }
}
async function run(action: () => Promise<void>) {
  if (closed || busy.value) return;
  if (Array.from(pass.value).length < 8) {
    message.value = zh() ? "请输入至少 8 位的备份密码。" : "Enter a backup password of at least 8 characters.";
    return;
  }
  busy.value = true;
  message.value = "";
  try {
    await action();
  } catch (e) {
    failure(e);
  } finally {
    busy.value = false;
  }
}
function exportFile() {
  return run(async () => {
    const c = await core;
    const path = isInApp()
      ? await method("ExportSnapshot", c.exportable(records.value), pass.value)
      : await saveFile("omnikit-encrypted.json", await c.encrypt(records.value, pass.value));
    if (path) message.value = zh() ? `加密快照已保存：${path}` : `Encrypted snapshot saved: ${path}`;
  });
}
async function prepare(batches: AsyncIterable<Entry[]> | Iterable<Entry[]>) {
  const c = await core;
  const result = await previewSnapshots(records.value, batches, c.compare);
  if (closed) return;
  const ids = result.conflicts;
  const summary = ids.slice(0, 12).join(zh() ? "、" : ", ") + (ids.length > 12 ? "…" : "");
  pending.value = result.accepted;
  preview.value = zh()
    ? `可合并 ${pending.value.length} 条，同时间不同内容冲突 ${ids.length} 条${summary ? "，" + summary : ""}`
    : `${pending.value.length} records ready, ${ids.length} equal-time conflicts${summary ? " (" + summary + ")" : ""}`;
}
function readFile(event: Event) {
  const field = event.target as HTMLInputElement;
  const file = field.files?.[0];
  field.value = "";
  if (!file || busy.value) return;
  resetPreview();
  return run(async () => {
    if (file.size > 20 * 1024 * 1024) throw Error(zh() ? "文件超过 20 MiB" : "File exceeds 20 MiB");
    const c = await core;
    await prepare([await c.decrypt(await file.text(), pass.value)]);
  });
}
function apply() {
  return run(async () => {
    const checked = (await core).compare(records.value, pending.value);
    if (checked.accepted.length !== pending.value.length) {
      resetPreview();
      message.value = zh() ? "预览后本地记录有变化，请重新预览。" : "Local records changed. Preview again before merging.";
      return;
    }
    await mergeEntries(checked.accepted);
    resetPreview();
    message.value = zh() ? "合并完成，冲突记录保留原样" : "Merged. Conflicting records remain unchanged.";
  });
}
async function select() {
  if (busy.value) return;
  busy.value = true;
  try {
    const path = await method("SelectFolder");
    if (path) {
      directory.value = String(path);
      baseline.clear();
      resetPreview();
    }
  } catch (e) {
    failure(e);
  } finally {
    busy.value = false;
  }
}
async function* readFolder(names: string[]) {
  const c = await core;
  for (let i = 0; i < names.length; i++) {
    if (closed) return;
    message.value = zh() ? `正在检查快照 ${i + 1} / ${names.length}` : `Checking snapshot ${i + 1} of ${names.length}`;
    const raw = await method("ReadSnapshot", names[i]);
    if (closed) return;
    yield await c.decrypt(raw, pass.value);
  }
}
function pull() {
  if (!directory.value) return;
  return run(async () => {
    resetPreview();
    const names = (await method("ListSnapshots")) as string[];
    await prepare(readFolder(names));
    if (closed) return;
    message.value = zh() ? `已检查 ${names.length} 个快照` : `Checked ${names.length} snapshots`;
  });
}
function push() {
  return run(async () => {
    const all = (await core).exportable(records.value);
    const changed = all.filter((e) => baseline.get(e.id) !== JSON.stringify(e));
    if (!changed.length) {
      message.value = zh() ? "没有需要写入的变更" : "No changes to write";
      return;
    }
    const name = await method("WriteSnapshot", changed, pass.value);
    for (const e of changed) baseline.set(e.id, JSON.stringify(e));
    message.value = zh() ? `已写入 ${changed.length} 条变更：${name}` : `Wrote ${changed.length} changed records: ${name}`;
  });
}
watch([auto, minutes], () => {
  if (timer) clearInterval(timer);
  if (auto.value) {
    minutes.value = Math.min(1440, Math.max(5, Number(minutes.value) || 30));
    timer = setInterval(() => {
      if (!preview.value || !pending.value.length) void pull();
    }, minutes.value * 60000);
  }
});
onUnmounted(() => {
  closed = true;
  if (timer) clearInterval(timer);
  pass.value = "";
});
</script>
<template>
  <section class="sync">
    <div class="panel">
      <h2>{{ zh() ? "加密备份与恢复" : "Encrypted backup and restore" }}</h2>
      <p>
        {{
          zh()
            ? "密码至少 8 位，仅保留在当前页面，遗失后无法恢复。明文记录上限 10 MiB，加密文件上限 20 MiB。备份不含本机配置、工作恢复记录、插件和附件原件。"
            : "Password stays in memory and must contain at least 8 characters. It cannot be recovered. Records are limited to 10 MiB and encrypted files to 20 MiB. Backups exclude device preferences, recent work sessions, plugins and original attachments."
        }}
      </p>
      <input
        v-model="pass"
        :disabled="busy"
        type="password"
        autocomplete="off"
        :placeholder="zh() ? '备份密码' : 'Backup password'"
      />
      <div class="actions">
        <button :disabled="busy" @click="exportFile">{{ zh() ? "导出加密快照" : "Export encrypted snapshot" }}</button><label
          class="button"
          >{{ zh() ? "选择快照预览" : "Choose snapshot to preview"
          }}<input type="file" :disabled="busy" accept=".json,application/json" hidden @change="readFile"
        /></label>
      </div>
    </div>
    <div v-if="isInApp()" class="panel">
      <h2>{{ zh() ? "共享同步目录" : "Shared sync folder" }}</h2>
      <p>
        {{
          zh()
            ? "首次写入完整快照，之后仅写入本次会话内的变更。更换密码请使用新目录。自动检查仅在此页面打开时运行，合并前会请你确认。"
            : "The first snapshot is complete. Later writes in this session contain only changes. Use a new folder when changing passwords. Automatic checks only run on this page. Confirm before merging."
        }}
      </p>
      <div class="actions">
        <button :disabled="busy" @click="select">{{ zh() ? "选择目录" : "Choose folder" }}</button><button
          :disabled="!directory || busy"
          @click="pull"
        >
          {{ zh() ? "检查并预览" : "Check and preview" }}</button
        ><button :disabled="!directory || busy" @click="push">{{ zh() ? "写入加密快照" : "Write encrypted snapshot" }}</button>
      </div>
      <p v-if="directory">{{ directory }}</p>
      <label><input v-model="auto" type="checkbox" :disabled="!directory" /> {{ zh() ? "自动检查" : "Automatic checks" }}</label>
      <input v-model.number="minutes" type="number" min="5" max="1440" class="minutes" :disabled="!auto" />
      {{ zh() ? "分钟" : "minutes" }}
    </div>
    <div v-if="preview" class="panel">
      <h2>{{ zh() ? "恢复预览" : "Restore preview" }}</h2>
      <p>{{ preview }}</p>
      <button :disabled="busy || !pending.length" @click="apply">
        {{ zh() ? "确认合并无冲突记录" : "Merge records without conflicts" }}
      </button>
    </div>
    <p v-if="message" class="message" role="status">{{ message }}</p>
  </section>
</template>
<style scoped>
.sync {
  min-width: 0;
  width: 100%;
  max-width: 1120px;
}
.panel {
  padding: 20px;
  border: 1px solid var(--line);
  background: var(--panel);
  border-radius: 10px;
  margin-bottom: 12px;
}
h2 {
  font-size: 16px;
  margin: 0 0 9px;
}
p {
  color: var(--muted);
  font-size: 13px;
  line-height: 1.5;
  overflow-wrap: anywhere;
}
.actions {
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
  margin: 14px 0;
}
.sync button,
.sync .button {
  font-size: 13px;
  border: 1px solid var(--wb-edge);
  border-radius: 8px;
  padding: 7px 13px;
  background: var(--panel);
}
.sync button:not(:disabled):hover,
.sync .button:hover {
  color: var(--accent);
  border-color: var(--accent);
}
.sync button:disabled {
  cursor: default;
  opacity: 0.48;
}
.sync .actions button:first-child:not(:disabled) {
  background: #3368e7;
  color: #fff;
  border-color: #3368e7;
}
.sync .panel > label {
  font-size: 13px;
  color: var(--muted);
  margin-right: 8px;
}
.sync p {
  max-width: 78ch;
  margin-bottom: 12px;
}
input[type="password"] {
  width: min(100%, 360px);
  padding: 8px;
}
.minutes {
  width: 65px;
}
.button {
  display: inline-flex;
  align-items: center;
  cursor: pointer;
}
.message {
  white-space: pre-wrap;
  color: var(--accent);
}
</style>
