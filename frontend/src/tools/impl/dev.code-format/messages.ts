import { defineMessages } from "../../toolkit/i18n";

export default defineMessages({
  "zh-CN": {
    language: "语言",
    printWidth: "行宽",
    tabWidth: "缩进",
    semi: "分号",
    singleQuote: "单引号",
    done: "✓ 已格式化",
    error: "✕ {message}",
    errorAt: "✕ 第 {line} 行第 {column} 列：{message}",
    empty: "在这里粘贴代码",
    loading: "正在加载格式化引擎…",
    note: "由 Prettier 在本地运行，代码不会离开你的电脑。",
  },
  en: {
    language: "Language",
    printWidth: "Width",
    tabWidth: "Indent",
    semi: "Semicolons",
    singleQuote: "Single quotes",
    done: "✓ Formatted",
    error: "✕ {message}",
    errorAt: "✕ Line {line}, column {column}: {message}",
    empty: "Paste code here",
    loading: "Loading the formatter…",
    note: "Runs Prettier locally; your code never leaves this computer.",
  },
});
