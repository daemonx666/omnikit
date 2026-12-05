import { defineMessages } from "../../toolkit/i18n";

export default defineMessages({
  "zh-CN": {
    start: "转换为 Word",
    dropHint: "把 Markdown 文件拖到这里，或点击选择",
    missing: "{n} 张图片无法嵌入（远程图片或找不到文件），已保留替代文字",
    images: "已嵌入 {n} 张图片",
    support: "支持的内容",
    list: "标题、段落、粗体 / 斜体 / 删除线 / 行内代码、链接、有序和无序列表（可嵌套）、任务列表、引用、代码块、表格、分隔线、本地图片（PNG / JPEG 等，按页宽缩放）。",
    hint: "输出为同名 .docx，保存在原文件旁（或设置里的文件夹）。图片路径相对 .md 文件所在文件夹；远程图片不会下载。中文使用等线 / 宋体回退字体。",
  },
  en: {
    start: "Convert to Word",
    dropHint: "Drop Markdown files here or click to choose",
    missing: "{n} images could not be embedded (remote or missing); their alt text was kept",
    images: "{n} images embedded",
    support: "Supported",
    list: "Headings, paragraphs, bold / italic / strikethrough / inline code, links, ordered and unordered lists (nested), task lists, quotes, code blocks, tables, rules, local images (PNG / JPEG and more, scaled to page width).",
    hint: "The .docx is saved beside the source file (or in the Settings folder). Image paths are relative to the .md file; remote images are never downloaded. Chinese text uses DengXian / SimSun fallbacks.",
  },
});
