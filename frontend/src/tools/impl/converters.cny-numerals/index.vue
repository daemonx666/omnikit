<script setup lang="ts">
import { computed, ref } from "vue";
import CopyButton from "../../toolkit/CopyButton.vue";
import { useToolI18n } from "../../toolkit/i18n";
import { usePersisted } from "../../toolkit/persisted";
import { takePendingInput } from "../../../stores/handoff";
import messages from "./messages";
import { parseCnyUpper, toChineseLower, toCnyUpper } from "./cny";

const ID = "converters.cny-numerals";
const { t } = useToolI18n(messages);

const amount = ref(takePendingInput(ID)?.trim() ?? "1234.56");
const yuan = usePersisted<"元" | "圆">(ID, "yuan", "元");
const reverse = ref("");

const result = computed(() => (amount.value.trim() ? toCnyUpper(amount.value, { yuanChar: yuan.value }) : null));
const lower = computed(() => (result.value?.ok ? toChineseLower(result.value.normalized) : null));
const reverseResult = computed(() => (reverse.value.trim() ? parseCnyUpper(reverse.value) : null));
const SAMPLES = ["0", "0.05", "10.01", "100.10", "1000000", "100000001", "-1234.5"];
</script>

<template>
  <div class="calc">
    <div class="pane">
      <div class="field">
        <label for="cn-a">{{ t("amount") }}</label>
        <input id="cn-a" v-model="amount" type="text" class="mono" :placeholder="t('amountPlaceholder')" spellcheck="false" />
      </div>
      <div class="field">
        <span class="label">{{ t("yuanChar") }}</span>
        <div class="seg">
          <button :class="{ on: yuan === '元' }" @click="yuan = '元'">元</button>
          <button :class="{ on: yuan === '圆' }" @click="yuan = '圆'">圆</button>
        </div>
      </div>
      <div class="field">
        <span class="label">{{ t("sample") }}</span>
        <div class="samples">
          <button v-for="s in SAMPLES" :key="s" class="btn" @click="amount = s">{{ s }}</button>
        </div>
      </div>
      <div class="field">
        <label for="cn-r">{{ t("reverseTitle") }}</label>
        <input id="cn-r" v-model="reverse" type="text" :placeholder="t('reversePlaceholder')" spellcheck="false" />
        <p v-if="!reverseResult" class="hint">{{ t("reverseEmpty") }}</p>
        <p v-else-if="!reverseResult.ok" class="danger">{{ t("reverseInvalid") }}</p>
        <div v-else class="rev">
          <span class="muted">{{ t("reverseResult") }}</span>
          <b class="mono selectable">{{ reverseResult.value }}</b>
          <CopyButton :text="reverseResult.value" />
        </div>
      </div>
    </div>

    <div class="pane">
      <p v-if="!result" class="muted">{{ t("empty") }}</p>
      <p v-else-if="!result.ok && result.error !== 'empty'" class="danger">
        {{ t(result.error === "tooLarge" ? "err_tooLarge" : "err_invalid") }}
      </p>
      <template v-else-if="result.ok">
        <div class="stats one">
          <div class="stat">
            <small>{{ t("upper") }}</small>
            <b class="upper selectable">{{ result.text }}</b>
            <CopyButton :text="result.text" primary />
          </div>
        </div>
        <p v-if="result.rounded" class="warn">{{ t("rounded", { value: result.normalized }) }}</p>
        <div class="stats two">
          <div class="stat">
            <small>{{ t("normalized") }}</small>
            <b class="mono">{{ result.normalized }}</b>
          </div>
          <div class="stat">
            <small>{{ t("lower") }}</small>
            <b class="selectable">{{ lower }}</b>
            <CopyButton v-if="lower" :text="lower" />
          </div>
        </div>
      </template>

      <div class="section-title">{{ t("rules") }}</div>
      <ul class="rules hint">
        <li>{{ t("rule1") }}</li>
        <li>{{ t("rule2") }}</li>
        <li>{{ t("rule3") }}</li>
        <li>{{ t("rule4") }}</li>
      </ul>
    </div>
  </div>
</template>

<style scoped>
.stats.one {
  grid-template-columns: 1fr;
}
.stats.two {
  grid-template-columns: repeat(auto-fit, minmax(240px, 1fr));
  margin-top: 8px;
}
.upper {
  font-size: 22px;
  letter-spacing: 1px;
  line-height: 1.5;
  margin-bottom: 6px;
}
.samples {
  display: flex;
  flex-wrap: wrap;
  gap: 4px;
}
.rev {
  display: flex;
  align-items: center;
  gap: 8px;
  flex-wrap: wrap;
}
.warn {
  color: var(--danger);
  margin: 8px 0 0;
}
.rules {
  margin: 0;
  padding-left: 18px;
}
</style>
