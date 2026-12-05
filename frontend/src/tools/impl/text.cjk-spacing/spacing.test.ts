import { describe, expect, it } from "vitest";
import { formatText, removeSpacesBetweenCjk, type SpacingOptions } from "./spacing";

const f = (s: string, o: Partial<SpacingOptions> = {}) => formatText(s, o);

describe("basic CJK / Latin spacing", () => {
  it("adds spaces between CJK and Latin letters or digits", () => {
    expect(f("用OmniKit处理100个文件")).toBe("用 OmniKit 处理 100 个文件");
    expect(f("你好world")).toBe("你好 world");
    expect(f("hello世界")).toBe("hello 世界");
    expect(f("在2024年5月")).toBe("在 2024 年 5 月");
  });
  it("leaves existing spaces and pure text alone", () => {
    expect(f("用 OmniKit 处理")).toBe("用 OmniKit 处理");
    expect(f("用  OmniKit")).toBe("用  OmniKit");
    expect(f("Hello world 123")).toBe("Hello world 123");
    expect(f("纯中文，没有变化。")).toBe("纯中文，没有变化。");
    expect(f("")).toBe("");
  });
  it("handles kana and extended Han", () => {
    expect(f("日本語Englishです")).toBe("日本語 English です");
    expect(f("𠀀A")).toBe("𠀀 A");
  });
  it("does not add spaces next to punctuation", () => {
    expect(f("你好,world")).toBe("你好,world");
    expect(f("你好，world。")).toBe("你好，world。");
    expect(f("A/B测试")).toBe("A/B 测试");
    expect(f("Vue-3中文")).toBe("Vue-3 中文");
  });
  it("handles accented Latin and Cyrillic", () => {
    expect(f("café咖啡")).toBe("café 咖啡");
    expect(f("Привет世界")).toBe("Привет 世界");
  });
  it("keeps newlines and multi-line text", () => {
    expect(f("第一行ABC\n第二行123\r\n第三行")).toBe("第一行 ABC\n第二行 123\r\n第三行");
  });
  it("keeps emoji untouched", () => {
    expect(f("你好😀world")).toBe("你好😀world");
  });
  it("is idempotent", () => {
    const samples = [
      "用OmniKit处理100个文件",
      "他说\"你好\"然后走了",
      "中文(English)中文 [a](http://x.com)结尾 `x`码",
      "访问https://a.com/b?c=1查看，邮箱a@b.com联系",
      "C++开发和C#开发，占50%的人",
    ];
    for (const s of samples) {
      const once = f(s);
      expect(f(once)).toBe(once);
      const all = { normalizePunct: true, removeCjkSpaces: true };
      expect(f(f(s, all), all)).toBe(f(s, all));
    }
  });
});

describe("numbers and units", () => {
  it("spaces numbers with units next to CJK", () => {
    expect(f("下载10GB的文件")).toBe("下载 10GB 的文件");
    expect(f("占比5%的用户")).toBe("占比 5% 的用户");
    expect(f("温度25°C的天气")).toBe("温度 25°C 的天气");
    expect(f("温度25℃的天气")).toBe("温度 25℃ 的天气");
    expect(f("已经10 GB了")).toBe("已经 10 GB 了");
    expect(f("价格3.5元")).toBe("价格 3.5 元");
    expect(f("C++开发")).toBe("C++ 开发");
    expect(f("用C#写")).toBe("用 C# 写");
  });
});

describe("parentheses and quotes", () => {
  it("spaces half-width brackets that wrap Latin text", () => {
    expect(f("中文(English)中文")).toBe("中文 (English) 中文");
    expect(f("速度(100%)很快")).toBe("速度 (100%) 很快");
    expect(f("见文档[1]了解")).toBe("见文档 [1] 了解");
  });
  it("leaves CJK-only brackets and full-width brackets alone", () => {
    expect(f("中文(中文)中文")).toBe("中文(中文)中文");
    expect(f("中文（English）中文")).toBe("中文（English）中文");
  });
  it("pairs straight double quotes per line", () => {
    expect(f('他说"你好"然后走了')).toBe('他说 "你好" 然后走了');
    expect(f('他说"Hello"然后走了')).toBe('他说 "Hello" 然后走了');
    expect(f('"引用"。')).toBe('"引用"。');
  });
  it("ignores an unmatched quote and typographic quotes", () => {
    expect(f('孤独"引号')).toBe('孤独"引号');
    expect(f("他说“你好”world")).toBe("他说“你好”world");
    expect(f("don't用")).toBe("don't 用");
  });
});

describe("code", () => {
  it("keeps inline code intact but spaces around it", () => {
    expect(f("使用`npm install`安装")).toBe("使用 `npm install` 安装");
    expect(f("运行`中文abc`命令")).toBe("运行 `中文abc` 命令");
    expect(f("使用``a`b``安装")).toBe("使用 ``a`b`` 安装");
  });
  it("keeps fenced code blocks intact", () => {
    const src = "说明abc\n```js\nconst a = '中文abc';\n```\n结尾xyz";
    expect(f(src)).toBe("说明 abc\n```js\nconst a = '中文abc';\n```\n结尾 xyz");
  });
  it("handles an unterminated fence and tilde fences", () => {
    expect(f("前面abc\n```\n中文abc")).toBe("前面 abc\n```\n中文abc");
    expect(f("~~~\n中文abc\n~~~\n后面abc")).toBe("~~~\n中文abc\n~~~\n后面 abc");
  });
  it("processes code when keepCode is off", () => {
    expect(f("运行`中文abc`命令", { keepCode: false })).toBe("运行`中文 abc`命令");
  });
});

