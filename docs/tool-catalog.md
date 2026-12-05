# OmniKit 工具清单（草案 v2）

> - **全部本地处理，没有服务端。** 除"AI"分类外，所有工具都不依赖 AI 网关；需要模型的（OCR、抠图、语音识别等）用系统能力或随应用下载的本地模型。
> - **"AI"是单独分类**：只有它需要用户接入自己的 AI 网关（OpenAI / Claude / Gemini 兼容接口）。不接网关时整个分类隐藏或置灰，其他工具完全可用。
> - 每个工具写成 `中文名 · English Name`，两种名称都参与搜索。
> - `★` 为建议首批（MVP）实现。`(本地模型)` 表示需要额外下载离线模型。`(联网)` 表示需要访问公开数据，可在设置里关闭。

## 技术方案（参考 magpie）

| 层 | 选择 | 说明 |
|---|---|---|
| 桌面壳 | Go + Wails v3 | 与 magpie 一致，macOS / Windows 分发，系统 WebView 渲染 |
| 界面 | 内嵌 Web 前端 | 工具页统一布局：输入区 → 参数 → 输出区，支持拖拽文件、批量处理、处理队列 |
| 工具注册 | 每个工具一个 manifest：id、分类、中英文名称和描述、关键词、输入输出类型、是否需要 AI | 用于搜索、收藏、最近使用，后续可开放社区插件 |
| 重处理 | Go 原生库优先；音视频调用内置 ffmpeg；PDF 用 pdfcpu 编辑、PDFium 渲染（不用 AGPL 的 MuPDF，见 docs/licensing.md）；OCR 用 macOS Vision 和 Windows.Media.Ocr；本地模型用 ONNX Runtime 按需下载 | 文件不出本机 |
| AI 网关 | 本地适配层统一 OpenAI / Anthropic / Gemini 三种协议，支持多 provider、按工具选模型；密钥存系统钥匙串 | 可直接填 magpie 等本地网关地址 |
| 入口 | 主窗口 + 全局快捷键命令面板 + 剪贴板识别推荐 + 系统右键菜单（Finder 快速操作 / Windows 资源管理器右键） | |

## 多语言（原生中英文）

- **界面语言**：首发支持简体中文和英文，默认跟随系统，可在设置里手动切换，切换后立即生效、无需重启。
- **文案管理**：所有文案放进语言包（如 `locales/zh-CN.json`、`locales/en.json`），代码里不写死文案；工具 manifest 同时带中英文名称、描述和关键词。CI 检查两种语言的 key 是否齐全。
- **搜索**：中文名、英文名、拼音全拼和首字母都能搜到，例如输入 `json`、`格式化`、`gsh` 都能找到"JSON 格式化"。
- **本地化差异**：按语言调整默认值，例如数字和日期格式、单位制（公制 / 英制）、中文环境默认开启农历和节假日。只对中文有意义的工具（拼音、简繁、大写金额、OFD 等）在英文界面依然可用，但排序靠后。
- **AI 工具**：输出语言默认跟随界面语言，可单独设置。
- **后续语言**：留好结构，繁体中文、日文等由社区贡献语言包。

---

## 1. 图片 · Image

