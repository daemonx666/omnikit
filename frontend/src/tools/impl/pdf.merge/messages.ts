import { defineMessages } from "../../toolkit/i18n";

export default defineMessages({
  "zh-CN": {
    start: "合并",
    dropHint: "把 PDF 拖到这里，或点击选择（至少 2 个）",
    name: "输出文件名",
    namePh: "merged.pdf",
    bookmarks: "为每个文件添加书签",
    bookmarksHint: "书签名取自文件名，方便在阅读器中跳转。",
    password: "PDF 密码（如有加密文件）",
    passwordHint: "所有加密文件需使用同一个密码。",
    pwNeeded: "此文件已加密，请在右侧填写密码后重试。",
    hint: "按列表顺序合并，可拖动或用 ↑ ↓ 调整顺序。原文件不会被修改。",
  },
  en: {
    start: "Merge",
    dropHint: "Drop PDFs here or click to choose (at least 2)",
    name: "Output file name",
    namePh: "merged.pdf",
    bookmarks: "Add a bookmark for each file",
    bookmarksHint: "Bookmarks use the file names, so readers can jump between files.",
    password: "PDF password (for protected files)",
    passwordHint: "All protected files must use the same password.",
    pwNeeded: "This file is protected. Enter the password on the right and try again.",
    hint: "Files are merged in list order; drag rows or use ↑ ↓ to reorder. Originals are never changed.",
  },
});