describe("Markdown links, URLs and e-mail", () => {
  it("spaces link text but keeps the URL", () => {
    expect(f("详见[OmniKit官网](https://omnikit.app/中文abc)了解")).toBe("详见 [OmniKit 官网](https://omnikit.app/中文abc)了解");
    expect(f("看[OmniKit](https://a.com)工具")).toBe("看 [OmniKit](https://a.com) 工具");
    expect(f("![图片abc](a b.png)")).toBe("![图片 abc](a b.png)");
    expect(f("[链接](https://a.com/x_(y) \"标题abc\")后")).toBe("[链接](https://a.com/x_(y) \"标题abc\")后");
  });
  it("keeps reference definitions", () => {
    expect(f("[ref]: https://a.com/x\n文字abc")).toBe("[ref]: https://a.com/x\n文字 abc");
  });
  it("keeps HTML tags", () => {
    expect(f('<a href="x" title="中文abc">链接abc</a>')).toBe('<a href="x" title="中文abc">链接 abc</a>');
  });
  it("keeps bare URLs and e-mails, and separates them from CJK", () => {
    expect(f("访问https://omnikit.app/docs?a=1查看")).toBe("访问 https://omnikit.app/docs?a=1 查看");
    expect(f("访问www.example.com查看")).toBe("访问 www.example.com 查看");
    expect(f("联系a.b@example.com吧")).toBe("联系 a.b@example.com 吧");
    expect(f("见 https://a.com/x。下一句")).toBe("见 https://a.com/x。下一句");
    expect(f("(见https://a.com/x)后")).toBe("(见 https://a.com/x) 后");
  });
  it("does not treat URL trailing punctuation as part of the URL", () => {
    expect(f("网址https://a.com.")).toBe("网址 https://a.com.");
  });
  it("processes links when keepLinks is off", () => {
    expect(f("[a](中文abc)", { keepLinks: false })).toBe("[a](中文 abc)");
  });
});

describe("normalizePunct", () => {
  const n = (s: string) => f(s, { normalizePunct: true });
  it("converts full-width letters and digits", () => {
    expect(n("ＯｍｎｉＫｉｔ１２３")).toBe("OmniKit123");
  });
  it("converts punctuation after Chinese", () => {
    expect(n("你好,世界!真的吗?是的;对:好.")).toBe("你好，世界！真的吗？是的；对：好。");
    expect(n("等等...")).toBe("等等……");
  });
  it("keeps Latin punctuation, numbers and file names", () => {
    expect(n("Hello, world. 1,000 and v1.2")).toBe("Hello, world. 1,000 and v1.2");
    expect(n("中文.com网站")).toBe("中文.com 网站");
    expect(n("时间:10:30")).toBe("时间：10:30");
  });
  it("converts parentheses around Chinese content but not function calls", () => {
    expect(n("中文(注释)")).toBe("中文（注释）");
    expect(n("(中文 English)")).toBe("（中文 English）");
    expect(n("print(中文)")).toBe("print(中文)");
    expect(n("中文(English)")).toBe("中文 (English)");
  });
  it("removes spaces around full-width punctuation", () => {
    expect(n("你好， 世界 。")).toBe("你好，世界。");
    expect(n("你好, world")).toBe("你好，world");
  });
  it("does not touch protected text", () => {
    expect(n("运行`a,b`吧，访问https://a.com/中,文吧")).toBe("运行 `a,b` 吧，访问 https://a.com/ 中，文吧");
  });
});

describe("removeCjkSpaces", () => {
  it("removes spaces between CJK characters only", () => {
    expect(removeSpacesBetweenCjk("中 文  字\t符")).toBe("中文字符");
    expect(removeSpacesBetweenCjk("中 English 文")).toBe("中 English 文");
    expect(removeSpacesBetweenCjk("你好， 世界")).toBe("你好，世界");
  });
  it("keeps newlines and indentation", () => {
    expect(removeSpacesBetweenCjk("中\n  文")).toBe("中\n  文");
    expect(f("  缩进 文字", { removeCjkSpaces: true })).toBe("  缩进文字");
  });
  it("combines with spacing", () => {
    expect(f("用 O m 处 理 文 件", { removeCjkSpaces: true })).toBe("用 O m 处理文件");
  });
});

describe("placeholder safety", () => {
  it("survives private-use characters in the input", () => {
    expect(f("使用`x`安装abc")).toBe("使用 `x` 安装abc");
  });
  it("handles many protected spans", () => {
    const src = "用`a`和b 。".repeat(2000);
    expect(f(src)).toBe("用 `a` 和 b 。".repeat(2000));
  });
});
