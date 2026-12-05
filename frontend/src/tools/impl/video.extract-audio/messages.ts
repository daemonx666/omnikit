import { defineMessages } from "../../toolkit/i18n";

export default defineMessages({
  "zh-CN": {
    start: "提取音频",
    format: "输出格式",
    auto: "自动（尽量直接复制，不重编码）",
    bitrate: "码率（重新编码时）",
    track: "音轨",
    noAudio: "这个文件没有音轨",
    cantReadFile: "无法读取这个文件",
    hint: "自动模式：AAC 存为 M4A、MP3 存为 MP3、Opus 存为 OPUS、FLAC 存为 FLAC，都是无损复制；其他编码转成 AAC。选了具体格式时，编码相同则直接复制，否则重新编码。",
    unavailable: "（当前 FFmpeg 不支持）",
  },
  en: {
    start: "Extract audio",
    format: "Output format",
    auto: "Automatic (copy when possible, no re-encode)",
    bitrate: "Bitrate (when re-encoding)",
    track: "Audio track",
    noAudio: "This file has no audio track",
    cantReadFile: "This file cannot be read",
    hint: "Automatic: AAC becomes M4A, MP3 stays MP3, Opus becomes OPUS, FLAC stays FLAC, all copied losslessly; other codecs are converted to AAC. With a specific format, matching audio is copied and anything else is re-encoded.",
    unavailable: " (not supported by this FFmpeg)",
  },
});
