<script setup lang="ts">
import { computed, onMounted, onUnmounted, reactive, ref } from "vue";
import { Events } from "@wailsio/runtime";
import { isInApp } from "../../../stores/settings";
import CopyButton from "../../toolkit/CopyButton.vue";
import { networkAllowed } from "../../toolkit/network";
import { usePersisted } from "../../toolkit/persisted";
import { useToolI18n } from "../../toolkit/i18n";
import { baseName, expandPaths, formatBytes, pickFiles, pickFolder, reveal } from "../../toolkit/files";
import * as FileTools from "../../../../bindings/github.com/daemonx666/omnikit/internal/tools/filetools/service";
import messages from "./messages";

const { t, locale } = useToolI18n(messages);
const inApp = isInApp();
const TOOL = "file.lan-transfer";

interface SharedFile {
  path: string;
  name: string;
  size: number;
}
interface Incoming {
  id: string;
  name: string;
  total: number;
  done: number;
  state: "receiving" | "done" | "failed";
  path: string;
  error: string;
}
interface Status {
  running: boolean;
  port: number;
  urls: { ip: string; url: string; qr: string }[];
  receiveDir: string;
  idleMinutes: number;
  mdns: boolean;
}

const allowed = computed(() => networkAllowed(TOOL));
const maxMB = usePersisted("file.lan-transfer", "maxMB", 4096);
const mdns = usePersisted("file.lan-transfer", "mdns", false);
const receiveDir = ref("");
const shared = ref<SharedFile[]>([]);
const incoming = ref<Incoming[]>([]);
const downloads = ref(0);
const status = reactive<Status>({ running: false, port: 0, urls: [], receiveDir: "", idleMinutes: 30, mdns: false });
const ipIndex = ref(0);
const busy = ref(false);
const message = ref<{ text: string; error: boolean } | null>(null);

const fmt = (n: number) => formatBytes(n, locale.value);
const current = computed(() => status.urls[Math.min(ipIndex.value, status.urls.length - 1)]);

function adopt(s: Omit<Status, "urls"> & { urls: Status["urls"] | null }) {
  Object.assign(status, { running: s.running, port: s.port, urls: s.urls ?? [], receiveDir: s.receiveDir, idleMinutes: s.idleMinutes, mdns: s.mdns });
  if (ipIndex.value >= status.urls.length) ipIndex.value = 0;
}

async function addFiles() {
  const paths = await pickFiles({ multiple: true });
  if (!paths.length) return;
  const infos = await expandPaths(paths, [], { recursive: false, keepDirs: false });
  const have = new Set(shared.value.map((x) => x.path));
  for (const f of infos) if (!f.isDir && !have.has(f.path)) shared.value.push({ path: f.path, name: f.name, size: f.size });
  await syncShared();
}

async function removeShared(i: number) {
  shared.value.splice(i, 1);
  await syncShared();
}

async function syncShared() {
  if (!status.running) return;
  try {
    adopt(await FileTools.LanSetShared(shared.value.map((x) => x.path)));
  } catch (e) {
    message.value = { text: String((e as Error)?.message ?? e), error: true };
  }
}

async function chooseReceive() {
  const p = await pickFolder();
  if (p) receiveDir.value = p;
}

async function start() {
  if (busy.value) return;
  busy.value = true;
  message.value = null;
  try {
    adopt(
      await FileTools.LanStart({
        shared: shared.value.map((x) => x.path),
        receiveDir: receiveDir.value,
        maxUploadMB: Math.max(1, Math.round(maxMB.value || 4096)),
        mdns: mdns.value,
      }),
    );
    incoming.value = [];
    downloads.value = 0;
  } catch (e) {
    const msg = String((e as Error)?.message ?? e);
    message.value = msg.includes("network-disabled") ? { text: t("disabledBody"), error: true } : { text: msg, error: true };
  } finally {
    busy.value = false;
  }
}

async function stop() {
  await FileTools.LanStop();
  status.running = false;
}

interface LanEvent {
  type: string;
  id?: string;
  name?: string;
  path?: string;
  size?: number;
  total?: number;
  error?: string;
  reason?: string;
}

