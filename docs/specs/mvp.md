# OmniKit MVP 规格：第一个版本（98 个工具）

> 状态：草案，待确认。确认界面效果图（[docs/previews/index.html](../previews/index.html)）后再开始写代码。
> 工具来源：[tool-catalog.md](../tool-catalog.md) 中标 ★ 的 98 个工具。

## 1. 目标

- 发布 OmniKit 第一个可用版本：macOS（Apple 芯片 + Intel）和 Windows（x64）安装包。
- 包含 98 个工具，覆盖全部 14 个分类，每个分类都能拿得出手。
- 把"应用框架 + 7 种工具页面类型"做扎实，之后新增工具基本只需写处理逻辑和 manifest。

### 不在本版范围

- 社区插件接口、访达 / 资源管理器右键菜单、自动更新以外的分发渠道（Homebrew、winget 放到下一版）。
- 繁体中文、日文等其他语言。
- Windows ARM64 安装包（框架支持，但本版不单独测试发布）。

## 2. 应用框架

### 2.1 主窗口布局

- **左侧边栏**：搜索框、收藏、最近使用、14 个分类。可折叠为图标栏。
- **主区域**：首页显示收藏和最近使用的工具卡片；选中分类后显示该分类的工具卡片网格；打开工具后显示工具页面。
- **顶栏**：返回、工具名、收藏按钮、"关于此工具"说明。保持细窄，给工具页留出高度。
- **设计基准尺寸**：1280×720 窗口必须完整可用，不出现横向滚动；最小窗口 960×600。
- 浅色、深色主题，默认跟随系统。

### 2.2 搜索与命令面板

- 侧边栏搜索和全局命令面板共用同一套搜索：匹配中文名、英文名、拼音全拼、拼音首字母、关键词，例如 `json`、`格式化`、`gsh` 都能找到"JSON 格式化"。
- 全局快捷键默认 `⌥ Space`（macOS）/ `Alt+Space`（Windows），可在设置中修改。命令面板是一个悬浮小窗，回车直接打开工具。
- 排序：完全匹配 > 前缀匹配 > 最近使用 > 其他。

### 2.3 剪贴板识别

- 主窗口获得焦点、或打开命令面板时，读取剪贴板文本，识别类型并在顶部给出建议：JSON、时间戳、URL、Base64、JWT、颜色值、数学表达式。
- 只在本地识别，设置中可关闭。

### 2.4 设置

- 通用：语言（跟随系统 / 简体中文 / English）、主题、开机启动、全局快捷键、默认输出位置（原文件旁 / 指定文件夹）、同名文件处理（自动加后缀 / 覆盖前询问）。
- 隐私：剪贴板识别开关、剪贴板历史开关与保留时长、允许联网的工具列表（汇率等）。
- AI 网关：见 2.6。
- 本地模型：已下载模型列表、大小、删除；下载前显示模型许可证。
- 关于：版本、许可证、第三方组件声明。

### 2.5 任务队列

- 文件类工具共用一个任务队列：显示进度、可取消、失败可重试，处理完可"在访达 / 资源管理器中显示"。
- 并发数默认等于 CPU 核数的一半，视频任务单独限制为 1。

### 2.6 AI 网关

- 可添加多个服务商，每个选择协议：OpenAI 兼容 / Anthropic / Gemini，填写 Base URL、API Key、模型列表（可从接口拉取）。
- API Key 存系统钥匙串（macOS Keychain / Windows Credential Manager），不写入配置文件。
- 设置默认模型，每个 AI 工具可单独覆盖。
- "测试连接"按钮。未配置网关时，AI 分类显示引导页，不隐藏。

### 2.7 多语言

- 语言包 `frontend/src/i18n/locales/zh-CN.json` 与 `en.json`，代码中不写死文案。
- 工具 manifest 带中英文名称、描述、关键词，拼音由构建脚本生成。
- CI 检查两种语言的 key 完全一致。

### 2.8 工具注册（manifest）

