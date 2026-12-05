import { defineMessages } from "../../toolkit/i18n";

export default defineMessages({
  "zh-CN": {
    algos: "算法",
    expected: "对比哈希值（可选）",
    expectedPh: "粘贴网站给出的哈希值，自动判断算法",
    match: "✓ 与 {algo} 一致",
    noMatch: "✕ 不一致",
    start: "计算哈希",
    exportCsv: "导出 CSV",
    hint: "文件只在本机读取，不会上传。大文件会显示进度。",
    pickOne: "至少选择一种算法",
  },
  en: {
    algos: "Algorithms",
    expected: "Compare with (optional)",
    expectedPh: "Paste the hash from the download page; the algorithm is detected",
    match: "✓ Matches {algo}",
    noMatch: "✕ Does not match",
    start: "Calculate",
    exportCsv: "Export CSV",
    hint: "Files are read on this computer only; nothing is uploaded. Large files show progress.",
    pickOne: "Choose at least one algorithm",
  },
});