- ★ 图片压缩 · Image Compressor
- ★ 压缩到指定大小 · Compress to Target Size（如报名照片限 200 KB）
- ★ 格式转换 · Image Converter
- HEIC 转 JPG · HEIC to JPG
- WebP / AVIF 转换 · WebP & AVIF Converter
- ★ 调整尺寸 · Resize Image
- 批量调整尺寸 · Batch Resize
- ★ 裁剪 · Crop Image
- 社交平台尺寸裁剪 · Social Media Crop
- 补白成正方形 · Pad to Square
- 裁掉透明边 · Trim Transparent Edges
- 旋转与翻转 · Rotate & Flip
- 自动纠正方向 · Auto Orient
- 修改 DPI · Change DPI
- 色彩空间转换 · Color Space Converter（sRGB / Display P3 / CMYK）
- ★ 文字水印 · Text Watermark
- 图片水印 · Logo Watermark
- 平铺水印 · Tiled Watermark
- 图片拼接 · Image Stitcher
- 拼图模板 · Collage Maker
- 长图切割 · Long Image Splitter
- 九宫格切图 · Grid Splitter
- 按参考线切图 · Image Slicer
- ★ 截图标注 · Screenshot Annotator
- 马赛克与模糊 · Pixelate & Blur
- 自动人脸打码 · Auto Face Blur (本地模型)
- 截图美化 · Screenshot Beautifier（圆角、阴影、渐变背景）
- 边框与留白 · Border & Padding
- 亮度对比度饱和度 · Brightness / Contrast / Saturation
- 色阶与曲线 · Levels & Curves
- 直方图 · Histogram
- 滤镜 · Photo Filters
- 锐化 · Sharpen
- 降噪 · Denoise
- 黑白与二值化 · Grayscale & Threshold
- 反色 · Invert Colors
- 颜色替换 · Color Replace
- 图片对比 · Image Diff
- 相似图片查找 · Similar Image Finder
- ★ 去除 EXIF 与定位 · Strip EXIF & GPS
- EXIF 查看与编辑 · EXIF Viewer & Editor
- 修改拍摄时间 · Edit Photo Date
- 批量图片信息 · Batch Image Info
- 图片转 Base64 · Image to Base64
- Base64 转图片 · Base64 to Image
- ★ 应用图标生成 · App Icon Generator（iOS / Android / macOS / Windows 全套）
- Favicon 生成 · Favicon Generator
- ICO / ICNS 转换 · ICO & ICNS Converter
- 点九图生成 · 9-Patch Generator
- 雪碧图生成 · Sprite Sheet Generator
- SVG 压缩 · SVG Optimizer
- SVG 转 PNG · SVG to PNG
- 位图转 SVG · Image Tracer
- GIF 制作 · GIF Maker
- GIF 拆帧 · GIF Frame Extractor
- GIF 压缩 · GIF Compressor
- GIF 调速与倒放 · GIF Speed & Reverse
- 动图格式转换 · Animated Image Converter（GIF / APNG / 动态 WebP）
- 实况照片提取视频 · Live Photo to Video
- 证件照 · ID Photo Maker（换底色、标准尺寸、排版打印）
- 字符画 · Image to ASCII Art
- 像素画 · Pixel Art Converter
- ★ 文字识别 OCR · Image OCR（系统 OCR）
- ★ 抠图去背景 · Background Remover (本地模型)
- 图片放大 · Image Upscaler (本地模型)
- 局部消除 · Object Eraser (本地模型)
- 老照片修复 · Photo Restoration (本地模型)

## 2. PDF

- ★ PDF 合并 · Merge PDF
- ★ PDF 拆分 · Split PDF
- ★ PDF 压缩 · Compress PDF
- 提取页面 · Extract Pages
- 删除页面 · Delete Pages
- 页面排序 · Reorder Pages
- 旋转页面 · Rotate Pages
- 插入空白页 · Insert Blank Pages
- 插入其他 PDF · Insert PDF Pages
- ★ PDF 转图片 · PDF to Images
- ★ 图片转 PDF · Images to PDF
- PDF 转 Word · PDF to Word
- PDF 转 Excel · PDF to Excel（表格提取）
- PDF 转 PPT · PDF to PowerPoint
- Office 转 PDF · Office to PDF（调用本机 Office / LibreOffice）
- PDF 转纯文本 · PDF to Text
- PDF 转 Markdown · PDF to Markdown
- Markdown 转 PDF · Markdown to PDF
- 网页转 PDF · HTML to PDF
- 文本转 PDF · TXT to PDF
- ePub 与 PDF 互转 · ePub ↔ PDF
- PDF 加密 · Protect PDF
- PDF 解密 · Unlock PDF（已知密码）
- 移除权限限制 · Remove PDF Restrictions（已知权限密码）
- PDF 加水印 · Watermark PDF
- 添加页码 · Add Page Numbers
- 页眉页脚 · Header & Footer
- ★ PDF 签名 · Sign PDF
- 骑缝章 · Cross-page Seal
- ★ 涂黑遮盖 · Redact PDF
- PDF 表单填写 · Fill PDF Form
- 表单扁平化 · Flatten PDF
- 元数据编辑 · PDF Metadata Editor
- 提取图片 · Extract Images from PDF
- 提取批注与高亮 · Extract Annotations
- 删除批注 · Remove Annotations
- 字体信息 · PDF Font Info
- 扫描件转可搜索 PDF · OCR PDF
- PDF 对比 · Compare PDF
- 裁边 · Crop PDF Margins
- 调整页面尺寸 · Resize PDF Pages（统一为 A4 等）
- 双页拆单页 · Split Double Pages
- 多页合一 · N-up PDF
- 小册子拼版 · Booklet Imposition
- 书签与目录生成 · Bookmarks & TOC
- 灰度化 · Grayscale PDF
- 反色夜间版 · Dark Mode PDF
- 修复损坏 PDF · Repair PDF
- 转 PDF/A 归档格式 · Convert to PDF/A
- PDF 阅读器 · PDF Viewer

## 3. 文件 · File