每个工具一个 manifest，示例：

```json
{
  "id": "image.compress",
  "category": "image",
  "name": { "zh-CN": "图片压缩", "en": "Image Compressor" },
  "description": { "zh-CN": "压缩 JPG、PNG、WebP、AVIF，支持批量", "en": "Compress JPG, PNG, WebP and AVIF in batches" },
  "keywords": ["compress", "jpg", "png", "压缩", "减小体积"],
  "archetype": "file-batch",
  "accepts": ["image/*"],
  "runtime": "go",
  "network": false,
  "ai": false,
  "model": null
}
```

`runtime` 取值：`web`（纯前端实现，无需调用 Go）、`go`、`ffmpeg`、`model`、`system`（调用系统 API）、`ai`。

## 3. 工具页面类型（7 种）

| 类型 | 布局 | 例子 |
|---|---|---|
| **A 文本转换** `text-transform` | 左输入、右输出，中间或顶部一行参数；输入变化即时出结果；复制、下载、交换输入输出 | JSON 格式化、Base64、简繁转换 |
| **B 文件批处理** `file-batch` | 拖放区 → 文件列表（缩略图、大小）→ 右侧参数面板 → 开始；完成后显示前后大小对比 | 图片压缩、PDF 合并、视频压缩 |
| **C 生成器** `generator` | 参数面板 + 结果列表，一键复制，可"再生成" | 密码生成、UUID 生成 |
| **D 计算换算** `calculator` | 表单输入 + 实时结果，结果可复制；复杂计算附明细表 | 单位换算、房贷、个税 |
| **E 编辑器 / 查看器** `editor` | 全宽编辑区，带工具栏和侧边面板 | Markdown 编辑器、CSV 编辑器、截图标注、OFD 查看 |
| **F 系统工具** `system` | 自定义布局，常带全局快捷键或悬浮窗 | 截图、取色器、剪贴板历史、录屏 |
| **G AI 工具** `ai` | 输入区 + 模型选择 + 流式输出，可中止、重新生成、复制 | 翻译、润色、总结 |

## 4. 98 个工具与开发批次

批次按"先把框架和页面类型跑通，再上重依赖"排序。表中类型对应第 3 节。

### M0：应用框架（2 个）

| ID | 工具 | 类型 | 实现 |
|---|---|---|---|
| utilities.command-palette | 命令面板 | F | Go 全局快捷键 + 悬浮窗 |
| utilities.smart-clipboard | 剪贴板识别 | F | 前端识别规则 |

### M1：纯前端工具（38 个）— 验证 A / C / D 类型

| ID | 工具 | 类型 | 实现 |
|---|---|---|---|
| dev.json-format | JSON 格式化 | A | web |
| dev.json-convert | JSON ↔ YAML / TOML / XML / CSV | A | web |
| dev.xml-format | XML 格式化 | A | web |
| dev.sql-format | SQL 格式化 | A | web（sql-formatter） |
| dev.code-format | 代码格式化 | A | web（Prettier standalone） |
| dev.base64 | Base64 编解码 | A | web |
| dev.url | URL 编解码 | A | web |
| dev.jwt | JWT 解析 | A | web |
| dev.timestamp | 时间戳转换 | D | web |
| dev.regex | 正则测试 | A | web |
| dev.id-gen | UUID / ULID / NanoID 生成 | C | web |
| dev.hash | 哈希计算（文本） | A | web（WebCrypto + md5） |
| text.counter | 字数统计 | A | web |
| text.diff | 文本对比 | E | web |
| text.find-replace | 查找替换 | A | web |
| text.zh-convert | 简繁转换 | A | web（OpenCC 数据） |
| text.cjk-spacing | 中英文加空格 | A | web |
| text.markdown | Markdown 编辑器 | E | web |
| text.md-wechat | Markdown 转公众号格式 | E | web（输出带内联样式的 HTML，一键复制到公众号后台） |
| text.to-image | 文本转长图 | E | web（Canvas 渲染） |
| converters.length | 长度换算 | D | web |
| converters.temperature | 温度换算 | D | web |
| converters.currency | 汇率换算 | D | web（联网取汇率，可手动录入） |
| converters.timezone | 时区换算 | D | web |
| converters.lunar | 农历公历转换 | D | web |
| converters.cny-numerals | 大写金额 | D | web |
| converters.calculator | 科学计算器 | D | web |
| converters.mortgage | 房贷计算 | D | web |
| converters.income-tax | 个税计算 | D | web |
| office.workday | 工作日计算（含调休） | D | web（内置节假日数据，按年更新） |
| design.color-convert | 颜色转换 | D | web |
| design.contrast | 对比度检查 | D | web |
| design.icon-library | 图标库 | E | web（Lucide、Tabler 离线包） |
| data.quick-chart | 快速图表 | E | web |
| security.password-gen | 密码生成 | C | web（crypto.getRandomValues） |
| security.password-strength | 密码强度检测 | A | web（zxcvbn） |
| security.text-encrypt | 文本加解密 | A | web（WebCrypto AES-GCM） |
| security.totp | 两步验证码 | E | web 计算 + Go 钥匙串存密钥 |

