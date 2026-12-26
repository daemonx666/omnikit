<div align="center">

# OmniKit

### 本地优先的桌面工作台，内置 111 个工具与操作入口。

**图片 · PDF · 文件 · 音频 · 视频 · 文本 · 开发 · 办公 · 换算 · 设计 · 数据 · 实用工具 · 安全 · AI**

从今天的任务、日程和待回顾内容开始，继续上次的笔记、对话或文件处理。<br>
支持 **macOS**、**Windows** 和 Linux 桌面构建，另附可安装的移动网页。联网服务与本地模型按需配置。

[![License: MIT](https://img.shields.io/badge/license-MIT-111111)](LICENSE)
![macOS](https://img.shields.io/badge/macOS-000000?logo=apple&logoColor=white)
![Windows](https://img.shields.io/badge/Windows-0078D4?logo=windows&logoColor=white)
[![Release](https://img.shields.io/github/v/release/daemonx666/omnikit?include_prereleases&label=版本)](https://github.com/daemonx666/omnikit/releases)

[English](README.md) · **简体中文**

</div>

> **OmniKit 0.2.1** · [更新日志](CHANGELOG.md#021---2026-12-27) · [下载安装](#安装)

## 个人工作台

从同一窗口打开工具、笔记、日历和任务。使用 ⌘K 或 Ctrl+K 搜索，使用 ⌘N 或 Ctrl+N 快速新建。左下角「工作台设置」可以调整布局、主题色和临时标签。

把两版文件夹拖到首页，点开一份 JSON 查看字段差异，采纳或撤销单项修改，再切回原标签核对表格。受支持的编辑器可在当前窗口保留 5 个临时标签。初次体验可选「对比 → 文件夹对比 → 试用示例」。

[工作台功能、数据和使用边界](docs/dev/workbench.md) · [Linux 支持说明](docs/dev/linux-workbench.md)

## 为什么做 OmniKit

很多"在线工具"网站要你把合同、发票、家人照片上传到别人的服务器。OmniKit 在你自己的电脑上完成同样的事：

- **本地优先**。待办、笔记和健康记录保存在本机。天气、行情、资讯和日历订阅会向相应数据源请求内容。查询订阅额度时，本机客户端可能联网。版本检查可在「设置 → 隐私」关闭。
- **111 个内置工具**。压缩图片、合并 PDF、格式化 JSON、转换时间戳、剪视频和生成密码都能从同一个搜索框打开。
- **AI 按需使用**。可以使用本机已登录的 Codex、Claude Code，或自行配置 OpenAI、Anthropic、Gemini 兼容网关。网关密钥使用系统密钥存储。所选内容、附件和启用的上下文可能发送给对应服务，自动化任务也会按配置调用服务。
- **原生中英文**：界面、工具名和搜索都支持中英文，英文名、中文名、拼音全拼和首字母都能搜到（`json`、`格式化`、`gsh`）。
- **免费开源**，采用 MIT 许可证。

## 工具规划

下表是完整规划。首版实现的 98 项在[工具清单](docs/tool-catalog.md)中标有 ★。

| 分类 | 示例 | 规划数 |
|---|---|---|
| 🖼️ 图片 | 压缩、格式转换（HEIC / WebP / AVIF）、改尺寸、裁剪、水印、去 EXIF、文字识别、抠图、应用图标生成 | 67 |
| 📄 PDF | 合并、拆分、压缩、PDF 与图片互转、签名、涂黑、OCR、页码、加密 | 50 |
| 📁 文件 | 批量重命名、重复文件查找、zip / 7z / rar、哈希校验、编码转换、局域网互传 | 39 |
| 🎵 音频 | 格式转换、剪辑、合并、音量标准化、录音、语音转文字（本地 Whisper） | 34 |
| 🎬 视频 | 格式转换、压缩、提取音频、录屏、自动字幕、视频转 GIF | 37 |
| 📝 文本 | 字数统计、文本对比、正则查找替换、Markdown 编辑、简繁转换、离线词典 | 55 |
| 💻 开发 | JSON / YAML / XML / SQL 格式化、Base64、URL、JWT、时间戳、正则测试、UUID、哈希、HTTP 调试 | 91 |
| 💼 办公 | 表格合并、Markdown 转 Word、发票合并打印、OFD 查看、工作日计算（含调休） | 40 |
| 🔢 换算 | 单位、汇率、时区、农历、房贷与个税计算 | 50 |
| 🎨 设计 | 颜色转换、屏幕取色、对比度检查、图标库、字体工具 | 39 |
| 📊 数据 | CSV 编辑、用 SQL 查询 CSV / Excel / JSON、快速图表、数据脱敏 | 30 |
| 🧰 实用工具 | 命令面板、剪贴板历史、截图、防休眠、系统信息、设备测试 | 38 |
| 🔐 安全 | 密码生成、文件加密、两步验证码、敏感信息扫描 | 31 |
| 🤖 AI | 翻译、润色、总结、文档问答、截图问答、自定义 AI 工具、MCP 服务 | 56 |

### 为效率设计

- **命令面板**：按全局快捷键，输入几个字母，直接打开工具。
- **剪贴板识别**：复制了 JSON、时间戳或链接，OmniKit 会推荐对应的工具。
- **拖拽即用，默认批量**：把 200 张照片拖进压缩工具，自动排队处理。
- **继续工作**。从首页重新打开上次的会话、笔记、草稿或已保存的文件清单。

### 用你自己的 AI 网关

| 协议 | 可接入 |
|---|---|
| OpenAI 兼容 | OpenAI、DeepSeek、Kimi、通义千问、智谱 GLM、OpenRouter、Ollama、LM Studio，以及任何 OpenAI 兼容网关 |
| Anthropic | Claude API 及兼容网关 |
| Google | Gemini API |

每个工具都可以单独选择服务商和模型。请求从你的电脑直接发到你配置的网关，中间没有 OmniKit 的服务器，也不收集任何使用数据。

除了内置的 AI 工具，你还可以：

- **自定义 AI 工具**：把提示词模板保存成新工具，它会出现在命令面板里。
- **串联工作流**：例如截图 → 文字识别 → 翻译 → 复制。
- **让 Agent 调用 OmniKit**：可选的 MCP 服务，让 Claude、Codex 等 Agent 调用 OmniKit 的本地工具。

## 安装

**最新版本：[OmniKit 0.2.1](https://github.com/daemonx666/omnikit/releases/tag/v0.2.1)**（预览版，2026-12-27）· [全部版本](https://github.com/daemonx666/omnikit/releases)

| 系统 | 下载 |
|---|---|
| macOS 12+（Apple 芯片原生版，M 系列） | [OmniKit-0.2.1-macos-arm64.dmg](https://github.com/daemonx666/omnikit/releases/download/v0.2.1/OmniKit-0.2.1-macos-arm64.dmg) |
| macOS 12+（通用版，兼容 Intel 和 Apple 芯片） | [OmniKit-0.2.1-macos-universal.dmg](https://github.com/daemonx666/omnikit/releases/download/v0.2.1/OmniKit-0.2.1-macos-universal.dmg) |
| Windows 10/11 x64，安装版 | [OmniKit-0.2.1-windows-x64-setup.exe](https://github.com/daemonx666/omnikit/releases/download/v0.2.1/OmniKit-0.2.1-windows-x64-setup.exe) |
| Windows 10/11 x64，免安装 | [OmniKit-0.2.1-windows-x64.zip](https://github.com/daemonx666/omnikit/releases/download/v0.2.1/OmniKit-0.2.1-windows-x64.zip) |

- **macOS** — 打开磁盘映像，把 OmniKit 拖入「应用程序」。如果系统提示无法验证开发者，请先核对下载来源和校验值，再使用系统的「隐私与安全性」设置。
- **Windows：** 安装版不需要管理员权限，装在 `%LOCALAPPDATA%\Programs\OmniKit`；.zip 解压即用。文件暂未签名，如果 SmartScreen 提示“Windows 已保护你的电脑”，点 **更多信息 → 仍要运行**。

FFmpeg 和 whisper.cpp 已随应用附带。每个版本都附有 SHA-256 校验文件 `SHA256SUMS.txt` 和内置程序的源代码。有新版本时侧边栏会提示，下载后覆盖安装即可，设置会保留。Homebrew 和 winget 安装方式在计划中。

**卸载。** Windows 用 设置 → 应用（或卸载程序），会一并删除开机启动项。macOS 请先关闭 **登录时启动** 再把 OmniKit 移到废纸篓，或者之后手动删除 `~/Library/LaunchAgents/io.github.daemonx666.omnikit.plist`。设置和日志在 `~/Library/Application Support/OmniKit`（macOS）或 `%AppData%\OmniKit`（Windows）。

## 从源码构建

需要 Go 1.26+、Node.js 20+、pnpm 和 [Wails v3](https://v3.wails.io/) 命令行工具（`go install github.com/wailsapp/wails/v3/cmd/wails3@latest`）。

```sh
git clone https://github.com/daemonx666/omnikit.git
cd omnikit
wails3 dev      # 开发模式运行
wails3 build    # 构建发布版本
```

工作台保留原有 98 项工具，新增 13 项对比、开发和数据处理工具。发布包含 FFmpeg 和 Whisper 命令行程序。打包和签名步骤见[发布流程](docs/dev/releasing.md)。

## 技术栈

| 层 | 选择 |
|---|---|
| 桌面壳 | Go + [Wails v3](https://github.com/wailsapp/wails)，使用系统 WebView（WKWebView / WebView2） |
| 界面 | 内嵌 Web 前端，浅色和深色主题，`zh-CN` 与 `en` 语言包 |
| 图片 | 纯 Go 图像处理，WebP / AVIF 使用 libwebp、libavif 的 WebAssembly 版本 |
| PDF | [pdfcpu](https://github.com/pdfcpu/pdfcpu) 负责编辑，[PDFium](https://pdfium.googlesource.com/pdfium/)（WebAssembly）负责渲染 |
| 音视频 | 内置 [FFmpeg](https://ffmpeg.org/)（LGPL 构建），配合系统硬件编码器 |
| 文字识别 | macOS Vision 和 Windows.Media.Ocr（系统自带） |
| 本地模型 | [ONNX Runtime](https://onnxruntime.ai/) 和 [whisper.cpp](https://github.com/ggml-org/whisper.cpp)，按需下载 |
| 数据 | SQLite（纯 Go），大数据量场景计划接入 [DuckDB](https://duckdb.org/) |
| AI | 内置适配层，支持 OpenAI、Anthropic、Gemini 三种协议 |

各依赖的许可证见 [docs/licensing.md](docs/licensing.md)。

## 路线图

- [x] 工具清单（14 个分类，657 个工具）
- [x] 应用框架：窗口、工具注册、命令面板、设置、中英文
- [x] AI 网关设置和第一批 AI 工具
- [x] 第一个版本：98 个 ★ 工具（[MVP 规格](docs/specs/mvp.md)、[更新日志](CHANGELOG.md)）
- [ ] 访达和资源管理器右键集成
- [ ] 社区工具插件接口
- [ ] 社区贡献更多语言（繁体中文、日文等）

## 参与贡献

欢迎提交 Bug、工具建议和 Pull Request，请先阅读 [CONTRIBUTING.md](CONTRIBUTING.md)。想要新工具，请用 **Tool request** 模板开 Issue。

## 安全问题

发现安全漏洞请按 [SECURITY.md](SECURITY.md) 私下报告，不要发公开 Issue。

## 许可证

OmniKit 采用 [MIT 许可证](LICENSE)。内置的第三方组件保留各自的许可证（例如 FFmpeg 为 LGPL-2.1），详见 [docs/licensing.md](docs/licensing.md)。

## 关键词

离线工具箱 · 万能工具箱 · 本地工具 · 隐私工具 · 开发者工具 · Mac 工具软件 · Windows 工具软件 · 图片压缩 · 图片格式转换 · HEIC 转 JPG · 抠图 · 证件照 · PDF 合并 · PDF 拆分 · PDF 压缩 · PDF 转图片 · PDF 转 Word · OFD 转 PDF · 发票合并打印 · 视频压缩 · 视频格式转换 · 录屏 · 音频转换 · 语音转文字 · 文字识别 OCR · JSON 格式化 · Base64 · 时间戳转换 · 正则测试 · 单位换算 · 汇率换算 · 房贷计算器 · 个税计算 · 取色器 · 密码生成器 · 文件加密 · 批量重命名 · 重复文件查找 · 剪贴板管理 · AI 工具箱 · 自带 API Key · OpenAI · Claude · Gemini · MCP · 在线工具网站替代品 · 开源软件
