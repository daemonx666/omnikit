<script setup lang="ts">
import { computed, ref } from "vue";
import FileBatch, { type BatchItem } from "../../toolkit/FileBatch.vue";
import { useToolI18n } from "../../toolkit/i18n";
import { copyText } from "../../toolkit/clipboard";
import { pickSavePath, reveal } from "../../toolkit/files";
import { isInApp } from "../../../stores/settings";
import * as OfficeService from "../../../../bindings/github.com/daemonx666/omnikit/internal/tools/officetools/service";
import messages from "./messages";
import { COLUMNS, duplicateIndexes, formatCents, sumCents, toTsv, type Invoice } from "./invoice";

const { t, locale } = useToolI18n(messages);
const items = ref<BatchItem[]>([]);
const note = ref("");
const noteErr = ref(false);

const invoices = computed<{ item: BatchItem; inv: Invoice }[]>(() =>
  items.value.filter((x) => x.status === "done" && x.result?.data).map((x) => ({ item: x, inv: x.result!.data as Invoice })),
);
const list = computed(() => invoices.value.map((x) => x.inv));
const dups = computed(() => duplicateIndexes(list.value));
const headers = computed(() => COLUMNS.map((c) => t(c)));
const money = (c: number) => formatCents(c, locale.value);

function warnText(w: string): string {
  return w === "qrAmount" ? t("qrAmount") : w === "qrMismatch" ? t("qrMismatch") : w;
}
function invOf(x: BatchItem): Invoice | undefined {
  return x.status === "done" ? (x.result?.data as Invoice | undefined) : undefined;
}

async function exportXlsx() {
  note.value = "";
  noteErr.value = false;
  if (!isInApp()) return;
  const path = await pickSavePath("invoices.xlsx");
  if (!path) return;
  try {
    await OfficeService.InvoiceExport(path, headers.value, t("totals", { n: list.value.length }), list.value as never);
    note.value = t("saved", { path });
    reveal(path);
  } catch (e) {
    noteErr.value = true;
    note.value = t("exportFail", { err: String((e as Error)?.message ?? e) });
  }
}
async function copyTable() {
  await copyText(toTsv(list.value, headers.value, t("totals", { n: list.value.length })));
  noteErr.value = false;
  note.value = t("copied");
}
</script>

<template>
  <FileBatch
    tool-id="office.invoice-reader"
    :exts="['pdf', 'ofd', 'xml', 'png', 'jpg', 'jpeg', 'bmp', 'webp', 'tif', 'tiff']"
    :start-label="t('start')"
    :drop-hint="t('dropHint')"
    no-output
    @files="items = $event"
    @finished="items = [...$event]"
  >
    <template #row="{ item }">
      <div v-if="invOf(item)?.warnings?.length" class="fb-detail small danger">
        <div v-for="w in invOf(item)!.warnings" :key="w">{{ warnText(w) }}</div>
      </div>
    </template>
    <template #list-extra>
      <div class="res">
        <div class="res-head">
          <b>{{ t("results") }}</b>
          <span v-if="dups.size" class="danger">⚠ {{ t("dupWarn", { n: dups.size }) }}</span>
        </div>
        <div v-if="!invoices.length" class="muted pad">{{ t("noResults") }}</div>
        <div v-else class="res-scroll">
          <table class="data">
            <thead>
              <tr>
                <th>{{ t("file") }}</th>
                <th>{{ t("number") }}</th>
                <th>{{ t("date") }}</th>
                <th>{{ t("buyerName") }}</th>
                <th>{{ t("sellerName") }}</th>
                <th class="num">{{ t("amount") }}</th>
                <th class="num">{{ t("tax") }}</th>
                <th class="num">{{ t("total") }}</th>
              </tr>
            </thead>
            <tbody>
              <tr v-for="(x, i) in invoices" :key="x.item.path" :class="{ dup: dups.has(i) }">
                <td class="clip" :title="x.inv.file + '\n' + x.inv.type + '\n' + t('code') + ': ' + x.inv.code + '\n' + t('checkCode') + ': ' + x.inv.checkCode">{{ x.inv.file }}</td>
                <td class="mono clip" :title="x.inv.number">
                  {{ x.inv.number }} <span v-if="dups.has(i)" class="badge">{{ t("dup") }}</span>
                </td>
                <td class="nowrap">{{ x.inv.date }}</td>
                <td class="clip" :title="x.inv.buyerName + '\n' + x.inv.buyerTaxId">{{ x.inv.buyerName }}</td>
                <td class="clip" :title="x.inv.sellerName + '\n' + x.inv.sellerTaxId">{{ x.inv.sellerName }}</td>
                <td class="num">{{ x.inv.amount }}</td>
                <td class="num">{{ x.inv.tax }}</td>
                <td class="num">{{ x.inv.total }}</td>
              </tr>
            </tbody>
            <tfoot>
              <tr>
                <td colspan="5">{{ t("totals", { n: invoices.length }) }}</td>
                <td class="num">{{ money(sumCents(list, "amount")) }}</td>
                <td class="num">{{ money(sumCents(list, "tax")) }}</td>
                <td class="num">{{ money(sumCents(list, "total")) }}</td>
              </tr>
            </tfoot>
          </table>
        </div>
      </div>
    </template>
    <template #options>
      <div class="field">
        <button class="btn" :disabled="!invoices.length || !isInApp()" @click="exportXlsx">{{ t("exportXlsx") }}</button>
        <button class="btn" :disabled="!invoices.length" @click="copyTable">{{ t("copyTsv") }}</button>
        <p v-if="note" class="hint" :class="noteErr ? 'danger' : 'ok'">{{ note }}</p>
      </div>
      <p class="hint">{{ t("hint") }}</p>
    </template>
  </FileBatch>
</template>

<style scoped>
.small {
  font-size: 12px;
}
.res {
  border-top: 1px solid var(--line);
  margin-top: 8px;
}
.res-head {
  display: flex;
  gap: 12px;
  align-items: center;
  padding: 8px 10px 4px;
}
.pad {
  padding: 8px 10px 12px;
}
.res-scroll {
  overflow-x: auto;
  padding: 0 10px 10px;
}
.res table {
  width: 100%;
  min-width: 640px;
  table-layout: fixed;
}
.res th:nth-child(1) {
  width: 17%;
}
.res th:nth-child(2) {
  width: 21%;
}
.res th:nth-child(3) {
  width: 84px;
}
.res th:nth-child(6),
.res th:nth-child(7),
.res th:nth-child(8) {
  width: 78px;
}
.clip {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.nowrap {
  white-space: nowrap;
}
tr.dup td {
  background: color-mix(in srgb, var(--danger) 14%, transparent);
}
.badge {
  color: var(--danger);
  font-size: 11px;
  font-family: inherit;
  border: 1px solid var(--danger);
  border-radius: 4px;
  padding: 0 3px;
}
tfoot td {
  font-weight: 600;
  border-top: 2px solid var(--line);
}
.field .btn {
  margin: 0 6px 6px 0;
}
</style>
