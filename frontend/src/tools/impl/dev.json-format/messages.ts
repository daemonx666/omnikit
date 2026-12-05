import { defineMessages } from "../../toolkit/i18n";

export default defineMessages({
  "zh-CN": {
    indent: "缩进",
    minify: "压缩",
    sortKeys: "按键名排序",
    valid: "✓ 格式正确",
    error: "✕ 第 {line} 行第 {column} 列：{message}",
    empty: "在这里粘贴 JSON",
    preserveNote: "数字和字符串按原样保留，大整数不会丢失精度。",
  },
  en: {
    indent: "Indent",
    minify: "Minify",
    sortKeys: "Sort keys",
    valid: "✓ Valid JSON",
    error: "✕ Line {line}, column {column}: {message}",
    empty: "Paste JSON here",
    preserveNote: "Numbers and strings are kept exactly as written; big integers never lose precision.",
  },
});
