import { defineMessages } from "../../toolkit/i18n";

export default defineMessages({
  "zh-CN": {
    start: "开始压缩",
    quality: "质量",
    format: "输出格式",
    keep: "保持原格式",
    maxDim: "最长边上限（像素，可选）",
    maxDimPh: "不限制",
    reduceColors: "PNG 减色（有损，体积更小）",
    colors: "颜色数",
    strip: "去除元数据（EXIF、定位）",
    background: "透明区域填充色",
    keptOriginal: "压缩后没有变小，已保留原图副本",
    hint: "重新编码的图片不会带 EXIF 和定位。取消勾选“去除元数据”时，只有 JPEG 会保留 EXIF（方向已校正）；颜色配置文件（ICC）始终保留。动画 GIF 不支持。",
  },
  en: {
    start: "Compress",
    quality: "Quality",
    format: "Output format",
    keep: "Keep format",
    maxDim: "Longest side limit (px, optional)",
    maxDimPh: "No limit",
    reduceColors: "PNG: reduce colors (lossy, smaller)",
    colors: "Colors",
    strip: "Strip metadata (EXIF, location)",
    background: "Fill for transparent areas",
    keptOriginal: "Not smaller after compression; kept a copy of the original",
    hint: "Re-encoded images carry no EXIF or location. With \"Strip metadata\" off, only JPEG keeps its EXIF (orientation already applied); the color profile (ICC) is always kept. Animated GIFs are not supported.",
  },
});
