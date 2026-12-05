# Licensing · 许可证说明

OmniKit's own code is released under the [MIT License](../LICENSE). OmniKit 自身代码采用 MIT 许可证。

Bundled third-party components keep their own licenses. Because OmniKit is MIT-licensed and distributed as a single app, **we only bundle components whose licenses allow that**. This file is the rule book for choosing dependencies; every release ships a generated `THIRD_PARTY_NOTICES.txt` (`scripts/release/third-party-notices.sh`), and the bundled programs carry their own `bin/NOTICES.txt`.

内置的第三方组件保留各自的许可证。OmniKit 以 MIT 发布并打包成单个应用，因此**只引入许可证允许这样分发的组件**。本文件是选择依赖时的规则；每个发布版本都附带自动生成的 `THIRD_PARTY_NOTICES.txt`（`scripts/release/third-party-notices.sh`），内置程序另有 `bin/NOTICES.txt`。

## Rules · 规则

| License family | Examples | Allowed? | Notes |
|---|---|---|---|
| Permissive | MIT, BSD-2/3, Apache-2.0, ISC, Zlib, MPL-2.0 (file-level) | ✅ Yes | Keep copyright notices in `THIRD_PARTY_NOTICES`. |
| Weak copyleft | LGPL-2.1 / LGPL-3.0 | ⚠️ Only as a separate, replaceable library or executable | Ship it unmodified (or publish our patches), link dynamically or call it as a separate process, and let users replace it. |
| Strong copyleft | GPL-2.0, GPL-3.0 | ❌ Not bundled | Would force the whole app to become GPL. |
| Network copyleft | AGPL-3.0 | ❌ Not bundled | For example MuPDF and Ghostscript. Use PDFium instead. |
| Non-commercial or custom | CC BY-NC, "research only" model licenses, unrar license | ❌ Not bundled | Some background-removal models are non-commercial only; check the model card, not just the code. |

| 许可证类型 | 示例 | 能否引入 | 说明 |
|---|---|---|---|
| 宽松型 | MIT、BSD、Apache-2.0、ISC、Zlib、MPL-2.0 | ✅ 可以 | 版权声明写入 `THIRD_PARTY_NOTICES` |
| 弱 Copyleft | LGPL | ⚠️ 只能作为独立、可替换的库或程序 | 不修改（或公开我们的补丁），动态链接或作为独立进程调用，用户可以自行替换 |
| 强 Copyleft | GPL | ❌ 不打包 | 会让整个应用必须改为 GPL |
| 网络 Copyleft | AGPL | ❌ 不打包 | 例如 MuPDF、Ghostscript，用 PDFium 代替 |
| 非商用或自定义 | CC BY-NC、"仅限研究"的模型、unrar 许可证 | ❌ 不打包 | 部分抠图模型禁止商用，要看模型卡，不能只看代码许可证 |

## Planned components · 计划使用的组件