function onEvent(e: LanEvent) {
  const find = () => incoming.value.find((x) => x.id === e.id);
  switch (e.type) {
    case "upload-start":
      incoming.value.unshift({ id: e.id ?? "", name: e.name ?? "", total: e.total ?? 0, done: 0, state: "receiving", path: "", error: "" });
      break;
    case "upload-progress": {
      const x = find();
      if (x) x.done = e.size ?? x.done;
      break;
    }
    case "upload-done": {
      const x = find();
      if (x) Object.assign(x, { state: "done", done: e.size ?? x.done, total: e.size ?? x.total, path: e.path ?? "" });
      break;
    }
    case "upload-failed": {
      const x = find();
      if (x) Object.assign(x, { state: "failed", error: e.error ?? "" });
      break;
    }
    case "download":
      downloads.value++;
      break;
    case "stopped":
      status.running = false;
      message.value = { text: e.reason === "idle" ? t("stoppedIdle") : t("stopped"), error: false };
      break;
  }
}

const off = inApp ? Events.On("filetools:lan", (ev: { data: LanEvent }) => onEvent(ev.data)) : () => {};
onMounted(async () => {
  if (!inApp) return;
  try {
    const s = await FileTools.LanState();
    if (s.running) {
      adopt(s);
      shared.value = (s.shared ?? []).map((x) => ({ path: x.path, name: x.name, size: x.size }));
      receiveDir.value = s.receiveDir;
    }
  } catch {
    /* not running */
  }
});
onUnmounted(off); // the server keeps running when you leave the page; come back to stop it

const pct = (x: Incoming) => (x.total > 0 ? Math.min(100, (x.done / x.total) * 100) : x.state === "done" ? 100 : 0);
</script>

<template>
  <div class="tool-page lan">
    <div v-if="!inApp" class="pane notice"><p class="muted">{{ t("needApp") }}</p></div>
    <div v-else-if="!allowed && !status.running" class="pane notice">
      <h3>{{ t("disabledTitle") }}</h3>
      <p>{{ t("disabledBody") }}</p>
    </div>

    <template v-else>
      <div class="pane left">
        <template v-if="!status.running">
          <div class="body">
            <div class="field">
              <label>{{ t("receiveTo") }}</label>
              <div class="inline">
                <span class="path" :title="receiveDir">{{ receiveDir || t("defaultFolder") }}</span>
                <button class="btn" @click="chooseReceive">{{ t("choose") }}</button>
              </div>
            </div>
            <div class="field">
              <label for="lan-max">{{ t("maxUpload") }}</label>
              <input id="lan-max" v-model.number="maxMB" type="number" min="1" />
            </div>
            <label class="check"><input v-model="mdns" type="checkbox" /> {{ t("mdns") }}</label>
            <p v-if="message" class="hint" :class="{ danger: message.error }" style="margin-top: 10px">{{ message.text }}</p>
          </div>
          <div class="foot">
            <button class="btn primary" :disabled="busy" @click="start">{{ busy ? t("starting") : t("start") }}</button>
            <p class="hint">{{ t("hint") }}</p>
          </div>
        </template>
        <template v-else>
          <div class="body center">
            <p class="muted small">{{ t("scan") }}</p>
            <template v-if="current">
              <img v-if="current.qr" class="qr" :src="current.qr" alt="QR" width="200" height="200" />
              <div class="url">
                <code class="mono" :title="current.url">{{ current.url }}</code>
                <CopyButton :text="current.url" />
              </div>
              <div v-if="status.urls.length > 1" class="field ips">
                <label for="lan-ip">{{ t("address") }}</label>
                <select id="lan-ip" v-model.number="ipIndex">
                  <option v-for="(u, i) in status.urls" :key="u.ip" :value="i">{{ u.ip }}</option>
                </select>
              </div>
            </template>
            <p v-else class="danger small">{{ t("noNetwork") }}</p>
            <p class="hint">{{ t("idle", { n: status.idleMinutes }) }}</p>
          </div>
          <div class="foot">
            <button class="btn" @click="stop">{{ t("stop") }}</button>
            <p v-if="downloads" class="hint">{{ t("downloads", { n: downloads }) }}</p>
            <p class="hint">{{ t("hint") }}</p>
          </div>
        </template>
      </div>

      <div class="right">
        <div class="pane">
          <div class="pane-head">
            <span>{{ t("shared") }}</span><span class="spacer" />
            <button class="icon-btn" @click="addFiles">{{ t("addFiles") }}</button>
          </div>
          <div class="list">
            <p v-if="!shared.length" class="empty muted">{{ t("sharedEmpty") }}</p>
            <div v-for="(f, i) in shared" :key="f.path" class="item">
              <span class="nm" :title="f.path">{{ f.name }}</span>
              <span class="muted size">{{ fmt(f.size) }}</span>
              <button class="icon-btn" :title="t('remove')" @click="removeShared(i)">×</button>
            </div>
          </div>
        </div>
        <div class="pane">
          <div class="pane-head"><span>{{ t("received") }}</span></div>
          <div class="list">
            <p v-if="!incoming.length" class="empty muted">{{ t("receivedEmpty") }}</p>
            <div v-for="x in incoming" :key="x.id" class="item recv">
              <div class="line">
                <span class="nm" :title="x.path || x.name">{{ x.name }}</span>
                <span class="muted size">{{ x.state === "receiving" ? `${fmt(x.done)} / ${x.total ? fmt(x.total) : "?"}` : fmt(x.done) }}</span>
                <span v-if="x.state === 'done'" class="ok">{{ t("done") }}</span>
                <span v-else-if="x.state === 'failed'" class="danger" :title="x.error">{{ t("failed") }}</span>
                <span v-else class="muted">{{ t("receiving") }}</span>
                <button v-if="x.state === 'done'" class="icon-btn" :title="t('reveal')" @click="reveal(x.path)">↗</button>
              </div>
              <div v-if="x.state === 'receiving'" class="bar"><i :style="{ width: pct(x) + '%' }" /></div>
            </div>
          </div>
        </div>
      </div>
    </template>
  </div>