- ★ 批量重命名 · Batch Rename（序号、正则、替换、日期、大小写）
- 批量改扩展名 · Change Extensions
- ★ 重复文件查找 · Duplicate Finder
- 磁盘占用可视化 · Disk Usage Map
- 大文件查找 · Large File Finder
- ★ 压缩 · Create Archive（zip / 7z / tar.gz）
- ★ 解压 · Extract Archive（zip / 7z / rar / tar / gz）
- 加密压缩 · Encrypted Archive
- 分卷压缩 · Split Archive
- 文件切割与合并 · File Splitter & Joiner
- ★ 文件哈希校验 · File Checksum（MD5 / SHA / CRC32）
- 文件对比 · File Compare
- 目录对比 · Folder Compare
- 文件夹同步 · Folder Sync
- 目录树导出 · Directory Tree Export
- 文件清单导出 Excel · File List to Excel
- 按列表批量建文件夹 · Create Folders from List
- 空文件夹清理 · Empty Folder Cleaner
- 按类型整理 · Organize by Type
- 照片按日期归档 · Organize Photos by Date
- 下载文件夹自动清理 · Downloads Cleaner
- 文件夹监控自动处理 · Folder Watcher（新文件自动压缩、转换、移动）
- 规则批量复制移动 · Rule-based Copy & Move
- 文件时间戳修改 · Edit Timestamps
- 文件属性批量修改 · Edit File Attributes（只读、隐藏）
- 文件类型识别 · File Type Detector
- 文件统计 · File Statistics（数量、类型分布、大小）
- ★ 文件编码转换 · Encoding Converter（GBK ↔ UTF-8，批量）
- 换行符转换 · Line Ending Converter
- 跨平台文件名修复 · Filename Fixer（非法字符、超长路径）
- 符号链接创建 · Symlink Creator
- 大文本文件查看器 · Large File Viewer
- 十六进制查看器 · Hex Viewer
- 文件头尾查看 · Head & Tail Viewer
- 文件快速预览 · Quick Look
- Office 文档元数据清理 · Office Metadata Cleaner
- ★ 局域网互传 · LAN Transfer（同网段直连）
- 局域网扫码下载 · LAN Share via QR
- 批量格式转换中心 · Batch Converter

## 4. 音频 · Audio

- ★ 音频格式转换 · Audio Converter（MP3 / WAV / FLAC / AAC / OGG / M4A）
- 音频剪辑 · Audio Trimmer
- 音频合并 · Audio Joiner
- 按静音自动切分 · Split by Silence
- 去除静音 · Remove Silence
- 淡入淡出 · Fade In & Out
- 音量标准化 · Normalize Volume
- 音量增益 · Volume Booster
- 降噪 · Noise Reduction
- 变速 · Change Speed
- 变调 · Change Pitch
- 倒放 · Reverse Audio
- 混音 · Audio Mixer（多轨叠加）
- 声道转换 · Channel Converter
- 采样率转换 · Sample Rate Converter
- 码率压缩 · Bitrate Compressor
- 铃声制作 · Ringtone Maker（iPhone m4r）
- CUE 分轨 · CUE Splitter
- ★ 录音机 · Voice Recorder
- 系统声音录制 · System Audio Recorder
- 波形与频谱 · Waveform & Spectrogram
- 音频信息 · Audio Info
- ID3 标签编辑 · Tag Editor
- 封面编辑 · Cover Art Editor
- 歌词时间轴编辑 · LRC Lyrics Editor
- BPM 检测 · BPM Detector
- 调性检测 · Key Detector
- 节拍器 · Metronome
- 调音器 · Tuner
- 音调发生器 · Tone Generator
- 音频对比 · Audio Compare
- ★ 语音转文字 · Speech to Text (本地模型，Whisper)
- 文字转语音 · Text to Speech（系统语音）
- 人声伴奏分离 · Vocal Remover (本地模型)

## 5. 视频 · Video

- ★ 视频格式转换 · Video Converter（MP4 / MOV / MKV / WebM / AVI）
- ★ 视频压缩 · Video Compressor
- ★ 提取音频 · Extract Audio
- 时间裁剪 · Trim Video
- 画面裁切 · Crop Video
- 视频拼接 · Merge Videos
- 旋转与镜像 · Rotate & Flip Video
- 调整分辨率 · Resize Video
- 调整帧率 · Change Frame Rate
- 变速 · Video Speed
- 倒放 · Reverse Video
- 横竖屏转换 · Aspect Ratio Converter（模糊背景填充）
- 去黑边 · Remove Black Bars
- 视频加水印 · Watermark Video
- 区域去水印 · Delogo
- 静音与替换音轨 · Mute & Replace Audio
- 视频转 GIF · Video to GIF
- 截帧 · Video Snapshot
- 导出图片序列 · Video to Frames
- 图片序列转视频 · Frames to Video
- 缩略图网格 · Contact Sheet
- 设置封面 · Set Video Cover
- 画中画 · Picture in Picture
- 多宫格拼屏 · Video Grid
- 防抖 · Stabilize Video
- 视频降噪 · Video Denoise
- 视频调色 · Color Grading
- 视频信息 · Video Info
- M3U8 / TS 合并 · M3U8 & TS Merger（本地文件）
- ★ 屏幕录制 · Screen Recorder
- 摄像头录制 · Webcam Recorder
- ★ 生成字幕 · Auto Subtitles (本地模型，Whisper)
- 烧录字幕 · Burn Subtitles
- 提取内嵌字幕 · Extract Subtitles
- 字幕格式转换 · Subtitle Converter（SRT / VTT / ASS）
- 字幕时间轴平移 · Subtitle Shifter
- 双语字幕合并 · Merge Bilingual Subtitles