| Component | Used for | License | How it is shipped |
|---|---|---|---|
| [Wails v3](https://github.com/wailsapp/wails) | Desktop shell | MIT | Compiled in |
| [pdfcpu](https://github.com/pdfcpu/pdfcpu) | PDF merge, split, encrypt, watermark | Apache-2.0 | Compiled in |
| [PDFium](https://pdfium.googlesource.com/pdfium/) via [go-pdfium](https://github.com/klippa-app/go-pdfium) | PDF rendering, text extraction | BSD-3-Clause / Apache-2.0 (PDFium), MIT (go-pdfium) | Compiled in as WebAssembly (no native library) |
| [wazero](https://github.com/tetratelabs/wazero) | Runs the WebAssembly builds of PDFium, libwebp and libavif | Apache-2.0 | Compiled in |
| [FFmpeg](https://ffmpeg.org/) | Audio and video | LGPL-2.1-or-later (built by `scripts/release/build-ffmpeg.sh` **without** `--enable-gpl`, `--enable-nonfree` or `--enable-version3`; the script refuses any other configuration). Built in: LAME (LGPL), Opus, libvpx (BSD), zlib, nv-codec-headers (MIT, Windows) | Separate executable in `bin/`; users can replace it (Settings → Components). Source archives are attached to every release |
| [golang.org/x/image](https://pkg.go.dev/golang.org/x/image), [golang.org/x/text](https://pkg.go.dev/golang.org/x/text), [golang.org/x/net](https://pkg.go.dev/golang.org/x/net) | Image decoding and resampling; text encodings; HTML parsing and SOCKS5 proxies for AI providers | BSD-3-Clause | Compiled in |
| [gen2brain/webp](https://github.com/gen2brain/webp), [gen2brain/avif](https://github.com/gen2brain/avif) | WebP and AVIF encode/decode | MIT; bundled libwebp (BSD-3-Clause), libavif (BSD-2-Clause), aom (BSD-2-Clause) | Compiled in as WebAssembly |
| [libvips](https://github.com/libvips/libvips) | Fast image processing (later, if pure Go is too slow) | LGPL-2.1 | Not used yet; would be a dynamically linked library |
| [ONNX Runtime](https://github.com/microsoft/onnxruntime) | Native local models (later) | MIT | Not used yet; the first release uses ONNX Runtime Web |
| [whisper.cpp](https://github.com/ggml-org/whisper.cpp) | Speech to text, subtitles | MIT | Separate `whisper-cli` executable in `bin/` (macOS: built from source with Metal; Windows: upstream CPU build); models downloaded on demand from Hugging Face (Whisper / ggml models: MIT) |
| [DuckDB](https://github.com/duckdb/duckdb) | SQL on CSV / Excel / JSON (later) | MIT | Not used yet; the first release uses SQLite |
| [SQLite](https://sqlite.org/) via [modernc.org/sqlite](https://gitlab.com/cznic/sqlite) | Local SQL queries, dictionary data | Public domain (SQLite), BSD-3-Clause (modernc) | Compiled in (pure Go, no cgo) |
| [excelize](https://github.com/xuri/excelize) | Excel read/write | BSD-3-Clause | Compiled in |
| [goldmark](https://github.com/yuin/goldmark) | Markdown to Word | MIT | Compiled in |
| [gozxing](https://github.com/makiuchi-d/gozxing) | QR code reading (invoices) | MIT | Compiled in |
| [go-qrcode](https://github.com/skip2/go-qrcode) | QR codes (LAN transfer) | MIT | Compiled in |
| [zeroconf](https://github.com/grandcat/zeroconf), [miekg/dns](https://github.com/miekg/dns) | LAN discovery (mDNS) | MIT, BSD-3-Clause | Compiled in |
| [age](https://github.com/FiloSottile/age) | File encryption (age format) | BSD-3-Clause | Compiled in |
| [sevenzip](https://github.com/bodgit/sevenzip) | 7z extraction | BSD-3-Clause | Compiled in |
| [xz](https://github.com/ulikunitz/xz) | .xz extraction | BSD-3-Clause | Compiled in |
| [rardecode](https://github.com/nwaples/rardecode) | RAR extraction | BSD-2-Clause | Compiled in (we do not use the unrar library) |
| [OpenCC](https://github.com/BYVoid/OpenCC) data | Simplified ↔ Traditional Chinese | Apache-2.0 | Data files |
| [ECDICT](https://github.com/skywind3000/ECDICT) | Offline English-Chinese dictionary | MIT | Data file, downloaded on demand |
| [go-keyring](https://github.com/zalando/go-keyring) | OS keychain access for encrypted storage | MIT | Compiled in |
| [Vue](https://vuejs.org/), [vue-router](https://router.vuejs.org/) | UI | MIT | Bundled |
| [pinyin-pro](https://github.com/zh-lx/pinyin-pro) | Pinyin search | MIT | Bundled |
| [js-yaml](https://github.com/nodeca/js-yaml), [fast-xml-parser](https://github.com/NaturalIntelligence/fast-xml-parser), [papaparse](https://github.com/mholt/PapaParse) | JSON ↔ YAML / XML / CSV | MIT | Bundled |
| [smol-toml](https://github.com/squirrelchat/smol-toml) | TOML | BSD-3-Clause | Bundled |
| [sql-formatter](https://github.com/sql-formatter-org/sql-formatter), [Prettier](https://github.com/prettier/prettier) | Code formatting | MIT | Bundled, lazy-loaded |
| [jsdiff](https://github.com/kpdecker/jsdiff) | Text diff | BSD-3-Clause | Bundled |
| [opencc-js](https://github.com/nk2028/opencc-js) | Simplified ↔ Traditional Chinese | MIT and Apache-2.0 (OpenCC data) | Bundled, lazy-loaded |
| [markdown-it](https://github.com/markdown-it/markdown-it) | Markdown rendering | MIT | Bundled |
| [DOMPurify](https://github.com/cure53/DOMPurify) | HTML sanitizing | MPL-2.0 or Apache-2.0 (we use Apache-2.0) | Bundled, unmodified |
| [culori](https://github.com/Evercoder/culori) | Color conversion | MIT | Bundled |
| [Lucide](https://github.com/lucide-icons/lucide) (`lucide-static`) | Icon library | ISC | Bundled, lazy-loaded |
| [zxcvbn-ts](https://github.com/zxcvbn-ts/zxcvbn) | Password strength | MIT | Bundled, lazy-loaded |
| [otpauth](https://github.com/hectorm/otpauth) | TOTP codes | MIT | Bundled |
| [chinese-days](https://github.com/vsme/chinese-days) | Chinese holidays and make-up workdays | MIT | Bundled |
| [lunar-javascript](https://github.com/6tail/lunar-javascript) | Lunar calendar | MIT | Bundled, lazy-loaded |
| [hash-wasm](https://github.com/Daninet/hash-wasm) | Hashing | MIT | Bundled |
| [Chart.js](https://github.com/chartjs/Chart.js) | Charts | MIT | Bundled, lazy-loaded |
| [ONNX Runtime Web](https://github.com/microsoft/onnxruntime) | Local models in the WebView (background removal on Windows) | MIT | Bundled, lazy-loaded |
| [rembg](https://github.com/danielgatis/rembg) models: IS-Net general-use, U²-Net-p | Background removal (Windows; optional on macOS) | Apache-2.0 (rembg); weights released under Apache-2.0 by the original authors (DIS, U²-Net), trained on DIS5K / DUTS, which have their own terms | Downloaded on demand from the rembg releases when the user asks, never bundled; the download screen shows the license and the training-data note |

### Video encoding · 视频编码

A GPL-free FFmpeg build cannot include x264 or x265. OmniKit encodes H.264 and HEVC with the system hardware encoders instead (VideoToolbox on macOS, Media Foundation on Windows), plus NVIDIA NVENC on Windows when present. VP9 uses libvpx (BSD), MP3 uses LAME (LGPL) and Opus uses libopus (BSD). There is no software H.264 encoder in the bundled build; users who need one can point OmniKit at their own FFmpeg.

不带 GPL 的 FFmpeg 不能包含 x264 / x265。OmniKit 改用系统硬件编码器（macOS 的 VideoToolbox、Windows 的 Media Foundation）编码 H.264 和 HEVC，Windows 上有 NVIDIA 显卡时也可用 NVENC；VP9 用 libvpx（BSD），MP3 用 LAME（LGPL），Opus 用 libopus（BSD）。内置版本没有 H.264 软件编码器，需要时可以在设置里换成自己的 FFmpeg。

### Local models · 本地模型

Models are downloaded on first use, not bundled, and each model's license is shown before download. Only models that allow commercial use and redistribution are listed by default.

模型在首次使用时下载，不随安装包分发；下载前显示该模型的许可证。默认只列出允许商用和再分发的模型。

## Fonts and icons · 字体与图标

Only fonts under the SIL Open Font License and icon sets under MIT, ISC or Apache-2.0 (for example Lucide, Tabler Icons) are bundled.

只打包 SIL OFL 字体和 MIT / ISC / Apache-2.0 图标集（如 Lucide、Tabler Icons）。

## Adding a dependency · 新增依赖

1. Check the license against the table above. 对照上表检查许可证。
2. Add a row to "Planned components" in the same pull request. 在同一个 PR 里更新组件表。
3. If the license is not in the table, ask in the pull request before using it. 表里没有的许可证，先在 PR 里讨论。
