import { defineMessages } from "../../toolkit/i18n";

export default defineMessages({
  "zh-CN": {
    password: "密码（7z / rar，可选）",
    passwordPh: "没有密码就留空",
    start: "解压",
    drop: "把压缩包拖到这里，或点击选择",
    hint: "支持 zip（自动识别 GBK / Shift-JIS 文件名）、7z、rar（含分卷，请选第一卷）、tar、tar.gz / tgz、tar.bz2、tar.xz、gz、bz2、xz。解压到压缩包旁边的新文件夹，不会覆盖已有文件。",
    safety: "安全：拒绝 .. 和绝对路径，不创建符号链接，限制总大小（20 GB）、文件数（20 万）和压缩比，防止压缩炸弹。",
    passwordNote: "密码只在本次解压中使用，不会保存。",
  },
  en: {
    password: "Password (7z / rar, optional)",
    passwordPh: "Leave empty if there is none",
    start: "Extract",
    drop: "Drop archives here, or click to choose",
    hint: "Supports zip (GBK / Shift-JIS names are detected), 7z, rar (multi-volume: pick the first part), tar, tar.gz / tgz, tar.bz2, tar.xz, gz, bz2 and xz. Extracts into a new folder next to the archive and never overwrites.",
    safety: "Safety: rejects .. and absolute paths, creates no symbolic links, and caps total size (20 GB), file count (200k) and compression ratio against zip bombs.",
    passwordNote: "The password is used for this run only and is never saved.",
  },
});