## 6. 文本 · Text

- ★ 字数统计 · Word Counter
- ★ 文本对比 · Text Diff
- ★ 查找替换 · Find & Replace（支持正则）
- 多文件批量替换 · Batch Find & Replace
- 大小写转换 · Case Converter
- ★ 简繁转换 · Simplified ↔ Traditional
- 全角半角转换 · Full-width ↔ Half-width
- 汉字转拼音 · Chinese to Pinyin
- 拼音首字母 · Pinyin Initials
- ★ 中英文加空格 · CJK Spacing
- 标点中英转换 · Punctuation Converter
- 引号统一 · Quote Normalizer
- 去重行 · Remove Duplicate Lines
- 行排序 · Sort Lines
- 打乱行 · Shuffle Lines
- 去空行 · Remove Empty Lines
- 去首尾空格 · Trim Whitespace
- 去除不可见字符 · Remove Invisible Characters
- 合并多行 · Join Lines
- 按分隔符拆分 · Split Text
- 行列转换 · Transpose Text
- 行前后缀 · Add Prefix & Suffix
- 行号添加与去除 · Line Numbers
- 缩进转换 · Tabs ↔ Spaces
- 固定宽度换行 · Word Wrap
- 文本对齐成表 · Align Columns
- 提取信息 · Text Extractor（邮箱、手机号、链接、IP、数字）
- 文本模板填充 · Template Filler
- 长文分章 · Chapter Splitter
- 按大小拆分文本 · Split by Size
- 多文本合并 · Merge Text Files
- 反转文本 · Reverse Text
- ★ Markdown 编辑器 · Markdown Editor
- Markdown 与 HTML 互转 · Markdown ↔ HTML
- ★ Markdown 转公众号格式 · Markdown to WeChat Article
- Markdown 表格生成 · Markdown Table Generator
- HTML 去标签 · Strip HTML Tags
- 纯文本粘贴 · Paste as Plain Text
- ★ 文本转长图 · Text to Image
- 词频统计 · Word Frequency
- 词云 · Word Cloud
- 中文分词 · Chinese Word Segmentation
- 关键词密度 · Keyword Density
- 阅读难度 · Readability Score
- 段落相似度 · Similarity Checker
- 敏感词检测 · Sensitive Word Checker（本地词库）
- ★ 英汉词典 · English-Chinese Dictionary（离线词库）
- 汉字字典 · Chinese Character Dictionary（笔画、部首、读音）
- 成语词典 · Idiom Dictionary
- Unicode 字符查看 · Unicode Inspector
- 特殊符号 · Symbol Picker
- Emoji 选择器 · Emoji Picker
- 摩斯电码 · Morse Code
- 凯撒与趣味编码 · Fun Ciphers
- 随机文本 · Lorem Ipsum Generator

## 7. 开发 · Developer

### 格式与转换

- ★ JSON 格式化 · JSON Formatter
- JSON 编辑器 · JSON Editor（树形）
- ★ JSON 互转 · JSON ↔ YAML / TOML / XML / CSV
- JSON 转 Excel · JSON to Excel
- JSON5 / JSONC 转标准 JSON · JSON5 to JSON
- JSON 转类型定义 · JSON to Types（TypeScript / Go / Java / Python / Rust / Swift / Kotlin）
- JSON Schema 生成与校验 · JSON Schema
- JSONPath / jq 查询 · JSON Query
- JSON 对比 · JSON Diff
- YAML 校验 · YAML Validator
- YAML 与 Properties 互转 · YAML ↔ Properties
- .env 与 INI 转 JSON · ENV & INI to JSON
- ★ XML 格式化 · XML Formatter
- XPath 测试 · XPath Tester
- ★ SQL 格式化 · SQL Formatter
- CSV 转 SQL INSERT · CSV to SQL
- GraphQL 格式化 · GraphQL Formatter
- Protobuf 解码 · Protobuf Decoder
- MessagePack 解码 · MessagePack Decoder
- ★ 代码格式化 · Code Formatter（JS / TS / CSS / HTML 等）
- 代码压缩 · Minifier（JS / CSS / HTML）
- HTML 转 JSX · HTML to JSX
- SVG 转组件 · SVG to React / Vue Component
- Markdown 表格与 CSV 互转 · Markdown Table ↔ CSV

### 编码与解码

