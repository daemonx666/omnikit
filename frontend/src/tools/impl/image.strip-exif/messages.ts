import { defineMessages } from "../../toolkit/i18n";

export default defineMessages({
  "zh-CN": {
    start: "去除元数据",
    keepOrientation: "保留拍摄方向",
    keepOrientationHint: "不勾选时，方向信息一并删除，个别查看器中照片可能横过来。勾选后只写回一条仅含方向的最小 EXIF。",
    removed: "已移除：{list}",
    gps: "已移除定位信息",
    none: "没有找到可移除的元数据",
    hint: "无损处理：不重新编码，像素不变。JPEG 删除 EXIF / XMP / IPTC / 注释，PNG 删除 eXIf 与文本块，WebP 删除 EXIF 与 XMP。颜色配置文件（ICC）保留。支持 JPG、PNG、WebP。",
  },
  en: {
    start: "Strip metadata",
    keepOrientation: "Keep orientation",
    keepOrientationHint: "Off: the orientation tag goes too, so a few viewers may show the photo sideways. On: a minimal EXIF holding only the orientation is written back.",
    removed: "Removed: {list}",
    gps: "Location removed",
    none: "No metadata found to remove",
    hint: "Lossless: nothing is re-encoded and pixels stay identical. JPEG loses EXIF / XMP / IPTC / comments, PNG loses eXIf and text chunks, WebP loses EXIF and XMP. The color profile (ICC) is kept. Supports JPG, PNG, WebP.",
  },
});
