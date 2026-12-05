import { defineMessages } from "../../toolkit/i18n";

export default defineMessages({
  "zh-CN": {
    start: "开始转换",
    format: "转换为",
    quality: "质量: {n}",
    background: "背景色（用于不支持透明的格式）",
    hint: "支持输入 JPEG、PNG、WebP、GIF、BMP、TIFF、AVIF 和 HEIC（HEIC 仅 macOS）。GIF 为静态图，动画 GIF 不支持。ICO 最大 256×256，超出会等比缩小。EXIF 和定位不会写入新文件。",
  },
  en: {
    start: "Convert",
    format: "Convert to",
    quality: "Quality: {n}",
    background: "Background (for formats without transparency)",
    hint: "Reads JPEG, PNG, WebP, GIF, BMP, TIFF, AVIF and HEIC (HEIC on macOS only). GIF output is a still image; animated GIFs are not supported. ICO is at most 256×256 (larger images are scaled down). EXIF and location are not written to the new file.",
  },
});
