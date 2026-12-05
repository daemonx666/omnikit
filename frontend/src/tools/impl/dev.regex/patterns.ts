export interface LibraryPattern {
  id: string;
  name: { "zh-CN": string; en: string };
  pattern: string;
  flags: string;
  sample: string;
}

export const LIBRARY: LibraryPattern[] = [
  {
    id: "email",
    name: { "zh-CN": "邮箱", en: "Email address" },
    pattern: String.raw`[A-Za-z0-9._%+-]+@[A-Za-z0-9-]+(?:\.[A-Za-z0-9-]+)*\.[A-Za-z]{2,}`,
    flags: "g",
    sample: "联系我们：support@example.com 或 a.b+tag@mail.example.co.uk，不是邮箱：foo@bar",
  },
  {
    id: "url",
    name: { "zh-CN": "网址 (http/https)", en: "URL (http/https)" },
    pattern: String.raw`https?:\/\/(?:[\w-]+\.)+[A-Za-z]{2,}(?::\d{2,5})?(?:[\/?#][^\s"'<>]*)?`,
    flags: "g",
    sample: "访问 https://example.com/path?q=1#top 或 http://sub.example.org:8080/ 查看",
  },
  {
    id: "ipv4",
    name: { "zh-CN": "IPv4 地址", en: "IPv4 address" },
    pattern: String.raw`\b(?:(?:25[0-5]|2[0-4]\d|1\d\d|[1-9]?\d)\.){3}(?:25[0-5]|2[0-4]\d|1\d\d|[1-9]?\d)\b`,
    flags: "g",
    sample: "服务器 192.168.1.1、10.0.0.255 和 8.8.8.8；无效：256.1.1.1",
  },
  {
    id: "ipv6",
    name: { "zh-CN": "IPv6 地址", en: "IPv6 address" },
    pattern: String.raw`(?<![\w:])(?:(?:[0-9A-Fa-f]{1,4}:){7}[0-9A-Fa-f]{1,4}|(?:[0-9A-Fa-f]{1,4}:){1,7}:|(?:[0-9A-Fa-f]{1,4}:){1,6}:[0-9A-Fa-f]{1,4}|(?:[0-9A-Fa-f]{1,4}:){1,5}(?::[0-9A-Fa-f]{1,4}){1,2}|(?:[0-9A-Fa-f]{1,4}:){1,4}(?::[0-9A-Fa-f]{1,4}){1,3}|(?:[0-9A-Fa-f]{1,4}:){1,3}(?::[0-9A-Fa-f]{1,4}){1,4}|(?:[0-9A-Fa-f]{1,4}:){1,2}(?::[0-9A-Fa-f]{1,4}){1,5}|[0-9A-Fa-f]{1,4}:(?::[0-9A-Fa-f]{1,4}){1,6}|:(?:(?::[0-9A-Fa-f]{1,4}){1,7}|:))(?![\w:])`,
    flags: "g",
    sample: "2001:0db8:85a3:0000:0000:8a2e:0370:7334 和 ::1 以及 fe80::1",
  },
  {
    id: "cn-mobile",
    name: { "zh-CN": "中国大陆手机号", en: "China mobile number" },
    pattern: String.raw`(?<!\d)1[3-9]\d{9}(?!\d)`,
    flags: "g",
    sample: "手机 13812345678，备用 19900001111；无效 12345678901",
  },
  {
    id: "cn-id",
    name: { "zh-CN": "中国居民身份证号 (18 位)", en: "China ID card number (18 digits)" },
    pattern: String.raw`(?<!\d)[1-9]\d{5}(?:18|19|20)\d{2}(?:0[1-9]|1[0-2])(?:0[1-9]|[12]\d|3[01])\d{3}[\dXx](?![\dXx])`,
    flags: "g",
    sample: "证件号 11010519491231002X 与 440308199901012345",
  },
  {
    id: "date",
    name: { "zh-CN": "日期 YYYY-MM-DD", en: "Date YYYY-MM-DD" },
    pattern: String.raw`\b(\d{4})-(0[1-9]|1[0-2])-(0[1-9]|[12]\d|3[01])\b`,
    flags: "g",
    sample: "发布于 2024-03-15，更新于 2025-12-01；无效 2024-13-40",
  },
  {
    id: "time",
    name: { "zh-CN": "时间 HH:MM(:SS)", en: "Time HH:MM(:SS)" },
    pattern: String.raw`\b(?:[01]\d|2[0-3]):[0-5]\d(?::[0-5]\d)?\b`,
    flags: "g",
    sample: "会议 09:30 开始，23:59:59 结束，24:00 无效",
  },
  {
    id: "hex-color",
    name: { "zh-CN": "十六进制颜色", en: "Hex color" },
    pattern: String.raw`#(?:[0-9A-Fa-f]{8}|[0-9A-Fa-f]{6}|[0-9A-Fa-f]{3,4})\b`,
    flags: "g",
    sample: "color: #fff; background: #2f6bff; border: #00000080; 无效 #12",
  },
  {
    id: "chinese",
    name: { "zh-CN": "汉字", en: "Chinese characters" },
    pattern: String.raw`\p{Script=Han}+`,
    flags: "gu",
    sample: "Hello 你好，世界！OmniKit 是一个本地工具箱。",
  },
  {
    id: "mac",
    name: { "zh-CN": "MAC 地址", en: "MAC address" },
    pattern: String.raw`\b(?:[0-9A-Fa-f]{2}[:-]){5}[0-9A-Fa-f]{2}\b`,
    flags: "g",
    sample: "网卡 00:1A:2B:3C:4D:5E 与 aa-bb-cc-dd-ee-ff",
  },
  {
    id: "html-tag",
    name: { "zh-CN": "HTML 标签", en: "HTML tag" },
    pattern: String.raw`<\/?([A-Za-z][A-Za-z0-9-]*)(?:\s+[^<>]*?)?\/?>`,
    flags: "g",
    sample: '<div class="a"><p>Hi</p><br/></div>',
  },
  {
    id: "integer",
    name: { "zh-CN": "整数（可带正负号）", en: "Integer (optional sign)" },
    pattern: String.raw`(?<![\d.])[+-]?\d+(?![\d.])`,
    flags: "g",
    sample: "温度 -5，数量 42，价格 3.14 不匹配，+7",
  },
  {
    id: "uuid",
    name: { "zh-CN": "UUID", en: "UUID" },
    pattern: String.raw`\b[0-9A-Fa-f]{8}-[0-9A-Fa-f]{4}-[0-9A-Fa-f]{4}-[0-9A-Fa-f]{4}-[0-9A-Fa-f]{12}\b`,
    flags: "gi",
    sample: "id=123e4567-e89b-12d3-a456-426614174000",
  },
  {
    id: "trim-lines",
    name: { "zh-CN": "行首尾空白", en: "Leading/trailing line whitespace" },
    pattern: String.raw`^[ \t]+|[ \t]+$`,
    flags: "gm",
    sample: "  缩进的行  \n没有空白\n\t制表符\t",
  },
];