> 说明："单位换算"中长度、温度两个是首批，其余单位共用同一个页面，开发成本几乎为零，可顺手一起上线，但不计入 98。

### M2：Go 文件处理（34 个）— 验证 B / E 类型和任务队列

| ID | 工具 | 类型 | 实现 |
|---|---|---|---|
| image.compress | 图片压缩 | B | Go + libvips |
| image.compress-target | 压缩到指定大小 | B | Go（二分查找质量参数） |
| image.convert | 图片格式转换（含 HEIC） | B | Go + libvips |
| image.resize | 调整尺寸 | B | Go + libvips |
| image.crop | 裁剪 | E | web 选区 + Go 导出 |
| image.watermark-text | 文字水印 | B | Go |
| image.annotate | 截图标注 | E | web（Canvas） |
| image.strip-exif | 去除 EXIF 与定位 | B | Go |
| image.app-icon | 应用图标生成 | B | Go（输出 icns / ico / 各尺寸 PNG / Contents.json） |
| pdf.merge | PDF 合并 | B | pdfcpu |
| pdf.split | PDF 拆分 | B | pdfcpu |
| pdf.compress | PDF 压缩 | B | pdfcpu + PDFium 图片重采样 |
| pdf.to-images | PDF 转图片 | B | PDFium |
| pdf.from-images | 图片转 PDF | B | pdfcpu |
| pdf.sign | PDF 签名 | E | PDFium 预览 + pdfcpu 写入 |
| pdf.redact | 涂黑遮盖 | E | PDFium 预览 + 真删除内容（不是加黑框） |
| file.batch-rename | 批量重命名 | B | Go，先预览后执行，可撤销 |
| file.duplicates | 重复文件查找 | B | Go（先比大小再比哈希），删除走回收站 |
| file.archive | 压缩 | B | Go（zip / tar.gz / 7z） |
| file.extract | 解压 | B | Go（zip / 7z / rar / tar / gz），防路径穿越 |
| file.checksum | 文件哈希校验 | B | Go |
| file.encoding | 文件编码转换 | B | Go |
| file.lan-transfer | 局域网互传 | F | Go（mDNS 发现 + HTTP 直传，手机扫码可下载） |
| office.merge-sheets | Excel / CSV 合并 | B | Go（excelize） |
| office.md-to-word | Markdown 转 Word | B | Go |
| office.invoice-layout | 发票合并打印 | B | PDFium + pdfcpu |
| office.invoice-reader | 电子发票信息提取 | B | Go（解析 OFD / XML / 发票二维码 / PDF 文本层），导出 Excel |
| office.ofd | OFD 查看与转 PDF | E | Go OFD 解析 + 渲染 |
| data.csv-editor | CSV 查看编辑 | E | Go 流式读取 + 虚拟滚动表格 |
| data.convert | 表格格式互转 | B | Go |
| data.sql | 本地 SQL 查询 | E | DuckDB |
| security.file-encrypt | 文件加解密 | B | Go（age 格式，兼容命令行 age） |
| dev.http-client | HTTP 请求调试 | E | Go 发请求（绕过 WebView 跨域限制） |
| text.dictionary | 英汉词典 | E | Go + ECDICT（首次使用下载） |