</template>

<style scoped>
.lan {
  display: grid;
  grid-template-columns: 320px minmax(0, 1fr);
  gap: 12px;
}
.notice {
  grid-column: 1 / -1;
  padding: 24px;
  align-self: start;
  max-width: 560px;
}
.notice h3 {
  margin: 0 0 8px;
  font-size: 15px;
}
.left,
.right {
  min-height: 0;
}
.right {
  display: grid;
  grid-template-rows: 1fr 1fr;
  gap: 12px;
  min-width: 0;
}
.right .pane {
  min-height: 0;
}
.body {
  flex: 1;
  padding: 14px;
  overflow: auto;
  min-height: 0;
}
.body.center {
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 8px;
  text-align: center;
}
.small {
  font-size: 12px;
  margin: 0;
}
.qr {
  border-radius: 8px;
  background: #fff; /* a QR code needs a light quiet zone in both themes */
  padding: 8px;
  width: 216px;
  height: 216px;
}
.url {
  display: flex;
  align-items: center;
  gap: 6px;
  max-width: 100%;
}
.url code {
  font-size: 12px;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  min-width: 0;
  user-select: text;
}
.ips {
  width: 100%;
  margin: 0;
}
.foot {
  padding: 10px 14px;
  border-top: 1px solid var(--line);
  display: flex;
  flex-direction: column;
  gap: 8px;
  align-items: flex-start;
}
.inline {
  display: flex;
  gap: 6px;
  align-items: center;
}
.path {
  flex: 1;
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  color: var(--muted);
}
.list {
  flex: 1;
  overflow: auto;
  min-height: 0;
}
.empty {
  padding: 16px;
  text-align: center;
  margin: 0;
}
.item {
  display: flex;
  align-items: center;
  gap: 10px;
  padding: 6px 10px 6px 14px;
  border-bottom: 1px solid var(--line);
}
.item.recv {
  flex-direction: column;
  align-items: stretch;
  gap: 4px;
}
.line {
  display: flex;
  align-items: center;
  gap: 10px;
}
.nm {
  flex: 1;
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  user-select: text;
}
.size {
  font-size: 12px;
  font-variant-numeric: tabular-nums;
  white-space: nowrap;
}
.bar {
  height: 5px;
  background: var(--soft);
  border-radius: 3px;
  overflow: hidden;
}
.bar i {
  display: block;
  height: 100%;
  background: var(--accent);
  transition: width 0.15s;
}
</style>
