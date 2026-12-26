#!/usr/bin/env bash
# Prints the GitHub release notes for a version: its CHANGELOG.md section plus
# download and first-run instructions.
#
#   scripts/release/release-notes.sh 0.2.0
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
| macOS 12+ (Apple silicon / Apple 芯片原生版) | \`OmniKit-$v-macos-arm64.dmg\` |
| macOS 12+ (Universal, including Intel / 通用版，兼容 Intel) | \`OmniKit-$v-macos-universal.dmg\` |
| Windows 10/11 x64, installer / 安装版 | \`OmniKit-$v-windows-x64-setup.exe\` |
| Windows 10/11 x64, no install / 免安装 | \`OmniKit-$v-windows-x64.zip\` |

Check a download with \`SHA256SUMS.txt\`. The \`source-*\` archives are the source code of the bundled FFmpeg, whisper.cpp and the libraries built into FFmpeg.

## First run / 首次打开

**macOS.** Verify the downloaded image against \`SHA256SUMS.txt\`, then drag OmniKit into Applications. If macOS cannot verify the developer, confirm the source before using **System Settings → Privacy & Security → Open Anyway**. Offline speech recognition on Intel Macs requires AVX2.

请先用 \`SHA256SUMS.txt\` 核对下载的磁盘映像，再将 OmniKit 拖入“应用程序”。若 macOS 提示无法验证开发者，请确认文件来源后再前往 **系统设置 → 隐私与安全性 → 仍要打开**。Intel Mac 使用离线语音识别需要 AVX2 支持。

**Windows.** The installer is unsigned. Verify its source and SHA-256 before opening it. It installs to \`%LOCALAPPDATA%\\Programs\\OmniKit\` without administrator rights and adds WebView2 if needed.

Windows 安装包暂未签名，请确认来源并校验 SHA-256 后再打开。安装位置为 \`%LOCALAPPDATA%\\Programs\\OmniKit\`，无需管理员权限。安装程序会在缺少 WebView2 时补装。
EOF