#### M2 实现与规格的差异（已决定）

- 图片处理不使用 libvips：纯 Go + `golang.org/x/image`，WebP / AVIF 编解码用 libwebp、libavif 的 WebAssembly 版本（wazero 运行，无 cgo、无动态库）。速度不够时再评估 libvips。
- HEIC 解码暂时只支持 macOS（调用系统 `sips`），Windows 后续实现。
- PDFium 以 WebAssembly 方式内嵌（go-pdfium），不分发原生库。
- `data.sql` 使用 SQLite（modernc.org/sqlite，纯 Go）代替 DuckDB；DuckDB 需要 cgo 且体积大，留到大数据场景再接入。
- `file.archive` 只输出 zip / tar.gz（没有可用的纯 Go 7z 写入库），不提供 zip 密码（ZipCrypto 不安全）。
- `pdf.redact` 对有涂黑区域的页面整页栅格化，保证内容真正删除，代价是这些页面的文字不可选。
- `.xls`（旧版 Excel）不支持，只支持 xlsx / xlsm / csv / tsv。

### M3：音视频与本地模型（10 个）

| ID | 工具 | 类型 | 实现 |
|---|---|---|---|
| audio.convert | 音频格式转换 | B | FFmpeg |
| audio.recorder | 录音机 | F | 系统录音 API |
| audio.speech-to-text | 语音转文字 | B | whisper.cpp（模型按需下载） |
| video.convert | 视频格式转换 | B | FFmpeg + 硬件编码 |
| video.compress | 视频压缩 | B | FFmpeg + 硬件编码 |
| video.extract-audio | 提取音频 | B | FFmpeg |
| video.subtitles | 生成字幕 | B | FFmpeg 抽音轨 + whisper.cpp，输出 SRT / VTT |
| video.screen-recorder | 屏幕录制 | F | ScreenCaptureKit / Windows.Graphics.Capture |
| image.ocr | 文字识别 OCR | B | macOS Vision / Windows.Media.Ocr |
| image.remove-bg | 抠图去背景 | B | ONNX Runtime + 可商用模型 |

#### M3 实现与规格的差异

- 录音机：用 WebView 的 MediaRecorder 录音，再用 FFmpeg 转成所选格式，不直接调用系统录音 API。
- 屏幕录制：用 FFmpeg 的 avfoundation（macOS）和 ddagrab / gdigrab（Windows）采集，不用 ScreenCaptureKit / Windows.Graphics.Capture。Windows 尚未实测。
- 语音识别：调用独立的 `whisper-cli` 程序，正式版随应用打包（需要 CI 构建）；开发时用系统安装的版本。
- 视频压缩的“目标大小”只做单遍编码，结果可能小于目标。
- 抠图：macOS 默认用 Vision 前景蒙版；Windows 和 macOS 可选用 ONNX Runtime Web 跑 rembg 模型（IS-Net / U²-Net-p）。已决定保留：权重由原作者按 Apache-2.0 发布，只在用户点击后下载、不随应用分发，下载界面写明训练数据（DIS5K / DUTS）另有条款。不换 BiRefNet：它同样用 DIS5K 训练，且体积大得多，在 WASM 上太慢；以后改用原生 ONNX Runtime（可用 GPU）时再考虑作为高质量选项。
- FFmpeg 正式版内置 LGPL 构建，打包流程放到发布阶段。

### M4：系统集成（5 个）

