/** Lucide icon node: [tag, attributes]. */
export type IconNode = [string, Record<string, string | number>][];
export type IconNodes = Record<string, IconNode>;
export type IconTags = Record<string, string[]>;

export interface SvgOptions {
  size: number;
  strokeWidth: number;
  /** CSS color; "currentColor" follows the surrounding text color. */
  color: string;
  /** Add the xmlns attribute (needed for standalone files, data URLs and PNG rendering). */
  standalone?: boolean;
}

const esc = (s: string) => s.replace(/&/g, "&amp;").replace(/"/g, "&quot;").replace(/</g, "&lt;");

export function iconInner(node: IconNode): string {
  return node
    .map(([tag, attrs]) => `<${tag} ${Object.entries(attrs).map(([k, v]) => `${k}="${esc(String(v))}"`).join(" ")}/>`)
    .join("");
}

export function buildSvg(node: IconNode, o: SvgOptions): string {
  const ns = o.standalone ? ' xmlns="http://www.w3.org/2000/svg"' : "";
  return (
    `<svg${ns} width="${o.size}" height="${o.size}" viewBox="0 0 24 24" fill="none" stroke="${esc(o.color)}" ` +
    `stroke-width="${o.strokeWidth}" stroke-linecap="round" stroke-linejoin="round">${iconInner(node)}</svg>`
  );
}

export function svgDataUrl(svg: string): string {
  return "data:image/svg+xml;charset=utf-8," + encodeURIComponent(svg);
}

/** Small Chinese to English keyword map for common queries; values are Lucide names or tags. */
export const ZH_KEYWORDS: Record<string, string[]> = {
  搜索: ["search", "magnifying glass", "find"],
  查找: ["search", "find"],
  设置: ["settings", "cog", "gear", "sliders"],
  齿轮: ["settings", "cog", "gear"],
  用户: ["user", "person", "account"],
  人: ["user", "person"],
  箭头: ["arrow"],
  文件: ["file", "document"],
  文档: ["file", "document"],
  文件夹: ["folder", "directory"],
  删除: ["trash", "delete", "remove"],
  垃圾: ["trash", "delete"],
  编辑: ["edit", "pencil", "pen"],
  笔: ["pen", "pencil"],
  首页: ["home", "house"],
  主页: ["home", "house"],
  房子: ["house", "home"],
  下载: ["download"],
  上传: ["upload"],
  图片: ["image", "picture", "photo"],
  照片: ["image", "photo", "camera"],
  相机: ["camera"],
  日历: ["calendar", "date"],
  时钟: ["clock", "time"],
  时间: ["clock", "time"],
  锁: ["lock", "padlock", "security"],
  心: ["heart", "love", "like"],
  喜欢: ["heart", "like"],
  星: ["star", "favorite"],
  收藏: ["star", "bookmark", "favorite"],
  关闭: ["x", "close"],
  添加: ["plus", "add"],
  加: ["plus", "add"],
  减: ["minus"],
  检查: ["check"],
  勾: ["check"],
  邮件: ["mail", "email"],
  消息: ["message", "chat"],
  通知: ["bell", "notification"],
  铃: ["bell"],
  分享: ["share"],
  链接: ["link"],
  复制: ["copy", "clipboard"],
  粘贴: ["clipboard", "paste"],
  保存: ["save", "floppy disk"],
  打印: ["printer", "print"],
  刷新: ["refresh", "rotate", "reload"],
  菜单: ["menu"],
  更多: ["ellipsis", "more"],
  信息: ["info"],
  警告: ["alert", "warning", "triangle"],
  错误: ["x", "alert", "error"],
  帮助: ["help", "circle-question-mark", "question"],
  眼睛: ["eye"],
  可见: ["eye"],
  音乐: ["music"],
  视频: ["video", "film"],
  电话: ["phone"],
  地图: ["map"],
  位置: ["map-pin", "location"],
  云: ["cloud"],
  太阳: ["sun"],
  月亮: ["moon"],
  购物: ["shopping", "cart", "bag"],
  购物车: ["shopping-cart", "cart"],
  代码: ["code", "terminal"],
  数据库: ["database"],
  服务器: ["server"],
  电脑: ["monitor", "laptop", "computer"],
  手机: ["smartphone", "phone"],
  图表: ["chart", "bar-chart"],
  钱: ["dollar", "coins", "wallet"],
  标签: ["tag"],
  过滤: ["filter", "funnel"],
  筛选: ["filter", "funnel"],
  排序: ["sort", "arrow-up-down"],
  播放: ["play"],
  暂停: ["pause"],
  工具: ["wrench", "tool", "hammer"],
  礼物: ["gift"],
  旗: ["flag"],
  书: ["book"],
  钥匙: ["key"],
  盾: ["shield"],
  安全: ["shield", "lock"],
  全球: ["globe", "earth"],
  语言: ["languages", "globe"],
  颜色: ["palette", "paint"],
  拖拽: ["grip", "move"],
  放大: ["zoom-in", "maximize"],
  缩小: ["zoom-out", "minimize"],
};

/** Expand a query into token groups: every group must match, any alternative inside a group may match. */
export function expandQuery(query: string): string[][] {
  const q = query.trim().toLowerCase();
  if (!q) return [];
  const groups: string[][] = [];
  let rest = q;
  // Longest Chinese keys first so 文件夹 wins over 文件.
  for (const key of Object.keys(ZH_KEYWORDS).sort((a, b) => b.length - a.length)) {
    if (rest.includes(key)) {
      groups.push(ZH_KEYWORDS[key]);
      rest = rest.split(key).join(" ");
    }
  }
  // Unmapped words (including unknown Chinese) stay as terms and simply match nothing.
  for (const w of rest.split(/\s+/).filter(Boolean)) groups.push([w]);
  return groups;
}

function score(name: string, tags: string[], term: string): number {
  const t = term.replace(/\s+/g, "-");
  if (name === t) return 100;
  if (name.startsWith(t)) return 60;
  if (name.includes(t)) return 40;
  let best = 0;
  for (const tag of tags) {
    const tg = tag.toLowerCase();
    if (tg === term) best = Math.max(best, 20);
    else if (tg.includes(term)) best = Math.max(best, 8);
  }
  return best;
}

/** Names matching the query, best first; empty query returns all names alphabetically. */
export function searchIcons(names: string[], tags: IconTags, query: string): string[] {
  const groups = expandQuery(query);
  if (!groups.length) return names;
  const scored: [string, number][] = [];
  for (const name of names) {
    const tg = tags[name] ?? [];
    let total = 0;
    let ok = true;
    for (const g of groups) {
      const best = Math.max(...g.map((term) => score(name, tg, term)));
      if (best <= 0) {
        ok = false;
        break;
      }
      total += best;
    }
    if (ok) scored.push([name, total]);
  }
  scored.sort((a, b) => b[1] - a[1] || a[0].length - b[0].length || a[0].localeCompare(b[0]));
  return scored.map((s) => s[0]);
}

const isHex = (c: string) => /^#[0-9a-f]{3,8}$/i.test(c);
/** Colors that survive outside HTML (data URL, PNG): `currentColor` becomes black. */
export const resolveColor = (c: string) => (isHex(c) ? c : "#000000");
