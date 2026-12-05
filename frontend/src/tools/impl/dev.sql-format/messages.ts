import { defineMessages } from "../../toolkit/i18n";

export default defineMessages({
  "zh-CN": {
    dialect: "方言",
    standard: "标准 SQL",
    keywordCase: "关键字",
    upper: "大写",
    lower: "小写",
    preserve: "保持",
    indent: "缩进",
    done: "✓ 已格式化",
    error: "✕ {message}",
    errorAt: "✕ 第 {line} 行第 {column} 列：{message}",
    empty: "在这里粘贴 SQL",
  },
  en: {
    dialect: "Dialect",
    standard: "Standard SQL",
    keywordCase: "Keywords",
    upper: "UPPER",
    lower: "lower",
    preserve: "Keep",
    indent: "Indent",
    done: "✓ Formatted",
    error: "✕ {message}",
    errorAt: "✕ Line {line}, column {column}: {message}",
    empty: "Paste SQL here",
  },
});
