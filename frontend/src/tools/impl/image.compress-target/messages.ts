import { defineMessages } from "../../toolkit/i18n";

export default defineMessages({
  "zh-CN": {
    start: "压缩到目标大小",
    target: "目标大小",
    format: "输出格式",
    keep: "保持原格式（JPEG / WebP / AVIF / PNG）",
    minQuality: "画质下限: {n}",
    minQualityHint: "画质降到下限仍超出目标时，才会缩小尺寸。",
    background: "透明区域填充色",
    achieved: "实际 {size}（目标 {target}）· {w}×{h}{q}",
    keptOriginal: "原图已小于目标，保留原图副本",
    invalid: "请输入大于等于 1 KB 的大小",
    hint: "通过二分查找找到不超过目标的最高质量。BMP / GIF / TIFF 没有质量参数，请先转换格式。",
  },
  en: {
    start: "Compress to target",
    target: "Target size",
    format: "Output format",
    keep: "Keep format (JPEG / WebP / AVIF / PNG)",
    minQuality: "Quality floor: {n}",
    minQualityHint: "The image is only scaled down when the floor still exceeds the target.",
    background: "Fill for transparent areas",
    achieved: "Got {size} (target {target}) · {w}×{h}{q}",
    keptOriginal: "Original is already below the target; kept a copy",
    invalid: "Enter a size of at least 1 KB",
    hint: "Binary search finds the highest quality that stays within the target. BMP / GIF / TIFF have no quality setting; convert them first.",
  },
});
