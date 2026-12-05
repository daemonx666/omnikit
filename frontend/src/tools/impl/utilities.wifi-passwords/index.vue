<script setup lang="ts">
import { computed, onMounted, onUnmounted, reactive, ref } from "vue";
import { useToolI18n } from "../../toolkit/i18n";
import { copyText, readText } from "../../toolkit/clipboard";
import { isInApp } from "../../../stores/settings";
import * as Wifi from "../../../../bindings/github.com/daemonx666/omnikit/internal/tools/wifitools/service";
import { filterNetworks, wifiErrorKind, wifiQrPayload, type WifiNetwork } from "./logic";
import messages from "./messages";

const { t } = useToolI18n(messages);

interface Shown {
  pw: string;
  visible: boolean;
  qr: string;
  copied: boolean;
}

const networks = ref<WifiNetwork[]>([]);
const iface = ref("");
const query = ref("");
const loading = ref(false);
const listError = ref("");
const busy = ref("");
const revealed = reactive<Record<string, Shown>>({});
const rowError = reactive<Record<string, string>>({});
const isWin = /Win/i.test(navigator.userAgent);
let clipTimer = 0;
let clipValue = "";

const shown = computed(() => filterNetworks(networks.value, query.value));

function errText(e: unknown): string {
  const map = { cancelled: "errCancelled", denied: "errDenied", notFound: "errNotFound", unsupported: "errUnsupported", noAdapter: "errNoAdapter" } as const;
  const k = wifiErrorKind(e);
  return k === "other" ? t("errOther", { msg: String((e as Error)?.message ?? e) }) : t(map[k]);
}

async function load() {
  loading.value = true;
  listError.value = "";
  try {
    if (!isInApp()) throw new Error("WIFI_UNSUPPORTED");
    const res = await Wifi.WifiList();
    networks.value = (res?.networks ?? []).map((n) => ({ ssid: n.ssid, security: n.security, current: n.current }));
    iface.value = res?.interface ?? "";
  } catch (e) {
    networks.value = [];
    listError.value = errText(e);
  } finally {
    loading.value = false;
  }
}

function wipe(ssid?: string) {
  for (const k of ssid ? [ssid] : Object.keys(revealed)) {
    if (revealed[k]) revealed[k].pw = "";
    delete revealed[k];
  }
}

async function show(n: WifiNetwork) {
  if (busy.value) return;
  busy.value = n.ssid;
  delete rowError[n.ssid];
  try {
    const pw = await Wifi.WifiReveal(n.ssid);
    revealed[n.ssid] = { pw, visible: false, qr: "", copied: false };
  } catch (e) {
    rowError[n.ssid] = errText(e);
  } finally {
    busy.value = "";
  }
}

async function copyPw(n: WifiNetwork) {
  const r = revealed[n.ssid];
  if (!r?.pw) return;
  await copyText(r.pw);
  r.copied = true;
  clipValue = r.pw;
  clearTimeout(clipTimer);
  clipTimer = window.setTimeout(clearClipboard, 30_000);
}

/** Empty the clipboard after a while, but only if it still holds the password we copied. */
async function clearClipboard() {
  const v = clipValue;
  clipValue = "";
  clipTimer = 0;
  if (!v) return;
  try {
    if ((await readText()) === v) await copyText("");
  } catch {
    /* clipboard not readable: leave it */
  }
  for (const r of Object.values(revealed)) r.copied = false;
}

async function toggleQr(n: WifiNetwork) {
  const r = revealed[n.ssid];
  if (!r) return;
  if (r.qr) {
    r.qr = "";
    return;
  }
  try {
    r.qr = await Wifi.WifiQR(wifiQrPayload(n.ssid, r.pw, n.security));
  } catch (e) {
    rowError[n.ssid] = t("qrFailed", { msg: String((e as Error)?.message ?? e) });
  }
}

function hideRow(n: WifiNetwork) {
  wipe(n.ssid);
}

onMounted(load);
onUnmounted(() => {
  wipe();
  if (clipTimer) {
    clearTimeout(clipTimer);
    void clearClipboard(); // do not leave a copied password behind
  }
});
</script>

