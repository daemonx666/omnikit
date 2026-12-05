<script setup lang="ts">
import { onMounted, onUnmounted, ref } from "vue";
import { useToolI18n } from "../../toolkit/i18n";
import { usePersisted } from "../../toolkit/persisted";
import { listDevices, type DeviceOption } from "./devices";
import { panFor, type Channel } from "./logic";
import messages from "./messages";

const { t } = useToolI18n(messages);
const prefs = usePersisted("utilities.device-test", "speaker", { sinkId: "", freq: 440, volume: 0.3 });

const devices = ref<DeviceOption[]>([]);
const playing = ref<Channel | "">("");
const error = ref("");
const sinkOk = typeof HTMLMediaElement !== "undefined" && "setSinkId" in HTMLMediaElement.prototype;

let ctx: AudioContext | null = null;
let osc: OscillatorNode | null = null;
let timer = 0;
let el: HTMLAudioElement | null = null;

async function refresh() {
  if (!navigator.mediaDevices?.enumerateDevices) return;
  devices.value = await listDevices("audiooutput", (n) => t("speakerN", { n }));
  if (prefs.value.sinkId && !devices.value.some((d) => d.id === prefs.value.sinkId)) prefs.value.sinkId = "";
}

function stop() {
  clearTimeout(timer);
  try {
    osc?.stop();
  } catch {
    /* already stopped */
  }
  osc?.disconnect();
  osc = null;
  playing.value = "";
}

async function play(ch: Channel) {
  stop();
  error.value = "";
  const AC = window.AudioContext ?? (window as unknown as { webkitAudioContext: typeof AudioContext }).webkitAudioContext;
  if (!AC) {
    error.value = t("errUnsupported");
    return;
  }
  ctx ??= new AC();
  if (ctx.state === "suspended") await ctx.resume();
  const o = ctx.createOscillator();
  o.type = "sine";
  o.frequency.value = prefs.value.freq;
  const g = ctx.createGain();
  const now = ctx.currentTime;
  const vol = Math.min(1, Math.max(0, prefs.value.volume));
  g.gain.setValueAtTime(0, now);
  g.gain.linearRampToValueAtTime(vol, now + 0.05); // short fades avoid clicks
  g.gain.setValueAtTime(vol, now + 1.4);
  g.gain.linearRampToValueAtTime(0, now + 1.5);
  const pan = ctx.createStereoPanner();
  pan.pan.value = panFor(ch);
  o.connect(g).connect(pan);
  if (sinkOk && prefs.value.sinkId) {
    // Route through an <audio> element so the chosen output device applies.
    const dest = ctx.createMediaStreamDestination();
    pan.connect(dest);
    el ??= new Audio();
    try {
      await (el as HTMLAudioElement & { setSinkId(id: string): Promise<void> }).setSinkId(prefs.value.sinkId);
    } catch (e) {
      error.value = t("sinkFailed", { msg: String((e as Error)?.message ?? e) });
      prefs.value.sinkId = "";
      return;
    }
    el.srcObject = dest.stream;
    await el.play().catch(() => undefined);
  } else {
    pan.connect(ctx.destination);
  }
  osc = o;
  playing.value = ch;
  o.start(now);
  o.stop(now + 1.5);
  timer = window.setTimeout(stop, 1600);
}

onMounted(refresh);
onUnmounted(() => {
  stop();
  if (el) {
    el.pause();
    el.srcObject = null;
    el = null;
  }
  void ctx?.close();
  ctx = null;
});
</script>

<template>
  <div class="spk">
    <div class="ctl">
      <div class="field grow">
        <label for="spk-dev">{{ t("speaker") }}</label>
        <select id="spk-dev" v-model="prefs.sinkId" :disabled="!sinkOk">
          <option value="">{{ t("defaultDevice") }}</option>
          <option v-for="d in devices" :key="d.id" :value="d.id">{{ d.label }}</option>
        </select>
      </div>
      <div class="field">
        <label for="spk-freq">{{ t("frequency") }}</label>
        <select id="spk-freq" v-model.number="prefs.freq">
          <option :value="250">250 Hz</option>
          <option :value="440">440 Hz</option>
          <option :value="1000">1000 Hz</option>
          <option :value="4000">4000 Hz</option>
        </select>
      </div>
      <div class="field">
        <label for="spk-vol">{{ t("volume") }}</label>
        <input id="spk-vol" v-model.number="prefs.volume" type="range" min="0" max="1" step="0.05" />
      </div>
    </div>
    <p v-if="!sinkOk" class="hint">{{ t("sinkUnsupported") }}</p>
    <div class="pane btns">
      <button class="btn big" :class="{ primary: playing === 'left' }" @click="play('left')">◀ {{ t("left") }}</button>
      <button class="btn big" :class="{ primary: playing === 'both' }" @click="play('both')">◀▶ {{ t("both") }}</button>
      <button class="btn big" :class="{ primary: playing === 'right' }" @click="play('right')">{{ t("right") }} ▶</button>
    </div>
    <p class="hint">{{ playing ? t("playing") : t("speakerHint") }}</p>
    <p v-if="error" class="hint danger">{{ error }}</p>
  </div>
</template>

<style scoped>
.spk {
  display: flex;
  flex-direction: column;
  gap: 12px;
}
.ctl {
  display: flex;
  align-items: flex-end;
  gap: 14px;
  flex-wrap: wrap;
}
.grow {
  flex: 1 1 240px;
  min-width: 0;
  margin: 0;
}
.field {
  margin: 0;
}
.btns {
  flex-direction: row;
  gap: 12px;
  padding: 24px;
  justify-content: center;
}
.big {
  min-width: 150px;
  padding: 12px 20px;
  font-size: 15px;
}
</style>
