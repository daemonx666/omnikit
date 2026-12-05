# Changelog

All notable changes to OmniKit. Versions follow [Semantic Versioning](https://semver.org/); until 1.0, minor versions may change behavior.

## [0.1.0] - Unreleased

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
