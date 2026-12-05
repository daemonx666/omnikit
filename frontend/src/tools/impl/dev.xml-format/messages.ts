import { defineMessages } from "../../toolkit/i18n";

export default defineMessages({
  "zh-CN": {
    indent: "缩进",
    minify: "压缩",
    valid: "✓ XML 格式正确",
    error: "✕ 第 {line} 行第 {column} 列：{message}",
    empty: "在这里粘贴 XML",
    note: "注释、CDATA、处理指令、属性顺序和文本内容都会原样保留，只调整节点之间的空白。",
  },
  en: {
    indent: "Indent",
    minify: "Minify",
    valid: "✓ Valid XML",
    error: "✕ Line {line}, column {column}: {message}",
    empty: "Paste XML here",
    note: "Comments, CDATA, processing instructions, attribute order and text are kept as written; only whitespace between nodes changes.",
  },
});