<template>
  <div class="tool-page wifi">
    <div class="pane head">
      <div class="bar">
        <input v-model="query" class="grow" type="search" :placeholder="t('search')" :aria-label="t('search')" />
        <button class="btn" :disabled="loading" @click="load">{{ t("refresh") }}</button>
      </div>
      <p class="hint">{{ isWin ? t("privacyWin") : t("privacyMac") }}</p>
    </div>

    <div class="pane list">
      <div class="pane-head">
        <span class="muted">
          {{ loading ? t("loading") : query.trim() ? t("countFiltered", { shown: shown.length, n: networks.length }) : t("count", { n: networks.length }) }}
          <template v-if="iface"> · {{ iface }}</template>
        </span>
        <span class="spacer" />
        <span class="muted small">{{ t("clearedHint") }}</span>
      </div>
      <div class="rows">
        <p v-if="listError" class="hint danger pad">{{ listError }}</p>
        <p v-else-if="!loading && !networks.length" class="muted empty">{{ t("empty") }}</p>
        <p v-else-if="!shown.length && !loading" class="muted empty">{{ t("noMatch") }}</p>
        <div v-for="n in shown" :key="n.ssid" class="net">
          <div class="top">
            <b class="name" :title="n.ssid">{{ n.ssid }}</b>
            <span v-if="n.current" class="badge ok">{{ t("current") }}</span>
            <span v-if="n.security" class="muted small">{{ n.security }}</span>
            <span class="spacer" />
            <button v-if="!revealed[n.ssid]" class="btn" :disabled="!!busy" @click="show(n)">{{ busy === n.ssid ? t("asking") : t("show") }}</button>
            <button v-else class="btn" @click="hideRow(n)">{{ t("hide") }}</button>
          </div>
          <div v-if="revealed[n.ssid]" class="rev">
            <template v-if="revealed[n.ssid].pw">
              <div class="pwline">
                <code class="pw mono" :class="{ masked: !revealed[n.ssid].visible }">{{ revealed[n.ssid].visible ? revealed[n.ssid].pw : "•".repeat(Math.min(revealed[n.ssid].pw.length, 24)) }}</code>
                <button class="btn" @click="revealed[n.ssid].visible = !revealed[n.ssid].visible">{{ revealed[n.ssid].visible ? t("mask") : t("reveal") }}</button>
                <button class="btn" @click="copyPw(n)">{{ revealed[n.ssid].copied ? t("copied") : t("copy") }}</button>
                <button class="btn" @click="toggleQr(n)">{{ revealed[n.ssid].qr ? t("qrHide") : t("qr") }}</button>
              </div>
              <div v-if="revealed[n.ssid].qr" class="qrbox">
                <img :src="revealed[n.ssid].qr" width="168" height="168" alt="QR" />
                <span class="muted small">{{ t("qrScan", { ssid: n.ssid }) }}</span>
              </div>
            </template>
            <p v-else class="muted">{{ t("noPassword") }}</p>
          </div>
          <p v-if="rowError[n.ssid]" class="hint danger">{{ rowError[n.ssid] }}</p>
        </div>
      </div>
    </div>
  </div>
</template>

<style scoped>
.head {
  flex: none;
  padding: 12px 14px;
  gap: 8px;
}
.bar {
  display: flex;
  gap: 8px;
}
.grow {
  flex: 1;
  min-width: 0;
}
.list {
  flex: 1;
  min-height: 0;
}
.rows {
  flex: 1;
  overflow: auto;
  min-height: 0;
  padding: 0 12px;
}
.pad {
  padding: 12px 0;
}
.small {
  font-size: 12px;
}
.empty {
  padding: 24px 0;
  text-align: center;
}
.net {
  padding: 9px 0;
  border-bottom: 1px solid var(--line);
  display: flex;
  flex-direction: column;
  gap: 8px;
}
.top {
  display: flex;
  align-items: center;
  gap: 10px;
  min-width: 0;
}
.name {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  max-width: 420px;
}
.badge {
  font-size: 11px;
  padding: 1px 7px;
  border-radius: 9px;
  background: var(--accent-soft);
}
.rev {
  display: flex;
  flex-direction: column;
  gap: 8px;
  padding: 8px 10px;
  background: var(--soft);
  border-radius: 6px;
}
.pwline {
  display: flex;
  align-items: center;
  gap: 8px;
  flex-wrap: wrap;
}
.pw {
  flex: 1 1 200px;
  min-width: 0;
  font-size: 15px;
  word-break: break-all;
  user-select: text;
}
.pw.masked {
  letter-spacing: 1px;
}
.qrbox {
  display: flex;
  align-items: center;
  gap: 12px;
}
.qrbox img {
  background: #fff; /* a QR code needs a light quiet zone in both themes */
  padding: 6px;
  border-radius: 4px;
}
</style>
