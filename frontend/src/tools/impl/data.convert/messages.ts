import { defineMessages } from "../../toolkit/i18n";

export default defineMessages({
  "zh-CN": {
    to: "转换为",
    sheet: "工作簿的工作表",
    first: "第一个工作表",
    all: "全部工作表（每个一个文件）",
    infer: "识别数字和布尔值（JSON / SQL）",
    inferHint: "关闭时全部按字符串输出。前导 0（如手机号 013…）和超过 15 位的数字始终保持字符串。",
    header: "第一行是表头",
    tableName: "SQL 表名（留空用文件名）",
    bom: "写入 UTF-8 BOM（Excel 打开中文不乱码）",
    start: "转换",
    dropHint: "把 CSV / Excel / JSON 文件拖到这里，或点击选择",
    hint: "输入：CSV、TSV、XLSX、JSON（对象数组）、JSONL。CSV 自动识别 UTF-8 / GBK。输出保存在原文件旁（或设置里的文件夹），不会覆盖已有文件。",
    xlsNote: "不支持 .xls，请先另存为 .xlsx",
  },
  en: {
    to: "Convert to",
    sheet: "Workbook sheet",
    first: "First sheet",
    all: "All sheets (one file each)",
    infer: "Detect numbers and booleans (JSON / SQL)",
    inferHint: "Off: everything is written as strings. Values with leading zeros (phone numbers like 013…) and numbers over 15 digits always stay strings.",
    header: "First row is a header",
    tableName: "SQL table name (blank = file name)",
    bom: "Write a UTF-8 BOM (so Excel shows Chinese correctly)",
    start: "Convert",
    dropHint: "Drop CSV / Excel / JSON files here or click to choose",
    hint: "Input: CSV, TSV, XLSX, JSON (array of objects), JSONL. CSV encoding (UTF-8 / GBK) is detected. Output is saved beside the source (or in the Settings folder) and never overwrites.",
    xlsNote: ".xls is not supported; save as .xlsx first",
  },
});