- ★ Base64 编解码 · Base64
- Base32 / Base58 / Base62 · BaseN Encoder
- ★ URL 编解码 · URL Encoder
- URL 解析 · URL Parser
- 查询字符串与 JSON 互转 · Query String ↔ JSON
- HTML 实体转义 · HTML Entities
- 字符串转义 · String Escaper（JSON / Java / C / SQL）
- Unicode / Hex 编解码 · Unicode & Hex
- 字节长度计算 · Byte Counter（UTF-8 / UTF-16）
- Gzip / Brotli / Zstd · Compression Codec
- 十六进制转储 · Hex Dump
- ★ JWT 解析 · JWT Decoder

### 生成与计算

- ★ 时间戳转换 · Timestamp Converter
- ISO 8601 与时长解析 · Date & Duration Parser
- Cron 表达式 · Cron Builder
- ★ 正则测试 · Regex Tester（含常用正则库）
- 正则可视化 · Regex Visualizer
- ★ UUID / ULID / NanoID 生成 · ID Generator
- 雪花 ID 解析 · Snowflake ID Parser
- ★ 哈希计算 · Hash Generator（MD5 / SHA / HMAC）
- 进制转换 · Number Base Converter
- 位运算计算器 · Bitwise Calculator
- 语义化版本比较 · SemVer Compare
- Chmod 计算 · Chmod Calculator
- Mock 数据生成 · Mock Data Generator（姓名、地址、手机号、身份证）
- 二维码生成 · QR Code Generator
- 二维码识别 · QR Code Reader（图片或屏幕）
- 条形码生成 · Barcode Generator

### 网络与接口

- ★ HTTP 请求调试 · HTTP Client
- cURL 转代码 · cURL to Code
- WebSocket 测试 · WebSocket Client
- 本地 Mock 接口 · Mock API Server
- 本地静态服务器 · Static File Server
- OpenAPI 文档预览 · OpenAPI Viewer
- HTTP 头解析 · HTTP Header Parser
- Cookie 解析 · Cookie Parser
- User-Agent 解析 · User-Agent Parser
- IP 子网计算 · Subnet Calculator
- IPv4 / IPv6 转换 · IP Converter
- MAC 厂商查询 · MAC Vendor Lookup（离线库）
- DNS 查询 · DNS Lookup
- Whois 查询 · Whois Lookup (联网)
- Ping 与路由跟踪 · Ping & Traceroute
- 本机端口扫描 · Local Port Scanner
- 端口占用查看 · Port Monitor（查看并结束占用进程）
- 端口转发 · Port Forwarder
- hosts 编辑 · Hosts Editor
- 环境变量编辑 · Environment Variables

### 工程与运维

- Git 命令速查 · Git Cheat Sheet
- .gitignore 生成 · Gitignore Generator
- 开源许可证生成 · License Generator
- README 模板 · README Template
- 提交信息规范检查 · Commit Message Linter
- docker run 转 Compose · Docker Run to Compose
- Nginx 配置生成 · Nginx Config Generator
- Kubernetes YAML 模板 · Kubernetes YAML Templates
- 证书解析 · Certificate Decoder（PEM / CRT / CSR）
- SSH 密钥生成 · SSH Key Generator
- Mermaid 预览 · Mermaid Viewer
- PlantUML 预览 · PlantUML Viewer
- HTML 预览 · HTML Preview
- CSS 选择器测试 · CSS Selector Tester
- 代码截图 · Code Screenshot
- Diff 生成补丁 · Diff to Patch
- HTTP 状态码速查 · HTTP Status Codes
- MIME 类型速查 · MIME Types
- ASCII 表与键码 · ASCII & Keycodes

## 8. 办公 · Office

- ★ Excel / CSV 合并 · Merge Spreadsheets
- Excel 拆分 · Split Spreadsheet（按 Sheet / 按列值）
- 工资条生成 · Payslip Generator
- 批量生成证书奖状 · Certificate Generator（模板 + 表格）
- 邮件合并 · Mail Merge（模板 + 数据批量生成文档）
- 模板文档批量生成 · Document from Template
- Word 批量替换 · Word Find & Replace
- Word 合并 · Merge Word Documents
- ★ Markdown 转 Word · Markdown to Word
- Word 转 Markdown · Word to Markdown
- PPT 转图片 / 长图 · PowerPoint to Images
- PPT 合并 · Merge PowerPoint
- 提取 Office 内图片 · Extract Office Images
- 文档字数页数统计 · Document Statistics
- ★ 发票合并打印 · Invoice Print Layout（多张发票拼一页 A4）
- ★ 电子发票信息提取 · E-Invoice Reader（解析 PDF / OFD / XML / 发票二维码，不用 AI）
- 发票台账导出 · Invoice Ledger Export
- ★ OFD 查看与转 PDF · OFD Viewer & Converter
- ★ 工作日计算 · Workday Calculator（含中国节假日调休）
- 节假日日历 · Holiday Calendar
- 倒计时 · Countdown
- 番茄钟 · Pomodoro Timer
- 待办清单 · To-do List
- 桌面便签 · Sticky Notes
- 提词器 · Teleprompter
- 演讲计时 · Presentation Timer
- 多时区会议安排 · Meeting Planner
- 思维导图 · Mind Map
- 流程图 · Flowchart Editor
- 白板 · Whiteboard
- 甘特图生成 · Gantt Chart from Table
- 考勤表生成 · Attendance Sheet
- 座位表生成 · Seating Chart
- 随机分组 · Team Randomizer
- 抽签点名 · Random Picker
- 抽奖 · Lucky Draw
- 名片生成 · Business Card Maker
- vCard 名片二维码 · vCard QR Code
- 日程文件生成 · ICS Event Generator
- 文件夹批量打印 · Batch Print

