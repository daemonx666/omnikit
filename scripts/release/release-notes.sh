#!/usr/bin/env bash
# Prints the GitHub release notes for a version: its CHANGELOG.md section plus
# download and first-run instructions.
#
#   scripts/release/release-notes.sh 0.1.0
source "$(dirname "$0")/lib.sh"

v=${1:-}; [ -n "$v" ] || die "usage: $0 X.Y.Z"
section=$(awk -v v="$v" '
  $0 ~ "^## \\[" v "\\]" { on = 1; next }
  on && /^## \[/ { exit }
  on { print }
' "$ROOT_DIR/CHANGELOG.md")
[ -n "$(printf '%s' "$section" | tr -d '[:space:]')" ] || die "CHANGELOG.md has no section for [$v]"

printf '%s\n' "$section"
cat <<EOF

## Download / 下载

| System / 系统 | File / 文件 |
|---|---|
| macOS 12+ (Apple silicon and Intel) | \`OmniKit-$v-macos-universal.dmg\` |
| Windows 10/11 x64, installer / 安装版 | \`OmniKit-$v-windows-x64-setup.exe\` |
| Windows 10/11 x64, no install / 免安装 | \`OmniKit-$v-windows-x64.zip\` |

Check a download with \`SHA256SUMS.txt\`. The \`source-*\` archives are the source code of the bundled FFmpeg, whisper.cpp and the libraries built into FFmpeg.

## First run / 首次打开

**macOS.** Open the .dmg and drag OmniKit to Applications. Open it once; macOS says it cannot verify the developer. Go to **System Settings → Privacy & Security**, scroll down and click **Open Anyway**. (Or run \`xattr -dr com.apple.quarantine /Applications/OmniKit.app\` in Terminal.)

打开 .dmg，把 OmniKit 拖进“应用程序”。第一次打开时 macOS 会提示无法验证开发者：到 **系统设置 → 隐私与安全性**，往下找到 OmniKit，点 **仍要打开**。（也可以在终端运行 \`xattr -dr com.apple.quarantine /Applications/OmniKit.app\`。）

**Windows.** The installer is not code-signed yet, so SmartScreen may say "Windows protected your PC". Click **More info → Run anyway**. The installer needs no administrator rights and installs to \`%LOCALAPPDATA%\\Programs\\OmniKit\`. OmniKit uses Microsoft Edge WebView2, which Windows 11 includes; on Windows 10 the installer adds it if missing.

安装包暂未签名，SmartScreen 可能提示“Windows 已保护你的电脑”：点 **更多信息 → 仍要运行**。安装不需要管理员权限，装在 \`%LOCALAPPDATA%\\Programs\\OmniKit\`。OmniKit 使用系统自带的 WebView2（Windows 11 已内置，Windows 10 缺少时安装包会自动安装）。
EOF