| ID | 工具 | 类型 | 实现 |
|---|---|---|---|
| utilities.clipboard-history | 剪贴板历史 | F | Go 监听剪贴板，SQLite 存储，可加密 |
| utilities.screenshot | 截图 | F | 系统截图 API + 标注（复用 image.annotate） |
| utilities.wifi-passwords | 查看已保存 Wi-Fi 密码 | F | macOS 钥匙串（需用户授权）/ Windows netsh |
| utilities.device-test | 摄像头麦克风测试 | F | WebView 媒体 API |
| design.color-picker | 屏幕取色器 | F | 系统取色 API，全局快捷键 |
| （M0 的命令面板、剪贴板识别在此完善全局快捷键与悬浮窗） | | | |

#### M4 实现说明

- 公共层 `internal/desktop`：全局快捷键（设置 → 快捷键与后台，可录制，注册失败会显示原因）、菜单栏/托盘图标、悬浮窗（`/#/float/<name>`）、单实例。
- 关闭主窗口后默认继续在后台运行（可关闭），从菜单栏图标退出。默认只设置命令面板快捷键 ⌥Space / Alt+Space，其他快捷键由用户设置。
- 命令面板悬浮窗：剪贴板内容能识别时，把对应工具排在最前（⌘↵ / Ctrl+↵ 直接打开）。
- 剪贴板历史：默认关闭；SQLite（无 CHECK 约束）存储，默认用钥匙串派生的密钥加密；跳过密码管理器标记的内容；开启时不记录已在剪贴板里的内容。选中条目只复制回剪贴板，不自动粘贴（自动粘贴需要 macOS 辅助功能权限）。
- 截图：macOS 用系统 `screencapture`（需要屏幕录制权限）；Windows 用 GDI 截全屏，再在悬浮窗里框选。标注复用 image.annotate，另加裁剪；可钉在屏幕上（一次一张）。OCR 交接目前是复制图片后打开 OCR 工具，再由用户粘贴。
- 取色：macOS 用 NSColorSampler（不需要屏幕录制权限）；Windows 用截屏加放大镜悬浮窗。快捷键取色后自动复制 HEX。
- Wi-Fi 密码：macOS 用 networksetup / security（每个网络单独弹出管理员验证）；Windows 用 WLAN API，取不到明文时退回 netsh（可能需要管理员权限）。
- Windows 上的截图、取色、剪贴板、Wi-Fi 代码只做了编译和单元测试，尚未在 Windows 上运行。

### M5：AI（9 个）

| ID | 工具 | 类型 | 实现 |
|---|---|---|---|
| ai.chat | AI 对话 | G | 网关适配层，流式输出 |
| ai.translate | 翻译 | G | |
| ai.selection-translate | 划词翻译 | F + G | 全局快捷键读取选中文本，悬浮窗显示 |
| ai.polish | 润色 | G | |
| ai.summarize | 总结 | G | 支持拖入文件（复用本地文本提取） |
| ai.extract-json | 结构化提取 | G | 用户给字段或 JSON Schema |
| ai.chat-files | 文档问答 | G | 本地索引（SQLite + 向量），只把命中片段发给网关 |
| ai.ask-screen | 截图问答 | F + G | 复用截图，发给支持图像的模型 |
| ai.custom-tools | 自定义 AI 工具 | G | 提示词模板 + 变量 → 生成 manifest，出现在命令面板 |

#### M5 实现说明