## 9. 换算 · Converters

- ★ 长度 · Length
- 面积 · Area
- 体积 · Volume
- 重量 · Weight
- ★ 温度 · Temperature
- 速度 · Speed
- 压强 · Pressure
- 能量 · Energy
- 功率 · Power
- 力 · Force
- 角度 · Angle
- 频率 · Frequency
- 时间单位 · Time Units
- 数据存储 · Data Size
- 燃料效率 · Fuel Economy
- 经纬度度分秒 · DMS ↔ Decimal Degrees
- 纸张尺寸速查 · Paper Sizes
- 字号换算 · Font Size（号 ↔ 磅 ↔ 像素）
- 像素与 rem / pt / dp · px ↔ rem / pt / dp
- 屏幕 PPI 计算 · PPI Calculator
- 分辨率与宽高比 · Aspect Ratio Calculator
- 带宽与下载时间 · Bandwidth Calculator
- 鞋码服装尺码 · Size Charts
- 烹饪单位 · Cooking Units
- ★ 汇率换算 · Currency Converter (联网，可手动录入汇率离线用)
- ★ 时区换算 · Time Zone Converter
- 世界时钟 · World Clock
- ★ 农历公历转换 · Lunar ↔ Solar Calendar
- 日期计算 · Date Calculator（加减天数、星期、第几周）
- 年龄生肖星座 · Age & Zodiac
- 罗马数字 · Roman Numerals
- ★ 大写金额 · Chinese Currency Numerals
- 中文数字 · Chinese Numerals
- ★ 科学计算器 · Scientific Calculator
- 程序员计算器 · Programmer Calculator
- 百分比与折扣 · Percentage & Discount
- ★ 房贷计算 · Mortgage Calculator（等额本息 / 等额本金 / 提前还款）
- 车贷与分期 · Loan & Installment Calculator
- 信用卡分期真实利率 · Installment APR
- ★ 个税计算 · Income Tax Calculator
- 年终奖计税 · Bonus Tax Calculator
- 社保公积金 · Social Insurance Calculator
- 复利计算 · Compound Interest
- 定投计算 · Investment Plan Calculator
- 通胀计算 · Inflation Calculator
- BMI 计算 · BMI Calculator
- 基础代谢与热量 · BMR & Calorie Calculator
- 油耗计算 · Fuel Cost Calculator
- 电费计算 · Electricity Cost Calculator
- 装修用量计算 · Renovation Calculator（瓷砖、涂料、地板）

## 10. 设计 · Design

- ★ 颜色转换 · Color Converter（HEX / RGB / HSL / HSV / CMYK / OKLCH）
- ★ 屏幕取色器 · Color Picker
- 颜色名称查询 · Color Names
- 色阶生成 · Color Scale Generator（50–950 色阶）
- 配色方案生成 · Palette Generator（互补、类似、三角）
- 配色库 · Palette Library（离线）
- 图片提取配色 · Palette from Image
- ★ 对比度检查 · Contrast Checker（WCAG）
- 色盲模拟 · Color Blindness Simulator
- 渐变生成 · Gradient Generator
- 阴影生成 · Box Shadow Generator
- 圆角生成 · Border Radius Generator
- 玻璃拟态生成 · Glassmorphism Generator
- 缓动曲线 · Cubic Bezier Editor
- 关键帧动画生成 · CSS Animation Generator
- SVG 图案背景 · SVG Pattern Generator
- 波浪与 Blob 形状 · Wave & Blob Generator
- 噪点纹理 · Noise Texture
- 网格背景 · Grid Background
- 占位图生成 · Placeholder Image
- 头像生成 · Avatar Generator（首字母、几何图案）
- 文字效果图 · Text Effect Image（描边、阴影、渐变）
- 文字 Logo 模板 · Text Logo Maker
- Emoji 转图标 · Emoji to Icon
- ★ 图标库 · Icon Library（开源图标集离线包，导出 SVG / PNG）
- SVG 编辑预览 · SVG Editor
- 字体预览 · Font Preview（对比本机字体）
- 字体信息 · Font Info
- 字体格式转换 · Font Converter（TTF / OTF / WOFF / WOFF2）
- 字体子集化 · Font Subsetter
- 栅格系统生成 · Grid System Generator
- 间距规范生成 · Spacing Scale
- 设计 Token 导出 · Design Tokens Export
- 二维码美化 · QR Code Designer
- 设备样机 · Device Mockup
- 封面尺寸模板 · Social Cover Templates
- 海报快速制作 · Poster Maker
- 屏幕标尺 · Screen Ruler
- 设计稿叠加对比 · Overlay Compare

