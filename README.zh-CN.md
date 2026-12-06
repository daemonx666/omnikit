<div align="center">

# OmniKit

### 650+ 个离线工具，装进一个桌面应用。文件不出你的电脑。

**图片 · PDF · 文件 · 音频 · 视频 · 文本 · 开发 · 办公 · 换算 · 设计 · 数据 · 实用工具 · 安全 · AI**

开源、本地优先的万能工具箱，支持 **macOS** 和 **Windows**。<br>
没有服务端，不用注册，不上传文件。想用 AI 工具时，接入你自己的 AI 网关（OpenAI、Claude、Gemini）即可。

[![License: MIT](https://img.shields.io/badge/license-MIT-111111)](LICENSE)
![macOS](https://img.shields.io/badge/macOS-000000?logo=apple&logoColor=white)
![Windows](https://img.shields.io/badge/Windows-0078D4?logo=windows&logoColor=white)
[![Release](https://img.shields.io/github/v/release/daemonx666/omnikit?include_prereleases&label=版本)](https://github.com/daemonx666/omnikit/releases)

[English](README.md) · **简体中文**

</div>

> **当前状态：预览版（0.1）。** 第一个版本包含[工具清单](docs/tool-catalog.md)里标 ★ 的 98 个工具，其余工具会陆续加入。预览版难免有问题，欢迎提 Issue；也欢迎 Star 或 Watch 关注进展。

## 为什么做 OmniKit

很多"在线工具"网站要你把合同、发票、家人照片上传到别人的服务器。OmniKit 在你自己的电脑上完成同样的事：

- **本地优先**：所有工具都在本机运行，文件不上传。少数需要公开数据的工具（汇率、Whois 等）会明确标注，并且可以关闭联网。
- **一个应用，几百个工具**：压缩图片、合并 PDF、格式化 JSON、转换时间戳、剪视频、生成密码，一个搜索框搞定，不用开二十个网页。
- **AI 可选，而且用你自己的**：AI 分类支持你配置的任意网关，包括 OpenAI 兼容接口、Anthropic（Claude）和 Google Gemini 接口，也可以是本地网关。API 密钥存在系统钥匙串里。不接网关时，其余 600 多个工具照常可用。
- **原生中英文**：界面、工具名和搜索都支持中英文，英文名、中文名、拼音全拼和首字母都能搜到（`json`、`格式化`、`gsh`）。
- **免费开源**，采用 MIT 许可证。

## 功能

| 分类 | 示例 | 数量 |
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

完整的 657 个工具见 [docs/tool-catalog.md](docs/tool-catalog.md)。

### 为效率设计

- **命令面板**：按全局快捷键，输入几个字母，直接打开工具。
- **剪贴板识别**：复制了 JSON、时间戳或链接，OmniKit 会推荐对应的工具。
- **拖拽即用，默认批量**：把 200 张照片拖进压缩工具，自动排队处理。
- **系统右键菜单**：macOS 的访达快速操作，Windows 的资源管理器右键菜单。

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

**最新版本：[OmniKit 0.1.0](https://github.com/daemonx666/omnikit/releases/tag/v0.1.0)**（预览版，2026-12-05）· [全部版本](https://github.com/daemonx666/omnikit/releases)

| 系统 | 下载 |
|---|---|
| macOS 12+（Apple 芯片和 Intel） | [OmniKit-0.1.0-macos-universal.dmg](https://github.com/daemonx666/omnikit/releases/download/v0.1.0/OmniKit-0.1.0-macos-universal.dmg) |
| Windows 10/11 x64，安装版 | [OmniKit-0.1.0-windows-x64-setup.exe](https://github.com/daemonx666/omnikit/releases/download/v0.1.0/OmniKit-0.1.0-windows-x64-setup.exe) |
| Windows 10/11 x64，免安装 | [OmniKit-0.1.0-windows-x64.zip](https://github.com/daemonx666/omnikit/releases/download/v0.1.0/OmniKit-0.1.0-windows-x64.zip) |

- **macOS：** 打开 .dmg，把 OmniKit 拖进“应用程序”。应用暂未经过苹果公证，第一次打开时请到 **系统设置 → 隐私与安全性**，点 **仍要打开**（也可以在终端运行 `xattr -dr com.apple.quarantine /Applications/OmniKit.app`）。
- **Windows：** 安装版不需要管理员权限，装在 `%LOCALAPPDATA%\Programs\OmniKit`；.zip 解压即用。文件暂未签名，如果 SmartScreen 提示“Windows 已保护你的电脑”，点 **更多信息 → 仍要运行**。

FFmpeg 和 whisper.cpp 已随应用附带。每个版本都附有 SHA-256 校验文件 `SHA256SUMS.txt` 和内置程序的源代码。Homebrew 和 winget 安装方式在计划中。

## 从源码构建

需要 Go 1.26+、Node.js 20+、pnpm 和 [Wails v3](https://v3.wails.io/) 命令行工具（`go install github.com/wailsapp/wails/v3/cmd/wails3@latest`）。

```sh
git clone https://github.com/daemonx666/omnikit.git
cd omnikit
wails3 dev      # 开发模式运行
wails3 build    # 构建发布版本
```

应用框架和全部 98 个首批工具都已经可以使用，包括音视频（FFmpeg）、离线语音转文字（whisper.cpp）、OCR、抠图、截图、屏幕取色、剪贴板历史、全局快捷键和菜单栏/托盘图标，以及接入你自己的 OpenAI、Claude 或 Gemini 兼容网关的 AI 工具（对话、翻译、划词翻译、文档问答等）。发布包由 [GitHub Actions](.github/workflows/release.yml) 构建，流程见 [docs/dev/releasing.md](docs/dev/releasing.md)。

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