- 网关 `internal/ai`：支持 OpenAI 兼容（chat/completions）、Anthropic（/v1/messages）、Gemini（v1beta）三种协议，流式输出、取消、JSON 模式、图片输入、向量（OpenAI / Gemini）、拉取模型列表、每个服务商单独代理（http / https / socks5）。错误统一成 `AI_*` 代码，前端显示中英文说明。
- 设置 → AI：服务商预设（OpenAI、Claude、Gemini、DeepSeek、OpenRouter、通义、Kimi、智谱、Ollama、LM Studio、自定义），默认模型和每个工具单独的模型。API Key 只存在系统钥匙串（securestore），不写进设置文件，也不回传前端；本机地址（localhost、*.local）不需要 Key。
- 文本提取 `internal/textextract`：总结、结构化提取、文档问答共用，支持 txt/md/pdf/docx/pptx/xlsx/html/epub/odt/odp/rtf，带压缩包炸弹保护。
- 文档问答：SQLite FTS5（无 CHECK 约束；中文按字切分、按二元组查询）做关键词检索；服务商支持向量时再和余弦相似度混合排序。只把命中片段发给网关。
- 自定义 AI 工具：提示词模板 + 变量，保存在设置里，出现在搜索和命令面板中，可导入导出。
- 划词翻译：macOS 先用辅助功能读取选中文本，读不到时模拟 ⌘C 再恢复原剪贴板；Windows 模拟 Ctrl+C。结果显示在悬浮窗，可钉住。截图问答复用 M4 的截图框选。
- 局限：没有用真实 API Key 测过，测试都用模拟服务器；macOS 辅助功能 / 模拟复制 / 截图问答没有真机跑过；Windows 只做了编译检查。模拟复制可能会被剪贴板历史记录一次；⌘C 的键码按 QWERTY 布局；翻译悬浮窗显示在屏幕中央而不是选区旁；对话里的图片直接存在会话 JSON 里；文档索引进度靠轮询。

### 数量核对

| 批次 | 数量 |
|---|---|
| M0 | 2（命令面板、剪贴板识别） |
| M1 | 38 |
| M2 | 34 |
| M3 | 10 |
| M4 | 5 |
| M5 | 9 |
| **合计** | **98** |

## 5. 验收标准（每个工具）

1. 断网状态下可用（标了 `network` 或 `ai` 的除外，且断网时给出明确提示）。
2. 中英文界面文案完整，切换语言后无残留。
3. 1280×720 窗口、浅色和深色主题下布局正常。
4. 核心转换逻辑有单元测试，包含至少一个边界输入（空输入、超大文件、非法格式）。
5. 文件类工具：默认不覆盖原文件；输出位置遵循设置；处理失败给出可读的原因。
6. 解压、PDF、图片等解析外部文件的工具，对恶意文件有防护（路径穿越、超大解压比、超大像素）。

## 6. 发布要求

- 0.1.0 一次发布全部 98 个工具，标记为预发布（pre-release）。流程见 [docs/dev/releasing.md](../dev/releasing.md)。
- macOS：通用版 .dmg（Apple 芯片 + Intel，macOS 12+）。默认临时签名（ad-hoc），用户首次打开需在“隐私与安全性”里点“仍要打开”；仓库配置 Developer ID 后工作流自动签名并公证。
- Windows：x64 安装包（按用户安装，不需要管理员权限）和免安装 .zip。**不购买代码签名证书**，首次运行会有 SmartScreen 提示，发布说明里写清楚“更多信息 → 仍要运行”。
- GitHub Actions 构建并附带构建证明（artifact attestation），发布页提供 SHA-256。
- 每个版本附带自动生成的 `THIRD_PARTY_NOTICES.txt`；FFmpeg（LGPL）等内置程序的源码包作为 Release 附件。
- 安装包体积目标：不含本地模型时 macOS < 120 MB、Windows < 100 MB（FFmpeg 约占一半）。

## 7. 待确认问题

1. ~~发布节奏~~：已决定 0.1.0 一次发布 98 个工具。
2. 命令面板默认快捷键 `⌥ Space` 可能和输入法或 Raycast / Alfred 冲突，是否改用 `⌥ ⌘ Space`？（目前保持 `⌥ Space`，冲突时设置页会显示注册失败，用户可改。）
3. ~~Windows 代码签名证书~~：已决定不购买。
4. ~~前端框架~~：已用 Vue 3 + Vite。
5. 是否申请 Apple Developer ID（每年 99 美元）做签名和公证？不申请时 macOS 用户首次打开要多一步。
