# Changelog

All notable changes to OmniKit. Versions follow [Semantic Versioning](https://semver.org/); until 1.0, minor versions may change behavior.

## [0.2.1] - 2026-12-27

### 本次改进

- **天气** 支持用中文、拼音和英文查找本地城市。更多地点可联网搜索。天气使用城市当地时间，断网时能查看标记过的缓存或重试。切换城市后，旧结果不会覆盖当前城市。
- **搜索与剪贴板** 本地搜索结果先显示。改进了大段 JSON 的识别、向 AI 对话传入内容的稳定性，以及剪贴板历史超过 500 条时的翻页和选中状态。
- **表格与文件** CSV 编辑时离开会提示保留修改，Shift 跨页多选覆盖中间行。合并表格按列名对齐，列名有歧义或指定工作表缺失时会明确报错。数据转换保留重名列里的值。
- **开发工具** 日志按当前筛选条件导出，保留 JSONL 长整数。修复了时间戳零值和微秒、纳秒模式的“现在”。HTTP 请求失败后清除旧结果，打开慢或读取失败时保护已编辑的内容。
- **任务与快捷键** 关闭编辑窗口前保护草稿，笔记与日历通过系统保存窗口导出。通知未授权时说明提醒方式。快捷键冲突和注册失败会显示实际状态。日历导入会跳过已取消的事件，已有日程不会被自动删除。

### Improvements

- **Weather** Find cities locally using Chinese names, pinyin or English. Search online for more places, see city-local times and retry unavailable forecasts. Late results can no longer replace a new selection.
- **Search and clipboard** Local matches appear first. Improved detection of large JSON input, chat handoff and clipboard history paging past 500 records.
- **Spreadsheets** Unsaved CSV edits are protected on navigation. Range selections span unloaded rows. Workbook merges align headers, conversions retain duplicate fields and missing sheets are reported.
- **Developer tools** Log exports respect the latest filter and preserve long JSONL integers. Timestamp conversion handles epoch zero and subsecond units. Failed HTTP requests clear stale responses and a slow history load preserves current edits.
- **Workspace** Added protection for unsaved drafts, feedback on unavailable notifications and shortcut registration, and handling of canceled calendar events on import. Note and calendar exports use the system save dialog.

City index adapted from [GeoNames](https://www.geonames.org/) under [CC BY 4.0](https://creativecommons.org/licenses/by/4.0/). Weather and online city lookup are provided by [Open-Meteo](https://open-meteo.com/).

## [0.2.0] - 2026-12-26

### 工作台与本地工具

- 新增 Apple 芯片专用安装包。主程序、FFmpeg 和离线语音识别都以 ARM64 原生运行。Apple 芯片设备会跳过仅支持 Intel 的外部媒体程序。Intel Mac 请下载通用版。
- 个人工作台整合任务、日历、笔记和工具搜索。使用 ⌘K 或 Ctrl+K 搜索，直接粘贴内容，或拖入两个文件夹开始核对。
- 工具中心新增 13 项，共 111 个内置入口。支持文件夹、环境变量、表格、名单和图片对比。可逐字段采纳 JSON 变化并撤销，原文件不会自动改写。
- 新增表格清洗、批量文本整理、JSON 查询、日志分析、Cron 预览、IPv4 子网计算、字符转义和二维码。环境变量默认遮蔽，复制或导出的报告不包含变量值。
- 受支持的本地编辑器可在当前窗口保留最多 5 个标签，关闭后短时可撤销。支持中英文、系统浅深色、四种主题色和可定制快捷启动。
- 新增更新检查、诊断导出和可选的登录时启动。工作台可连接用户配置的本地 AI 客户端和网关，联网服务依各自设置启用。

### Added

- **Native Apple silicon build.** The arm64 image contains native builds of OmniKit, FFmpeg and whisper-cli. Apple silicon Macs skip Intel-only media executables. The universal image remains available for Intel Macs.
- **Personal workspace.** Search tools, notes and tasks with ⌘K or Ctrl+K. Customize quick launch and appearance, manage tasks and calendar events, and keep up to five supported editors open in memory.
- **Local comparisons.** Compare folders, environment variables, tables, lists and images. Review and apply JSON changes one field at a time, undo edits and save results separately. Environment comparison reports exclude variable values.
- **Data and developer tools.** Clean spreadsheets, mask columns, process text batches, query JSON, filter logs, preview cron schedules, calculate IPv4 subnets, escape text and handle QR codes. The tool library now has 111 entries.
- **Update check.** Once a day OmniKit asks GitHub whether a newer version exists and shows it in the sidebar, the tray menu and Settings → About, with the release notes and a link to the download page. You can skip a version, check by hand, or turn the automatic check off under Settings → Privacy. Nothing is downloaded or installed automatically.
- **Log file and diagnostics.** The app keeps a log in its data folder (`logs/omnikit.log`, up to about 15 MB). Logs record tool ids, file types and sizes, durations and errors, but never file names, paths, contents, clipboard text, AI prompts or keys. Settings → About can export a diagnostics zip (system and component information, settings without personal details, logs) to attach to a bug report, open the log folder, or open a pre-filled bug report.
- **Launch at login** (Settings → Shortcuts & background). OmniKit starts in the menu bar / tray without opening its window, so shortcuts and clipboard history work right away. Off by default; requires "keep running in the background".

### Changed

- The sidebar and the settings tab list are narrower, leaving more room for tools.

## [0.1.0] - 2026-12-05

The first public preview: 98 tools that run on your computer, in Chinese and English, for macOS 12+ (Apple silicon and Intel) and Windows 10/11 (x64).

### Tools

- **Image** (11): convert, compress, compress to a target size, resize, crop, text watermark, annotate, remove EXIF, OCR (system engine), background removal (on-device model), app icon generator.
- **PDF** (7): merge, split, compress, PDF to images, images to PDF, sign, redact.
- **Audio and video** (8): audio convert, voice recorder, offline speech to text (whisper.cpp), video convert, compress, extract audio, screen recorder, subtitles.
- **File** (7): archive, extract, batch rename, checksums, duplicate finder, text encoding converter, LAN file transfer.
- **Text** (9): counter, diff, find and replace, Markdown preview, Markdown for WeChat, text to image, Simplified/Traditional Chinese, CJK spacing, dictionary.
- **Developer** (13): JSON format and convert, XML, SQL and code formatters, Base64, URL, hashes, JWT, regex, timestamps, ID generator, HTTP client.
- **Office** (6): invoice reader and layout, OFD viewer, Markdown to Word, merge spreadsheets, workday calculator.
- **Converters** (9): calculator, currency, length, temperature, time zones, lunar calendar, mortgage, income tax, Chinese numerals.
- **Design** (4): screen color picker, color converter, contrast checker, icon library.
- **Data** (4): CSV editor, data converter, SQL on files, quick charts.
- **Security** (5): password generator and strength check, text and file encryption, TOTP.
- **Utilities** (6): command palette (⌥Space / Alt+Space), smart clipboard, clipboard history (off by default, encrypted), screenshot with annotation and pinning, saved Wi-Fi passwords, camera and microphone test.
- **AI** (9), using your own provider (OpenAI, Anthropic, Gemini or any OpenAI-compatible service, including Ollama and LM Studio on your computer): chat, translate, selection translate, polish, summarize, extract to JSON, chat with files (local index), ask about the screen, custom AI tools.

### Notes

- Your files are processed on your computer. Only a few tools use the network, and only when you use them: AI tools (to your own provider), currency rates, the HTTP client, LAN transfer and model downloads. API keys are kept in the system keychain.
- FFmpeg (LGPL build) and whisper-cli are bundled as separate programs. Models for speech to text and background removal are downloaded when you first use them.
- The macOS app is not notarized and the Windows installer is not code-signed yet, so each system shows a warning the first time. See the install notes in the release.
