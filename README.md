<div align="center">

# OmniKit

### A local-first personal workspace with 111 built-in tools and actions.

**Image · PDF · File · Audio · Video · Text · Developer · Office · Converters · Design · Data · Utilities · Security · AI**

Plan your day, review notes, and resume conversations or batches from one workspace.<br>
Desktop builds target **macOS**, **Windows**, and Linux. A companion web app supports mobile capture. Configure online sources and AI providers as needed.

[![License: MIT](https://img.shields.io/badge/license-MIT-111111)](LICENSE)
![macOS](https://img.shields.io/badge/macOS-000000?logo=apple&logoColor=white)
![Windows](https://img.shields.io/badge/Windows-0078D4?logo=windows&logoColor=white)
[![Release](https://img.shields.io/github/v/release/daemonx666/omnikit?include_prereleases&label=release)](https://github.com/daemonx666/omnikit/releases)

**English** · [简体中文](README.zh-CN.md)

</div>

> **OmniKit 0.2.0** · [Release notes](CHANGELOG.md#020---2026-12-26) · [Downloads](#install)

## Personal workspace

Open tools, notes, calendar events and tasks from one workspace. Use ⌘K or Ctrl+K to search, ⌘N or Ctrl+N to capture a new item, and **Personalize** to choose a layout and accent color.

Drop two folders into Home to find changed files. Open a JSON change, apply a single field and undo it, then switch back to review spreadsheet rows. Supported editors keep up to five tabs in memory. Try **Compare → Folder Diff → Try sample** without opening a personal file.

[Workspace guide (Chinese)](docs/dev/workbench.md) · [Linux notes](docs/dev/linux-workbench.md)

## Why OmniKit

Most "free online tools" sites ask you to upload a contract, an invoice or a family photo to someone else's server. OmniKit does the same jobs on your own machine:

- **Local-first.** Tasks, notes and health records stay on your device. Weather, market data, news and calendar subscriptions contact their respective sources. Local clients may go online to check quotas. You can disable update checks under Settings → Privacy.
- **111 built-in tools.** Find image compression, PDF merging, JSON formatting, timestamp conversion, video trimming and password generation in the same search box.
- **Optional AI.** Use a signed-in Codex or Claude Code client, or configure an OpenAI, Anthropic or Gemini compatible gateway. Gateway keys use the system credential store. Your selected content, attachments and enabled context may be sent to that service, including when a configured workflow runs.
- **Native Chinese and English.** The interface, tool names and search work in both languages. Search by English name, Chinese name or pinyin (`json`, `格式化`, `gsh`).
- **Free and open source** under the MIT license.

## Tool roadmap

The table covers the full roadmap. The [tool catalog](docs/tool-catalog.md) marks the 98 first-release tools with ★.

| Category | Examples | Planned |
|---|---|---|
| 🖼️ Image | Compress, convert (HEIC/WebP/AVIF), resize, crop, watermark, strip EXIF, OCR, remove background, app icon generator | 67 |
| 📄 PDF | Merge, split, compress, PDF ↔ images, sign, redact, OCR, page numbers, encrypt | 50 |
| 📁 File | Batch rename, duplicate finder, zip/7z/rar, checksums, encoding converter, LAN transfer | 39 |
| 🎵 Audio | Convert, trim, merge, normalize, record, speech to text (local Whisper) | 34 |
| 🎬 Video | Convert, compress, extract audio, screen recorder, auto subtitles, video to GIF | 37 |
| 📝 Text | Word counter, diff, regex find & replace, Markdown editor, Simplified ↔ Traditional Chinese, dictionary | 55 |
| 💻 Developer | JSON/YAML/XML/SQL formatters, Base64, URL, JWT, timestamp, regex tester, UUID, hash, HTTP client | 91 |
| 💼 Office | Merge spreadsheets, Markdown to Word, invoice tools, OFD viewer, workday calculator | 40 |
| 🔢 Converters | Units, currency, time zones, lunar calendar, mortgage and income tax calculators | 50 |
| 🎨 Design | Color converter, screen color picker, contrast checker, icon library, font tools | 39 |
| 📊 Data | CSV editor, query CSV/Excel/JSON with SQL, quick charts, data masking | 30 |
| 🧰 Utilities | Command palette, clipboard history, screenshot, keep awake, system info, device tests | 38 |
| 🔐 Security | Password generator, file encryption, TOTP authenticator, secret scanner | 31 |
| 🤖 AI | Translate, polish, summarize, chat with files, ask about screen, custom AI tools, MCP server | 56 |

### Built for speed

- **Command palette.** Press a global shortcut, type a few letters, run a tool.
- **Smart clipboard.** Copy JSON, a timestamp or a URL and OmniKit suggests the right tool.
- **Drag and drop, batch by default.** Drop 200 photos onto the compressor; it queues them.
- **Resume work.** Reopen a recent conversation, note, draft or saved file list from the home page.

### AI tools with your own gateway

| Protocol | Works with |
|---|---|
| OpenAI-compatible | OpenAI, DeepSeek, Moonshot/Kimi, Qwen, GLM, OpenRouter, Ollama, LM Studio, and any OpenAI-compatible gateway |
| Anthropic | Claude API and compatible gateways |
| Google | Gemini API |

You choose a provider and model per tool. Requests go straight from your computer to the gateway you configured. OmniKit has no server in between and collects no telemetry.

Beyond the built-in AI tools, you can:

- **Create custom AI tools.** Save a prompt template as a new tool; it shows up in the command palette.
- **Chain tools into workflows**, such as screenshot → OCR → translate → copy.
- **Use OmniKit from your agents.** An optional MCP server lets Claude, Codex and other agents call OmniKit's local tools.

## Install

**Latest: [OmniKit 0.2.0](https://github.com/daemonx666/omnikit/releases/tag/v0.2.0)** (pre-release, 2026-12-26) · [all releases](https://github.com/daemonx666/omnikit/releases)

| System | Download |
|---|---|
| macOS 12+ (Apple silicon, native ARM64) | [OmniKit-0.2.0-macos-arm64.dmg](https://github.com/daemonx666/omnikit/releases/download/v0.2.0/OmniKit-0.2.0-macos-arm64.dmg) |
| macOS 12+ (Universal, Intel and Apple silicon) | [OmniKit-0.2.0-macos-universal.dmg](https://github.com/daemonx666/omnikit/releases/download/v0.2.0/OmniKit-0.2.0-macos-universal.dmg) |
| Windows 10/11 x64, installer | [OmniKit-0.2.0-windows-x64-setup.exe](https://github.com/daemonx666/omnikit/releases/download/v0.2.0/OmniKit-0.2.0-windows-x64-setup.exe) |
| Windows 10/11 x64, no install | [OmniKit-0.2.0-windows-x64.zip](https://github.com/daemonx666/omnikit/releases/download/v0.2.0/OmniKit-0.2.0-windows-x64.zip) |

- **macOS** — Open the disk image and drag OmniKit to Applications. If macOS flags an unidentified developer, verify the package against the published checksums before using the system’s Privacy & Security controls.
- **Windows:** the installer needs no administrator rights and installs to `%LOCALAPPDATA%\Programs\OmniKit`; the .zip runs without installing. The files are not code-signed yet; if SmartScreen says "Windows protected your PC", click **More info → Run anyway**.

FFmpeg and whisper.cpp come with the app. Each release lists SHA-256 checksums in `SHA256SUMS.txt` and attaches the source code of the bundled programs. OmniKit tells you in the sidebar when a new version is out; install it over the old one and your settings are kept. Homebrew and winget packages are planned.

**Uninstalling.** On Windows use Settings → Apps (or the uninstaller), which also removes the login item. On macOS, turn off **Launch at login** before moving OmniKit to the Trash, or delete `~/Library/LaunchAgents/io.github.daemonx666.omnikit.plist` afterwards. Settings and logs are in `~/Library/Application Support/OmniKit` (macOS) or `%AppData%\OmniKit` (Windows).

## Build from source

Requirements: Go 1.26+, Node.js 20+, pnpm, and the [Wails v3](https://v3.wails.io/) CLI (`go install github.com/wailsapp/wails/v3/cmd/wails3@latest`).

```sh
git clone https://github.com/daemonx666/omnikit.git
cd omnikit
wails3 dev      # run in development mode
wails3 build    # build a release binary
```

The workspace includes the original 98 tools and 13 additional tools for comparisons, developer tasks and data cleanup. Release packages include FFmpeg and the Whisper command-line program. See [the release process](docs/dev/releasing.md) for build and signing details.

## Tech stack

| Layer | Choice |
|---|---|
| Desktop shell | Go + [Wails v3](https://github.com/wailsapp/wails), using the system WebView (WKWebView / WebView2) |
| UI | Embedded web front end, light and dark themes, i18n with `zh-CN` and `en` language packs |
| Image | Pure Go image processing, WebP/AVIF via WebAssembly builds of libwebp and libavif |
| PDF | [pdfcpu](https://github.com/pdfcpu/pdfcpu) for editing, [PDFium](https://pdfium.googlesource.com/pdfium/) (WebAssembly) for rendering |
| Audio and video | Bundled [FFmpeg](https://ffmpeg.org/) (LGPL build) with system hardware encoders |
| OCR | macOS Vision and Windows.Media.Ocr (built into the OS) |
| Local models | [ONNX Runtime](https://onnxruntime.ai/) and [whisper.cpp](https://github.com/ggml-org/whisper.cpp), downloaded on demand |
| Data | SQLite (pure Go), with [DuckDB](https://duckdb.org/) planned for large data |
| AI | Built-in adapter for OpenAI, Anthropic and Gemini protocols |

Licensing of each dependency is tracked in [docs/licensing.md](docs/licensing.md).

## Roadmap

- [x] Tool catalog (657 tools in 14 categories)
- [x] App shell: window, tool registry, command palette, settings, i18n
- [x] AI gateway settings and the first AI tools
- [x] First release: 98 ★ tools ([MVP spec](docs/specs/mvp.md), [changelog](CHANGELOG.md))
- [ ] Finder and Explorer right-click integration
- [ ] Plugin API for community tools
- [ ] More languages (Traditional Chinese, Japanese) from the community

## Contributing

Bug reports, tool ideas and pull requests are welcome. Read [CONTRIBUTING.md](CONTRIBUTING.md) first. To propose a new tool, open an issue with the **Tool request** template.

## Security

Please report vulnerabilities privately as described in [SECURITY.md](SECURITY.md), not in public issues.

## License

OmniKit is released under the [MIT License](LICENSE). Bundled third-party components keep their own licenses (for example, FFmpeg under LGPL-2.1); see [docs/licensing.md](docs/licensing.md).

## Keywords

offline toolbox · all-in-one toolkit · local-first desktop app · privacy-first tools · developer tools · utility app for Mac · utility app for Windows · image compressor · image converter · HEIC to JPG · background remover · PDF merge · PDF split · PDF compress · PDF to image · PDF editor · video converter · video compressor · screen recorder · audio converter · speech to text · Whisper · OCR · JSON formatter · Base64 · JWT decoder · timestamp converter · regex tester · UUID generator · hash generator · HTTP client · unit converter · currency converter · color picker · password generator · file encryption · TOTP · batch rename · duplicate file finder · clipboard manager · command palette · AI toolbox · bring your own API key · OpenAI · Claude · Gemini · MCP server · Wails · Go · open source · alternative to online tool websites