## 11. 数据 · Data

- ★ CSV 查看编辑 · CSV Editor（大文件流式）
- ★ 表格格式互转 · CSV / Excel / JSON Converter
- ★ 本地 SQL 查询 · Query Files with SQL（DuckDB）
- SQLite 浏览器 · SQLite Browser
- 数据库客户端 · Database Client（MySQL / PostgreSQL / SQLite）
- Parquet 查看 · Parquet Viewer
- JSON Lines 处理 · JSONL Tools
- 数据清洗 · Data Cleaner（去空格、统一格式、去重）
- 筛选排序 · Filter & Sort
- 拆分列与合并列 · Split & Merge Columns
- 行列转置 · Transpose
- 分组汇总 · Group & Summarize
- 透视表 · Pivot Table
- 两表合并 · Join Tables（类 VLOOKUP）
- 两表比对 · Compare Tables
- 大 CSV 切分 · Split Large CSV
- ★ 快速图表 · Quick Chart（粘贴表格生成柱状、折线、饼图）
- 统计概览 · Data Profile（均值、分位数、分布）
- 相关性分析 · Correlation Matrix
- 随机抽样 · Random Sampling
- 数据脱敏 · Data Masking
- 格式校验 · Data Validator（身份证、手机号、邮箱、银行卡）
- 身份证解析 · ID Card Parser（地区、生日、性别）
- 手机号归属地 · Phone Number Location（离线库）
- 行政区划查询 · Administrative Divisions
- 坐标系转换 · Coordinate Converter（WGS84 / GCJ-02 / BD-09）
- GeoJSON 查看 · GeoJSON Viewer
- 轨迹文件转换与查看 · GPX / KML Tools
- 日志分析 · Log Analyzer
- 正则提取成表 · Regex to Table

## 12. 工具 · Utilities

- ★ 命令面板 · Command Palette（全局快捷键搜索所有工具）
- ★ 剪贴板历史 · Clipboard History
- ★ 剪贴板识别 · Smart Clipboard（复制 JSON / 时间戳 / 链接时推荐工具）
- ★ 截图 · Screenshot
- 滚动长截图 · Scrolling Screenshot
- 贴图 · Pin Screenshot
- 屏幕取字 · Screen OCR
- 放大镜 · Magnifier
- 文本扩展 · Text Expander
- 快速笔记 · Quick Note
- 应用快速启动 · App Launcher
- 批量打开网址 · Open URLs
- 窗口置顶 · Always on Top
- 窗口分屏 · Window Snapping
- 防休眠 · Keep Awake
- 定时关机 · Shutdown Timer
- 计时器秒表 · Timer & Stopwatch
- 闹钟 · Alarm
- 休息提醒 · Break Reminder
- 白噪音 · White Noise
- 随机决定 · Decision Maker（转盘、骰子、硬币）
- 按键显示 · Keystroke Visualizer
- 快捷键速查 · Shortcut Cheat Sheet
- 系统信息 · System Info
- 电池健康 · Battery Health
- 进程管理 · Process Manager
- 启动项管理 · Startup Manager
- 缓存清理 · Cache Cleaner
- 网速测试 · Speed Test (联网)
- 当前 IP 与网络 · Network Info
- 局域网设备扫描 · LAN Scanner
- Wi-Fi 二维码 · Wi-Fi QR Code
- ★ 查看已保存 Wi-Fi 密码 · Saved Wi-Fi Passwords
- 显示器测试 · Display Test（坏点、色彩、均匀度）
- 键盘测试 · Keyboard Test
- 鼠标测试 · Mouse Test
- ★ 摄像头麦克风测试 · Camera & Mic Test
- 扬声器测试 · Speaker Test

## 13. 安全 · Security

- ★ 密码生成 · Password Generator
- ★ 密码强度检测 · Password Strength（本地计算）
- 密码泄露检查 · Breach Check (联网，只发送哈希前 5 位)
- 随机令牌生成 · Token Generator（密码学安全随机数）
- ★ 文本加解密 · Text Encryption（AES-GCM / ChaCha20）
- ★ 文件加解密 · File Encryption
- 加密文件夹 · Encrypted Vault
- 加密笔记 · Secure Notes
- RSA / ECC 密钥对 · Key Pair Generator
- 签名与验签 · Sign & Verify
- PGP 加解密 · PGP Tools
- bcrypt / Argon2 · Password Hashing
- 秘密分享 · Secret Sharing（Shamir，把一个秘密拆成 N 份）
- ★ 两步验证码 · TOTP Authenticator
- 文件完整性校验 · Integrity Checker
- 安全删除 · Secure Delete
- 敏感信息扫描 · Secret Scanner（文件中的密钥、密码、身份证号）
- 文档脱敏 · Document Redaction（Office / 文本）
- 图片隐写 · Steganography
- 零宽字符与同形字检测 · Hidden Character Detector
- 二维码安全预览 · Safe QR Preview（先显示内容再打开）
- 短链展开 · URL Unshortener (联网)
- 链接检查 · Link Inspector（同形域名、跳转链）
- 邮件头分析 · Email Header Analyzer
- SSL 证书检查 · SSL Checker (联网)
- 应用签名查看 · Code Signature Inspector
- 联网程序监控 · Network Connection Monitor
- 本机开放端口自检 · Open Port Audit
- 防火墙状态 · Firewall Status
- 应用权限查看 · Privacy Permissions（摄像头、麦克风、屏幕录制）
- 剪贴板自动清除 · Clipboard Auto-clear

## 14. AI

> 需要接入 AI 网关。图片生成类需要网关支持对应的图像接口。

### 写作与语言

- ★ AI 对话 · AI Chat
- 多模型对比 · Model Compare（同一问题发给多个模型）
- ★ 翻译 · Translate
- ★ 划词翻译 · Selection Translate（全局快捷键）
- ★ 润色 · Polish
- 改写 · Rewrite
- 语法与错别字 · Grammar Check
- 语气调整 · Change Tone
- 扩写与缩写 · Expand & Shorten
- ★ 总结 · Summarize
- 标题生成 · Headline Generator
- 公众号与小红书文案 · Social Copywriter
- 邮件撰写回复 · Email Writer
- 周报日报 · Report Writer
- 会议纪要 · Meeting Minutes
- 简历优化 · Resume Optimizer
- 合同要点 · Contract Review
- 提示词优化 · Prompt Optimizer
- 文本转思维导图 · Text to Mind Map
- 分类与情感分析 · Classify & Sentiment
- ★ 结构化提取 · Extract to JSON

### 文档与知识

- ★ 文档问答 · Chat with Files（本地文件夹作为知识库）
- PDF 问答 · Chat with PDF
- PDF 翻译 · PDF Translate（保留版式）
- 文档翻译 · Document Translate（Word / Markdown）
- 字幕翻译 · Subtitle Translate
- 视频摘要 · Video Summary（本地转写后总结）
- 播客与长音频摘要 · Audio Summary
- 网页摘要 · Web Page Summary

### 视觉

- ★ 截图问答 · Ask about Screen
- 图片描述与 Alt 文本 · Image Caption
- 图片翻译 · Image Translate
- 复杂表格识别 · Table Image to Excel
- 票据名片识别 · Receipt & Card Reader
- 文生图 · Text to Image
- 指令改图 · Image Edit
- 去水印 · Watermark Remover

### 开发与数据

- 代码解释 · Explain Code
- 代码审查 · Code Review
- 单元测试生成 · Test Generator
- 提交信息生成 · Commit Message Generator
- 命令生成 · Shell Command Generator
- 正则生成 · Regex Generator
- SQL 生成 · SQL Generator
- 表格公式生成 · Spreadsheet Formula Generator
- 自然语言查数据 · Ask Your Data
- 数据洞察 · Data Insights

### 其他

- 智能文件命名 · Smart Rename
- 配色建议 · Palette Suggestions
- UI 文案建议 · UI Copy Suggestions
- 钓鱼信息识别 · Phishing Detector
- 语音输入润色 · Voice Dictation（本地转写 + AI 整理）
- 云端语音合成 · Cloud Text to Speech

### 平台能力

- ★ 自定义 AI 工具 · Custom AI Tools（用户把提示词模板保存为新工具，出现在命令面板）
- AI 工作流 · AI Workflows（把多个工具串成流程，如"截图 → OCR → 翻译 → 复制"）
- MCP 服务 · MCP Server（把 OmniKit 的本地工具开放给 Claude、Codex 等 Agent 调用）

---

## 统计

| 分类 | 工具数 | 首批 ★ |
|---|---|---|
| 图片 · Image | 67 | 11 |
| PDF | 50 | 7 |
| 文件 · File | 39 | 7 |
| 音频 · Audio | 34 | 3 |
| 视频 · Video | 37 | 5 |
| 文本 · Text | 55 | 9 |
| 开发 · Developer | 91 | 13 |
| 办公 · Office | 40 | 6 |
| 换算 · Converters | 50 | 9 |
| 设计 · Design | 39 | 4 |
| 数据 · Data | 30 | 4 |
| 工具 · Utilities | 38 | 6 |
| 安全 · Security | 31 | 5 |
| AI | 56 | 9 |
| **合计** | **657** | **98** |

不需要 AI 网关的工具：601 个。
